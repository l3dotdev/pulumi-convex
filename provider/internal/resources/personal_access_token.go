package resources

import (
	"context"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/credentials"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type PersonalAccessToken struct{ keyResource }

type PersonalAccessTokenArgs struct{ KeyOptions }

type PersonalAccessTokenState struct {
	PersonalAccessTokenArgs
	AccessTokenMetadata
	AccessToken *string `pulumi:"accessToken,optional" provider:"secret"`
	SsoTeamID   *string `pulumi:"ssoTeamId,optional"`
}

func (token *PersonalAccessToken) Annotate(a infer.Annotator) {
	a.SetToken("index", "PersonalAccessToken")
	a.Describe(&token, "An independently owned personal access token for the authenticated user. Requires an explicit personalAccessToken credentialContext and independent bootstrap PAT. Import its decimal metadata ID for metadata only; the original secret is unavailable. Invisible user-scoped metadata is not global absence. Immutable changes replace; same fixed-name replacement is destructive.")
}

func (state *PersonalAccessTokenState) Annotate(a infer.Annotator) {
	a.Describe(&state.AccessToken, "One-time secret retained across refresh for this exact metadata identity. Absent after metadata-only import; never fabricated or renewed automatically.")
	a.Describe(&state.SsoTeamID, "Read-only SSO team association from token metadata, when present.")
}

func (*PersonalAccessToken) WireDependencies(f infer.FieldSelector, _ *PersonalAccessTokenArgs, state *PersonalAccessTokenState) {
	f.OutputField(&state.MetadataID).NeverSecret()
	f.OutputField(&state.AccessToken).AlwaysSecret()
}

func (*PersonalAccessToken) Check(ctx context.Context, request infer.CheckRequest) (infer.CheckResponse[PersonalAccessTokenArgs], error) {
	args, failures, err := infer.DefaultCheck[PersonalAccessTokenArgs](ctx, request.NewInputs)
	if err != nil || len(failures) != 0 {
		return infer.CheckResponse[PersonalAccessTokenArgs]{Inputs: args, Failures: failures}, err
	}
	failures = append(failures, checkKeyOptions(request.NewInputs, args.KeyOptions)...)
	if runtime := configuration.FromContext(ctx); runtime != nil && runtime.Config().CredentialContext != nil {
		if err := requirePersonalTokenContext(ctx); err != nil {
			failures = append(failures, p.CheckFailure{Property: "", Reason: err.Error()})
		}
	}
	return infer.CheckResponse[PersonalAccessTokenArgs]{Inputs: args, Failures: failures}, nil
}

func (token *PersonalAccessToken) Create(ctx context.Context, request infer.CreateRequest[PersonalAccessTokenArgs]) (infer.CreateResponse[PersonalAccessTokenState], error) {
	state := PersonalAccessTokenState{PersonalAccessTokenArgs: request.Inputs}
	if request.DryRun {
		state.AccessToken = new(string)
		return infer.CreateResponse[PersonalAccessTokenState]{Output: state}, nil
	}
	if err := requirePersonalTokenContext(ctx); err != nil {
		return infer.CreateResponse[PersonalAccessTokenState]{}, err
	}
	id, record, secret, err := createCorrelatedCredential(ctx, &token.keyResource, credentials.Scope{Kind: credentials.Personal}, request.Inputs.KeyOptions, string(request.Name),
		func(ctx context.Context, client *management.Client, name string) (string, error) {
			response, err := management.Call[api.CreatePersonalAccessTokenResponse](ctx, client, "POST /create_personal_access_token",
				func(ctx context.Context, wire *api.Client) (*http.Response, error) {
					return wire.CreatePersonalAccessToken(ctx, api.CreatePersonalAccessTokenArgs{Name: name, ExpiresAt: expirationOverride(keyExpiration(request.Inputs.Expiration))})
				})
			return response.AccessToken, err
		})
	if id.MetadataID == "" {
		return infer.CreateResponse[PersonalAccessTokenState]{}, err
	}
	text, encodeErr := id.Encode()
	if encodeErr != nil {
		return infer.CreateResponse[PersonalAccessTokenState]{}, encodeErr
	}
	metadata, metadataErr := accessTokenMetadata(record)
	state.AccessTokenMetadata, state.AccessToken, state.SsoTeamID = metadata, secret, record.SsoTeamID
	if err == nil && metadataErr != nil {
		err = partialKey(metadataErr)
	}
	return infer.CreateResponse[PersonalAccessTokenState]{ID: text, Output: state}, err
}

func (*PersonalAccessToken) Read(ctx context.Context, request infer.ReadRequest[PersonalAccessTokenArgs, PersonalAccessTokenState]) (infer.ReadResponse[PersonalAccessTokenArgs, PersonalAccessTokenState], error) {
	id, err := credentials.Decode(credentials.Personal, request.ID)
	if err != nil {
		return infer.ReadResponse[PersonalAccessTokenArgs, PersonalAccessTokenState]{}, err
	}
	if err := requirePersonalTokenContext(ctx); err != nil {
		return infer.ReadResponse[PersonalAccessTokenArgs, PersonalAccessTokenState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.ReadResponse[PersonalAccessTokenArgs, PersonalAccessTokenState]{}, err
	}
	snapshot, err := credentials.ListMetadata(ctx, client, id.Scope)
	if err != nil {
		return infer.ReadResponse[PersonalAccessTokenArgs, PersonalAccessTokenState]{}, err
	}
	record, _, err := credentials.Lookup(snapshot, id)
	if err != nil {
		return infer.ReadResponse[PersonalAccessTokenArgs, PersonalAccessTokenState]{}, err
	}
	metadata, err := accessTokenMetadata(record)
	if err != nil {
		return infer.ReadResponse[PersonalAccessTokenArgs, PersonalAccessTokenState]{}, err
	}
	args := request.Inputs
	if request.State.MetadataID == "" {
		args = PersonalAccessTokenArgs{KeyOptions: KeyOptions{Name: &record.Name}}
	}
	args.KeyOptions = observedTokenOptions(args.KeyOptions, record, metadata)
	prior, err := retainedKey(id, credentials.Identity{Scope: id.Scope, MetadataID: request.State.MetadataID}, request.State.AccessToken)
	if err != nil {
		return infer.ReadResponse[PersonalAccessTokenArgs, PersonalAccessTokenState]{}, err
	}
	state := PersonalAccessTokenState{PersonalAccessTokenArgs: args, AccessTokenMetadata: metadata, SsoTeamID: record.SsoTeamID}
	if value, known := prior.For(id); known {
		state.AccessToken = &value
	}
	return infer.ReadResponse[PersonalAccessTokenArgs, PersonalAccessTokenState]{ID: request.ID, Inputs: args, State: state}, nil
}

func (*PersonalAccessToken) Diff(_ context.Context, request infer.DiffRequest[PersonalAccessTokenArgs, PersonalAccessTokenState]) (infer.DiffResponse, error) {
	return tokenDiff(false, request.Inputs.KeyOptions, request.State.KeyOptions, request.State.AccessTokenMetadata), nil
}

func (token *PersonalAccessToken) Delete(ctx context.Context, request infer.DeleteRequest[PersonalAccessTokenState]) (infer.DeleteResponse, error) {
	id, err := credentials.Decode(credentials.Personal, request.ID)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	if err := requirePersonalTokenContext(ctx); err != nil {
		return infer.DeleteResponse{}, err
	}
	prior, err := retainedKey(id, credentials.Identity{Scope: id.Scope, MetadataID: request.State.MetadataID}, request.State.AccessToken)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	unlock, err := token.lock(ctx, id.Scope)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	defer unlock()
	snapshot, err := credentials.ListMetadata(ctx, client, id.Scope)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	selector, _, err := credentials.DeletionSelector(snapshot, id, prior, credentials.Active{Secret: configuration.FromContext(ctx).Config().AccessToken})
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	_, err = management.Call[struct{}](ctx, client, "POST /delete_personal_access_token",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.DeletePersonalAccessToken(ctx, api.DeletePersonalAccessTokenArgs{ID: selector.Value()})
		})
	if isMissing(err) {
		err = nil
	}
	return infer.DeleteResponse{}, err
}
