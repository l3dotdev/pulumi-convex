package resources

import (
	"context"
	"errors"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/credentials"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type TeamAccessToken struct{ keyResource }

type TeamAccessTokenArgs struct {
	KeyOptions
	TeamID *string `pulumi:"teamId,optional"`
}

type TeamAccessTokenState struct {
	TeamAccessTokenArgs
	AccessTokenMetadata
	AccessToken *string `pulumi:"accessToken,optional" provider:"secret"`
	CreatorID   *string `pulumi:"creatorId,optional"`
}

func (token *TeamAccessToken) Annotate(a infer.Annotator) {
	a.SetToken("index", "TeamAccessToken")
	a.Describe(&token, "An independently created team access token, decoded from the declared HTTP 201 response and correlated to member-visible metadata. Creation requires PAT or verified OAuth team context, not an ordinary team token. Import v1/team-token/<team-id>/<metadata-id> for metadata only. Invisible metadata is not global absence. Use an independent bootstrap credential; immutable changes replace.")
}

func (args *TeamAccessTokenArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.TeamID, "Canonical decimal team scope, or the provider's convenience teamId default. Changing scope replaces the token; no transfer is attempted.")
}

func (state *TeamAccessTokenState) Annotate(a infer.Annotator) {
	a.Describe(&state.AccessToken, "One-time team-token secret retained on refresh. Absent after metadata-only import, never fabricated or silently rotated.")
	a.Describe(&state.CreatorID, "Member ID reported in authoritative metadata, not proof that other members' credentials are globally absent.")
}

func (*TeamAccessToken) WireDependencies(f infer.FieldSelector, _ *TeamAccessTokenArgs, state *TeamAccessTokenState) {
	f.OutputField(&state.MetadataID).NeverSecret()
	f.OutputField(&state.AccessToken).AlwaysSecret()
}

func (*TeamAccessToken) Check(ctx context.Context, request infer.CheckRequest) (infer.CheckResponse[TeamAccessTokenArgs], error) {
	inputs := request.NewInputs
	if inputs.Get("teamId").IsNull() {
		if runtime := configuration.FromContext(ctx); runtime != nil {
			if value := runtime.TeamIDValue(); !value.IsNull() {
				inputs = inputs.Set("teamId", value)
			}
		}
	}
	args, failures, err := infer.DefaultCheck[TeamAccessTokenArgs](ctx, inputs)
	if err != nil || len(failures) != 0 {
		return infer.CheckResponse[TeamAccessTokenArgs]{Inputs: args, Failures: failures}, err
	}
	failures = append(failures, checkKeyOptions(inputs, args.KeyOptions)...)
	if !inputs.Get("teamId").IsComputed() {
		if _, _, err := teamAccessTokenScope(args.TeamID); err != nil {
			failures = append(failures, p.CheckFailure{Property: "teamId", Reason: err.Error()})
		}
	}
	if runtime := configuration.FromContext(ctx); runtime != nil && runtime.Config().CredentialContext != nil {
		if err := requireTeamTokenContext(ctx, true); err != nil {
			failures = append(failures, p.CheckFailure{Property: "", Reason: err.Error()})
		}
	}
	return infer.CheckResponse[TeamAccessTokenArgs]{Inputs: args, Failures: failures}, nil
}

func teamAccessTokenScope(team *string) (credentials.Scope, int64, error) {
	if team == nil {
		return credentials.Scope{}, 0, errors.New("set an explicit teamId or provider teamId default")
	}
	id, err := identity.ParseInteger(*team)
	return credentials.Scope{Kind: credentials.Team, Value: *team}, id, err
}

