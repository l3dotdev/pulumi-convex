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
	"github.com/pulumi/pulumi-go-provider/infer"
)

type AccessTokenMetadata struct {
	MetadataID   string   `pulumi:"metadataId"`
	ObservedName string   `pulumi:"observedName"`
	CreationTime *float64 `pulumi:"creationTime,optional"`
	ExpiresAt    *float64 `pulumi:"expiresAt,optional"`
	LastUsedTime *float64 `pulumi:"lastUsedTime,optional"`
}

func (state *AccessTokenMetadata) Annotate(a infer.Annotator) {
	a.Describe(&state.MetadataID, "Stable canonical decimal token metadata ID, not the token's secret or its delete selector.")
	a.Describe(&state.ObservedName, "Authoritative public token name. Generated names remain output metadata when the name input is omitted.")
	a.Describe(&state.LastUsedTime, "Read-only usage metadata; changes do not rotate the token.")
}

func requirePersonalTokenContext(ctx context.Context) error {
	runtime := configuration.FromContext(ctx)
	if runtime == nil {
		return errors.New("provider runtime is unavailable")
	}
	context := runtime.Config().CredentialContext
	if context == nil || *context != configuration.PersonalAccessToken {
		return errors.New("personal access-token resources require an explicit personalAccessToken credentialContext and an independently managed bootstrap PAT; no OAuth, team/project-token, unknown-context, or saved-login fallback is used")
	}
	return nil
}

func requireTeamTokenContext(ctx context.Context, creating bool) error {
	runtime := configuration.FromContext(ctx)
	if runtime == nil {
		return errors.New("provider runtime is unavailable")
	}
	kind := runtime.Config().CredentialContext
	if kind != nil {
		switch *kind {
		case configuration.PersonalAccessToken, configuration.OAuth:
			return nil
		case configuration.TeamAccessToken:
			if !creating {
				return nil
			}
		case configuration.Unknown, configuration.ProjectAccessToken:
		}
	}
	if creating {
		return errors.New("team access-token creation requires personalAccessToken or a verified OAuth team context; ordinary team/project tokens and unknown context cannot create team tokens")
	}
	return errors.New("team access-token metadata/deletion requires personalAccessToken, teamAccessToken, or an OAuth team context; project/unknown contexts are not supported")
}

// This is deliberately operation-specific, not configuration-time discovery.
// OAuth creation needs proof of the team (not project) response variant. Team
// token deletion also needs active metadata identity to protect imported tokens
// whose original secret is unavailable. PATs have no guaranteed detail variant.
func teamTokenActive(ctx context.Context, client *management.Client, team string) (credentials.Active, error) {
	config := configuration.FromContext(ctx).Config()
	active := credentials.Active{Secret: config.AccessToken}
	if config.CredentialContext != nil && *config.CredentialContext == configuration.PersonalAccessToken {
		return active, nil
	}
	response, err := management.Call[api.PlatformTokenDetailsResponse](ctx, client, "GET /token_details",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) { return wire.GetTokenDetails(ctx) })
	if err != nil {
		return credentials.Active{}, err
	}
	details, err := response.AsPlatformTokenDetailsResponse0()
	if err != nil || details.Type != api.TeamToken {
		return credentials.Active{}, errors.New("team-token operation requires verified team-token metadata, not a project-token or unknown detail variant")
	}
	teamID, err := identity.FormatInteger(details.TeamID)
	if err != nil {
		return credentials.Active{}, err
	}
	if teamID != team {
		return credentials.Active{}, errors.New("active team-token metadata does not match the requested team scope; no cross-team fallback is used")
	}
	tokenID, err := identity.FormatInteger(details.ID)
	if err != nil {
		return credentials.Active{}, err
	}
	active.VerifiedIdentity = &credentials.Identity{Scope: credentials.Scope{Kind: credentials.Team, Value: teamID}, MetadataID: tokenID}
	return active, nil
}

func accessTokenMetadata(record credentials.Metadata) (AccessTokenMetadata, error) {
	key, err := observedKeyMetadata(record)
	state := AccessTokenMetadata{MetadataID: key.MetadataID, ObservedName: key.ObservedName, CreationTime: key.CreationTime, ExpiresAt: key.ExpiresAt}
	if err != nil {
		return state, err
	}
	if record.LastUsedTime != nil {
		value, err := identity.SafeTimestamp(*record.LastUsedTime)
		if err != nil {
			return state, err
		}
		state.LastUsedTime = &value
	}
	return state, nil
}

func tokenDiff(scopeChanged bool, args, previous KeyOptions, metadata AccessTokenMetadata) infer.DiffResponse {
	return keyDiff(scopeChanged, "teamId", args, previous, KeyMetadata{MetadataID: metadata.MetadataID,
		ObservedName: metadata.ObservedName, ExpiresAt: metadata.ExpiresAt}, false)
}

func observedTokenOptions(args KeyOptions, record credentials.Metadata, metadata AccessTokenMetadata) KeyOptions {
	if args.Name != nil {
		args.Name = &record.Name
	}
	if args.Expiration != nil {
		args.Expiration = &CredentialExpiration{Mode: ExpirationNever}
		if metadata.ExpiresAt != nil {
			args.Expiration = &CredentialExpiration{Mode: ExpirationAt, At: metadata.ExpiresAt}
		}
	}
	return args
}
