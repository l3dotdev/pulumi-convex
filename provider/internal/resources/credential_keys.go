package resources

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/credentials"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

type CredentialExpiration struct {
	Mode ExpirationMode `pulumi:"mode"`
	At   *float64       `pulumi:"at,optional"`
}

func (expiration *CredentialExpiration) Annotate(a infer.Annotator) {
	a.Describe(&expiration.Mode, "at requires an exact integer millisecond timestamp; never requests no expiration. Changing expiration replaces the credential.")
	a.Describe(&expiration.At, "Required only with mode at. The API enforces its requirement of at least 30 minutes in the future. Refresh/import of an expired credential does not silently renew it.")
}

type KeyOptions struct {
	Name            *string               `pulumi:"name,optional"`
	Expiration      *CredentialExpiration `pulumi:"expiration,optional"`
	RotationTrigger *string               `pulumi:"rotationTrigger,optional"`
}

func (args *KeyOptions) Annotate(a infer.Annotator) {
	a.Describe(&args.Name, "Optional unique credential name. Omission generates a fresh public random name on actual creation. Same-name replacement in the same scope requires delete-before-create and may interrupt clients.")
	a.Describe(&args.Expiration, "Optional immutable expiration. Omission uses the API default. Explicit at/never changes require replacement.")
	a.Describe(&args.RotationTrigger, "Explicit replace-causing rotation intent. An unchanged trigger never mints another credential.")
}

type KeyMetadata struct {
	MetadataID   string   `pulumi:"metadataId"`
	ObservedName string   `pulumi:"observedName"`
	CreationTime *float64 `pulumi:"creationTime,optional"`
	ExpiresAt    *float64 `pulumi:"expiresAt,optional"`
	CreatorID    *string  `pulumi:"creatorId,optional"`
	Managed      bool     `pulumi:"managed"`
}

func (state *KeyMetadata) Annotate(a infer.Annotator) {
	a.Describe(&state.MetadataID, "Stable token metadata ID as a canonical decimal string, never a delete selector or credential value.")
	a.Describe(&state.ObservedName, "Authoritative public credential name, including a generated name when the name input is omitted.")
	a.Describe(&state.Managed, "Whether Convex reports external management metadata. This is not evidence of independently owned OAuth material.")
}

// Each inferred resource instance owns its locks. Only same-scope key mutations
// are serialized, and waiting respects cancellation. Other provider instances
// and external clients still need their own coordination.
type keyResource struct {
	mu     sync.Mutex
	scopes map[credentials.Scope]chan struct{}
}

