package resources

import (
	"context"
	"slices"

	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/credentials"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type DeployKey struct{ keyResource }

type DeployKeyArgs struct {
	KeyOptions
	DeploymentName string    `pulumi:"deploymentName"`
	AllowedActions *[]string `pulumi:"allowedActions,optional"`
}

type DeployKeyState struct {
	DeployKeyArgs
	KeyMetadata
	DeployKey              *string  `pulumi:"deployKey,optional" provider:"secret"`
	ObservedAllowedActions []string `pulumi:"observedAllowedActions"`
}

func (key *DeployKey) Annotate(a infer.Annotator) {
	a.SetToken("index", "DeployKey")
	a.Describe(&key, "An independently owned deployment key. Requires an explicit supported non-OAuth credentialContext. Import v1/deploy-key/<deployment>/<metadata-id> for metadata only; the original secret is unavailable. Use an independent bootstrap credential. Immutable changes replace; fixed same-name replacement is delete-before-create.")
}

func (args *DeployKeyArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.DeploymentName, "Deployment scope, not a secret key or URL. A scope change replaces the key.")
	a.Describe(&args.AllowedActions, "Optional nonempty set of pinned deployment actions such as deployment:deploy. Omission inherits the caller's allowed actions at creation; it never implies broader authorization. Permission changes replace the credential.")
}

func (state *DeployKeyState) Annotate(a infer.Annotator) {
	a.Describe(&state.DeployKey, "One-time secret returned at creation and preserved on refresh. Absent on metadata-only import; never fabricated or silently rotated.")
	a.Describe(&state.ObservedAllowedActions, "Authoritative action metadata, not a grant of extra permissions. Unrestricted keys report their current deployment actions here.")
}

func (*DeployKey) WireDependencies(f infer.FieldSelector, _ *DeployKeyArgs, state *DeployKeyState) {
	f.OutputField(&state.MetadataID).NeverSecret()
	f.OutputField(&state.DeployKey).AlwaysSecret()
}

func (*DeployKey) Check(ctx context.Context, request infer.CheckRequest) (infer.CheckResponse[DeployKeyArgs], error) {
	args, failures, err := infer.DefaultCheck[DeployKeyArgs](ctx, request.NewInputs)
	if err != nil || len(failures) != 0 {
		return infer.CheckResponse[DeployKeyArgs]{Inputs: args, Failures: failures}, err
	}
	failures = append(failures, checkKeyOptions(request.NewInputs, args.KeyOptions)...)
	if !request.NewInputs.Get("deploymentName").IsComputed() {
		if err := validateDeploymentName(args.DeploymentName); err != nil {
			failures = append(failures, p.CheckFailure{Property: "deploymentName", Reason: err.Error()})
		}
	}
	if !request.NewInputs.Get("allowedActions").HasComputed() {
		if err := validateKeyActions(args.AllowedActions); err != nil {
			failures = append(failures, p.CheckFailure{Property: "allowedActions", Reason: err.Error()})
		} else if args.AllowedActions != nil {
			actions := normalizedKeyActions(*args.AllowedActions)
			args.AllowedActions = &actions
		}
	}
	// Configure may not yet have resolved unknown preview credentials. Real
	// creation/revocation always enforces context again before any API call.
	if runtime := configuration.FromContext(ctx); runtime != nil && runtime.Config().CredentialContext != nil {
		if err := requireOwnedKeyContext(ctx); err != nil {
			failures = append(failures, p.CheckFailure{Property: "", Reason: err.Error()})
		}
	}
	return infer.CheckResponse[DeployKeyArgs]{Inputs: args, Failures: failures}, nil
}

func (key *DeployKey) Create(ctx context.Context, request infer.CreateRequest[DeployKeyArgs]) (infer.CreateResponse[DeployKeyState], error) {
	state := DeployKeyState{DeployKeyArgs: request.Inputs}
	if request.DryRun {
		state.DeployKey = new(string)
		return infer.CreateResponse[DeployKeyState]{Output: state}, nil
	}
	id, record, secret, err := createKey(ctx, &key.keyResource, credentials.Scope{Kind: credentials.Deploy, Value: request.Inputs.DeploymentName},
		request.Inputs.KeyOptions, request.Inputs.AllowedActions, string(request.Name))
	if id.MetadataID == "" {
		return infer.CreateResponse[DeployKeyState]{}, err
	}
	text, encodeErr := id.Encode()
	if encodeErr != nil {
		return infer.CreateResponse[DeployKeyState]{}, encodeErr
	}
	metadata, metadataErr := observedKeyMetadata(record)
	state.KeyMetadata = metadata
	state.DeployKey = secret
	state.ObservedAllowedActions = normalizedKeyActions(record.AllowedActions)
	if err == nil && metadataErr != nil {
		err = partialKey(metadataErr)
	}
	return infer.CreateResponse[DeployKeyState]{ID: text, Output: state}, err
}