func (token *TeamAccessToken) Create(ctx context.Context, request infer.CreateRequest[TeamAccessTokenArgs]) (infer.CreateResponse[TeamAccessTokenState], error) {
	state := TeamAccessTokenState{TeamAccessTokenArgs: request.Inputs}
	if request.DryRun {
		state.AccessToken = new(string)
		return infer.CreateResponse[TeamAccessTokenState]{Output: state}, nil
	}
	scope, team, err := teamAccessTokenScope(request.Inputs.TeamID)
	if err != nil {
		return infer.CreateResponse[TeamAccessTokenState]{}, err
	}
	if err := requireTeamTokenContext(ctx, true); err != nil {
		return infer.CreateResponse[TeamAccessTokenState]{}, err
	}
	// Reject local validation failures before OAuth's read-only scope probe.
	if err := validateKeyOptions(request.Inputs.KeyOptions); err != nil {
		return infer.CreateResponse[TeamAccessTokenState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.CreateResponse[TeamAccessTokenState]{}, err
	}
	if _, err := teamTokenActive(ctx, client, scope.Value); err != nil {
		return infer.CreateResponse[TeamAccessTokenState]{}, err
	}
	id, record, secret, err := createCorrelatedCredential(ctx, &token.keyResource, scope, request.Inputs.KeyOptions, string(request.Name),
		func(ctx context.Context, client *management.Client, name string) (string, error) {
			response, err := management.Call[api.CreateTeamAccessTokenResponse](ctx, client, "POST /teams/{team_id}/create_access_token",
				func(ctx context.Context, wire *api.Client) (*http.Response, error) {
					return wire.CreateTeamAccessToken(ctx, team, api.CreateTeamAccessTokenArgs{Name: nullable.NewNullableWithValue(name), ExpiresAt: expirationOverride(keyExpiration(request.Inputs.Expiration))})
				})
			return response.AccessToken, err
		})
	if id.MetadataID == "" {
		return infer.CreateResponse[TeamAccessTokenState]{}, err
	}
	text, encodeErr := id.Encode()
	if encodeErr != nil {
		return infer.CreateResponse[TeamAccessTokenState]{}, encodeErr
	}
	metadata, metadataErr := accessTokenMetadata(record)
	state.AccessTokenMetadata, state.AccessToken, state.CreatorID = metadata, secret, record.CreatorID
	if err == nil && metadataErr != nil {
		err = partialKey(metadataErr)
	}
	return infer.CreateResponse[TeamAccessTokenState]{ID: text, Output: state}, err
}

func (*TeamAccessToken) Read(ctx context.Context, request infer.ReadRequest[TeamAccessTokenArgs, TeamAccessTokenState]) (infer.ReadResponse[TeamAccessTokenArgs, TeamAccessTokenState], error) {
	id, err := credentials.Decode(credentials.Team, request.ID)
	if err != nil {
		return infer.ReadResponse[TeamAccessTokenArgs, TeamAccessTokenState]{}, err
	}
	if err := requireTeamTokenContext(ctx, false); err != nil {
		return infer.ReadResponse[TeamAccessTokenArgs, TeamAccessTokenState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.ReadResponse[TeamAccessTokenArgs, TeamAccessTokenState]{}, err
	}
	snapshot, err := credentials.ListMetadata(ctx, client, id.Scope)
	if err != nil {
		return infer.ReadResponse[TeamAccessTokenArgs, TeamAccessTokenState]{}, err
	}
	record, _, err := credentials.Lookup(snapshot, id)
	if err != nil {
		return infer.ReadResponse[TeamAccessTokenArgs, TeamAccessTokenState]{}, err
	}
	metadata, err := accessTokenMetadata(record)
	if err != nil {
		return infer.ReadResponse[TeamAccessTokenArgs, TeamAccessTokenState]{}, err
	}
	args := request.Inputs
	if request.State.MetadataID == "" {
		args = TeamAccessTokenArgs{KeyOptions: KeyOptions{Name: &record.Name}}
	}
	args.TeamID = &id.Scope.Value
	args.KeyOptions = observedTokenOptions(args.KeyOptions, record, metadata)
	oldScope, _, scopeErr := teamAccessTokenScope(request.State.TeamID)
	if request.State.AccessToken != nil && scopeErr != nil {
		return infer.ReadResponse[TeamAccessTokenArgs, TeamAccessTokenState]{}, scopeErr
	}
	prior, err := retainedKey(id, credentials.Identity{Scope: oldScope, MetadataID: request.State.MetadataID}, request.State.AccessToken)
	if err != nil {
		return infer.ReadResponse[TeamAccessTokenArgs, TeamAccessTokenState]{}, err
	}
	state := TeamAccessTokenState{TeamAccessTokenArgs: args, AccessTokenMetadata: metadata, CreatorID: record.CreatorID}
	if value, known := prior.For(id); known {
		state.AccessToken = &value
	}
	return infer.ReadResponse[TeamAccessTokenArgs, TeamAccessTokenState]{ID: request.ID, Inputs: args, State: state}, nil
}

func (*TeamAccessToken) Diff(_ context.Context, request infer.DiffRequest[TeamAccessTokenArgs, TeamAccessTokenState]) (infer.DiffResponse, error) {
	return tokenDiff(!equalOptional(request.Inputs.TeamID, request.State.TeamID), request.Inputs.KeyOptions, request.State.KeyOptions, request.State.AccessTokenMetadata), nil
}

func (token *TeamAccessToken) Delete(ctx context.Context, request infer.DeleteRequest[TeamAccessTokenState]) (infer.DeleteResponse, error) {
	id, err := credentials.Decode(credentials.Team, request.ID)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	if err := requireTeamTokenContext(ctx, false); err != nil {
		return infer.DeleteResponse{}, err
	}
	oldScope, _, scopeErr := teamAccessTokenScope(request.State.TeamID)
	if request.State.AccessToken != nil && scopeErr != nil {
		return infer.DeleteResponse{}, scopeErr
	}
	prior, err := retainedKey(id, credentials.Identity{Scope: oldScope, MetadataID: request.State.MetadataID}, request.State.AccessToken)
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
	active, err := teamTokenActive(ctx, client, id.Scope.Value)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	snapshot, err := credentials.ListMetadata(ctx, client, id.Scope)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	selector, _, err := credentials.DeletionSelector(snapshot, id, prior, active)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	team, _ := identity.ParseInteger(id.Scope.Value)
	_, err = management.Call[struct{}](ctx, client, "POST /teams/{team_id}/delete_access_token",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.DeleteTeamAccessToken(ctx, team, api.DeleteTeamAccessTokenArgs{ID: selector.Value()})
		})
	if isMissing(err) {
		err = nil
	}
	return infer.DeleteResponse{}, err
}