func (keys *keyResource) lock(ctx context.Context, scope credentials.Scope) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	keys.mu.Lock()
	if keys.scopes == nil {
		keys.scopes = map[credentials.Scope]chan struct{}{}
	}
	gate := keys.scopes[scope]
	if gate == nil {
		gate = make(chan struct{}, 1)
		keys.scopes[scope] = gate
	}
	keys.mu.Unlock()
	select {
	case gate <- struct{}{}:
		return func() { <-gate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func requireOwnedKeyContext(ctx context.Context) error {
	runtime := configuration.FromContext(ctx)
	if runtime == nil {
		return errors.New("provider runtime is unavailable")
	}
	context := runtime.Config().CredentialContext
	if context != nil {
		switch *context {
		case configuration.PersonalAccessToken, configuration.TeamAccessToken, configuration.ProjectAccessToken:
			return nil
		case configuration.Unknown, configuration.OAuth:
		}
	}
	return errors.New("independently managed keys require explicit supported non-OAuth credentialContext (personalAccessToken, teamAccessToken, or projectAccessToken); OAuth can reuse the caller's token, and unknown context cannot prove independent ownership")
}

func checkKeyOptions(inputs property.Map, args KeyOptions) []p.CheckFailure {
	failures := []p.CheckFailure{}
	if !inputs.Get("name").IsComputed() && args.Name != nil {
		if err := credentials.ValidateName(*args.Name); err != nil {
			failures = append(failures, p.CheckFailure{Property: "name", Reason: err.Error()})
		}
	}
	if !inputs.Get("expiration").HasComputed() {
		if err := validateKeyExpiration(args.Expiration); err != nil {
			failures = append(failures, p.CheckFailure{Property: "expiration", Reason: err.Error()})
		}
	}
	return failures
}

func validateKeyExpiration(expiration *CredentialExpiration) error {
	if expiration == nil {
		return nil
	}
	return validateExpiration(&DeploymentExpiration{Mode: expiration.Mode, At: expiration.At})
}

func validateKeyOptions(args KeyOptions) error {
	if args.Name != nil {
		if err := credentials.ValidateName(*args.Name); err != nil {
			return err
		}
	}
	return validateKeyExpiration(args.Expiration)
}

func keyExpiration(expiration *CredentialExpiration) *DeploymentExpiration {
	if expiration == nil {
		return nil
	}
	return &DeploymentExpiration{Mode: expiration.Mode, At: expiration.At}
}

func validateKeyActions(actions *[]string) error {
	if actions == nil {
		return nil
	}
	if len(*actions) == 0 {
		return errors.New("allowedActions must contain at least one pinned deployment action when specified")
	}
	for _, action := range *actions {
		if !api.PlatformCreateDeployKeyArgsAllowedActions(action).Valid() {
			return errors.New("allowedActions contains an unsupported action; use the pinned deployment action names, not wildcards")
		}
	}
	return nil
}

func normalizedKeyActions(actions []string) []string {
	result := slices.Clone(actions)
	slices.Sort(result)
	return slices.Compact(result)
}

func keyDiff(scopeChanged bool, scopeField string, args KeyOptions, previous KeyOptions, metadata KeyMetadata, actionsChanged bool) infer.DiffResponse {
	diff := map[string]p.PropertyDiff{}
	add := func(field string) { diff[field] = p.PropertyDiff{Kind: p.UpdateReplace, InputDiff: true} }
	if scopeChanged {
		add(scopeField)
	}
	if args.Name != nil && *args.Name != metadata.ObservedName || args.Name == nil && previous.Name != nil {
		add("name")
	}
	if !equalOptional(args.RotationTrigger, previous.RotationTrigger) {
		add("rotationTrigger")
	}
	if args.Expiration != nil {
		actual := &DeploymentExpiration{Mode: ExpirationNever}
		if metadata.ExpiresAt != nil {
			actual = &DeploymentExpiration{Mode: ExpirationAt, At: metadata.ExpiresAt}
		}
		if !equalExpiration(keyExpiration(args.Expiration), actual) {
			add("expiration")
		}
	}
	if actionsChanged {
		add("allowedActions")
	}
	return infer.DiffResponse{HasChanges: len(diff) != 0, DetailedDiff: diff,
		DeleteBeforeReplace: len(diff) != 0 && !scopeChanged && args.Name != nil && *args.Name == metadata.ObservedName}
}

func createKey(ctx context.Context, keys *keyResource, scope credentials.Scope, args KeyOptions, actions *[]string, logicalName string) (credentials.Identity, credentials.Metadata, *string, error) {
	if err := scope.Validate(); err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, err
	}
	if err := requireOwnedKeyContext(ctx); err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, err
	}
	if err := validateKeyActions(actions); err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, err
	}
	return createCorrelatedCredential(ctx, keys, scope, args, logicalName,
		func(ctx context.Context, client *management.Client, name string) (string, error) {
			if scope.Kind == credentials.Deploy {
				body := api.PlatformCreateDeployKeyArgs{Name: name, ExpiresAt: expirationOverride(keyExpiration(args.Expiration))}
				if actions != nil {
					allowed := []api.PlatformCreateDeployKeyArgsAllowedActions{}
					for _, action := range normalizedKeyActions(*actions) {
						allowed = append(allowed, api.PlatformCreateDeployKeyArgsAllowedActions(action))
					}
					body.AllowedActions = &allowed
				}
				response, err := management.Call[api.PlatformCreateDeployKeyResponse](ctx, client, "POST /deployments/{deployment_name}/create_deploy_key",
					func(ctx context.Context, wire *api.Client) (*http.Response, error) {
						return wire.CreateDeployKey(ctx, scope.Value, body)
					})
				return response.DeployKey, err
			}
			project, _ := identity.ParseInteger(scope.Value)
			response, err := management.Call[api.PlatformCreatePreviewDeployKeyResponse](ctx, client, "POST /projects/{project_id}/create_preview_deploy_key",
				func(ctx context.Context, wire *api.Client) (*http.Response, error) {
					return wire.CreatePreviewDeployKey(ctx, project, api.PlatformCreatePreviewDeployKeyArgs{Name: name, ExpiresAt: expirationOverride(keyExpiration(args.Expiration))})
				})
			return response.PreviewDeployKey, err
		})
}