func (*DeployKey) Read(ctx context.Context, request infer.ReadRequest[DeployKeyArgs, DeployKeyState]) (infer.ReadResponse[DeployKeyArgs, DeployKeyState], error) {
	id, err := credentials.Decode(credentials.Deploy, request.ID)
	if err != nil {
		return infer.ReadResponse[DeployKeyArgs, DeployKeyState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.ReadResponse[DeployKeyArgs, DeployKeyState]{}, err
	}
	snapshot, err := credentials.ListMetadata(ctx, client, id.Scope)
	if isMissing(err) {
		return infer.ReadResponse[DeployKeyArgs, DeployKeyState]{}, nil
	}
	if err != nil {
		return infer.ReadResponse[DeployKeyArgs, DeployKeyState]{}, err
	}
	record, found, err := credentials.Lookup(snapshot, id)
	if err != nil || !found {
		return infer.ReadResponse[DeployKeyArgs, DeployKeyState]{}, err
	}
	state := request.State
	args := request.Inputs
	if state.MetadataID == "" {
		args = DeployKeyArgs{DeploymentName: id.Scope.Value, KeyOptions: KeyOptions{Name: &record.Name}}
	}
	args.DeploymentName = id.Scope.Value
	if args.Name != nil {
		args.Name = &record.Name
	}
	if args.AllowedActions != nil {
		actions := normalizedKeyActions(record.AllowedActions)
		args.AllowedActions = &actions
	}
	metadata, err := observedKeyMetadata(record)
	if err != nil {
		return infer.ReadResponse[DeployKeyArgs, DeployKeyState]{}, err
	}
	if args.Expiration != nil {
		args.Expiration = &CredentialExpiration{Mode: ExpirationNever}
		if metadata.ExpiresAt != nil {
			args.Expiration = &CredentialExpiration{Mode: ExpirationAt, At: metadata.ExpiresAt}
		}
	}
	prior, err := retainedKey(id, credentials.Identity{Scope: credentials.Scope{Kind: credentials.Deploy, Value: state.DeploymentName}, MetadataID: state.MetadataID}, state.DeployKey)
	if err != nil {
		return infer.ReadResponse[DeployKeyArgs, DeployKeyState]{}, err
	}
	state = DeployKeyState{DeployKeyArgs: args, KeyMetadata: metadata, ObservedAllowedActions: normalizedKeyActions(record.AllowedActions)}
	if value, known := prior.For(id); known {
		state.DeployKey = &value
	}
	return infer.ReadResponse[DeployKeyArgs, DeployKeyState]{ID: request.ID, Inputs: args, State: state}, nil
}

func (*DeployKey) Diff(_ context.Context, request infer.DiffRequest[DeployKeyArgs, DeployKeyState]) (infer.DiffResponse, error) {
	actionsChanged := request.Inputs.AllowedActions != nil && !slices.Equal(normalizedKeyActions(*request.Inputs.AllowedActions), normalizedKeyActions(request.State.ObservedAllowedActions)) ||
		request.Inputs.AllowedActions == nil && request.State.AllowedActions != nil
	return keyDiff(request.Inputs.DeploymentName != request.State.DeploymentName, "deploymentName", request.Inputs.KeyOptions,
		request.State.KeyOptions, request.State.KeyMetadata, actionsChanged), nil
}

func (key *DeployKey) Delete(ctx context.Context, request infer.DeleteRequest[DeployKeyState]) (infer.DeleteResponse, error) {
	id, err := credentials.Decode(credentials.Deploy, request.ID)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	prior, err := retainedKey(id, credentials.Identity{Scope: credentials.Scope{Kind: credentials.Deploy, Value: request.State.DeploymentName},
		MetadataID: request.State.MetadataID}, request.State.DeployKey)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	return infer.DeleteResponse{}, deleteKey(ctx, &key.keyResource, id, prior)
}