// The caller establishes credential-family authorization before this helper.
// Creation and all correlation reads remain within the same scope lock. The
// callback is invoked exactly once, never after a failed preflight listing.
func createCorrelatedCredential(ctx context.Context, keys *keyResource, scope credentials.Scope, args KeyOptions, logicalName string,
	mint func(context.Context, *management.Client, string) (string, error),
) (credentials.Identity, credentials.Metadata, *string, error) {
	if err := scope.Validate(); err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, err
	}
	if err := validateKeyOptions(args); err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, err
	}
	unlock, err := keys.lock(ctx, scope)
	if err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, err
	}
	defer unlock()
	name := ""
	if args.Name != nil {
		name = *args.Name
	} else {
		name, err = credentials.GeneratedName(logicalName)
		if err != nil {
			return credentials.Identity{}, credentials.Metadata{}, nil, err
		}
	}
	before, err := credentials.ListMetadata(ctx, client, scope)
	if err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, err
	}
	if err := credentials.EnsureNameAvailable(before, name); err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, err
	}
	value, err := mint(ctx, client, name)
	if err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, err
	}
	after, err := credentials.ListMetadata(ctx, client, scope)
	if err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, uncorrelatedKey(err)
	}
	record, err := credentials.CorrelateCreated(before, after, name)
	if err != nil {
		return credentials.Identity{}, credentials.Metadata{}, nil, uncorrelatedKey(err)
	}
	id := credentials.Identity{Scope: scope, MetadataID: record.ID}
	secret, err := credentials.BindSecret(id, value)
	if err != nil {
		return id, record, nil, partialKey(err)
	}
	retained, _ := secret.For(id)
	return id, record, &retained, nil
}

func uncorrelatedKey(err error) error {
	return errors.New(err.Error() + "; credential creation was accepted but no independent metadata identity could be established. Inspect the remote scope and import verified metadata before explicitly retrying. No automatic replay or guessed revocation was performed.")
}

func partialKey(err error) error {
	return infer.ResourceInitFailedError{Reasons: []string{err.Error(), "Known credential metadata identity retained. Reconcile metadata or remediate explicitly; no credential was minted again automatically."}}
}

func observedKeyMetadata(record credentials.Metadata) (KeyMetadata, error) {
	state := KeyMetadata{MetadataID: record.ID, ObservedName: record.Name, CreatorID: record.CreatorID, Managed: record.Managed}
	timestamp, err := identity.SafeTimestamp(record.CreationTime)
	if err != nil {
		return state, err
	}
	state.CreationTime = &timestamp
	if record.ExpiresAt != nil {
		expiration, err := identity.SafeTimestamp(*record.ExpiresAt)
		if err != nil {
			return state, err
		}
		state.ExpiresAt = &expiration
	}
	return state, nil
}

func retainedKey(id credentials.Identity, oldID credentials.Identity, value *string) (credentials.Secret, error) {
	if value == nil {
		return credentials.Secret{}, nil
	}
	if id != oldID {
		return credentials.Secret{}, errors.New("prior credential identity does not match the requested scope; refusing secret transfer or revocation")
	}
	return credentials.BindSecret(oldID, *value)
}

func deleteKey(ctx context.Context, keys *keyResource, id credentials.Identity, prior credentials.Secret) error {
	if err := requireOwnedKeyContext(ctx); err != nil {
		return err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return err
	}
	unlock, err := keys.lock(ctx, id.Scope)
	if err != nil {
		return err
	}
	defer unlock()
	snapshot, err := credentials.ListMetadata(ctx, client, id.Scope)
	if isMissing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	active := credentials.Active{Secret: configuration.FromContext(ctx).Config().AccessToken}
	selector, absent, err := credentials.DeletionSelector(snapshot, id, prior, active)
	if err != nil || absent {
		return err
	}
	if id.Scope.Kind == credentials.Deploy {
		_, err = management.Call[struct{}](ctx, client, "POST /deployments/{deployment_name}/delete_deploy_key",
			func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.DeleteDeployKey(ctx, id.Scope.Value, api.PlatformDeleteDeployKeyArgs{ID: selector.Value()})
			})
	} else {
		project, _ := identity.ParseInteger(id.Scope.Value)
		_, err = management.Call[struct{}](ctx, client, "POST /projects/{project_id}/delete_preview_deploy_key",
			func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.DeletePreviewDeployKey(ctx, project, api.PlatformDeletePreviewDeployKeyArgs{ID: selector.Value()})
			})
	}
	if isMissing(err) {
		return nil
	}
	return err
}
