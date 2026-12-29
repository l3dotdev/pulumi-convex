package credentials

import (
	"context"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
)

// ListMetadata exhausts every supported page before establishing a snapshot.
// A successful lookup on an earlier page is not enough to rule out duplicate
// name selectors on a later page. No token-details probe or mutation is made.
func ListMetadata(ctx context.Context, client *management.Client, scope Scope) (Snapshot, error) {
	if err := scope.Validate(); err != nil {
		return Snapshot{}, err
	}
	result := Snapshot{Scope: scope, Records: []Metadata{}}
	switch scope.Kind {
	case Deploy, Preview:
		var records []api.PlatformDeployKeyResponse
		var err error
		if scope.Kind == Deploy {
			records, err = management.Call[[]api.PlatformDeployKeyResponse](ctx, client, "GET /deployments/{deployment_name}/list_deploy_keys",
				func(ctx context.Context, wire *api.Client) (*http.Response, error) {
					return wire.ListDeployKeys(ctx, scope.Value)
				})
		} else {
			project, _ := identity.ParseInteger(scope.Value) // Validated above.
			includeManaged := true
			var response api.PlatformListPreviewDeployKeysResponse
			response, err = management.Call[api.PlatformListPreviewDeployKeysResponse](ctx, client, "GET /projects/{project_id}/list_preview_deploy_keys",
				func(ctx context.Context, wire *api.Client) (*http.Response, error) {
					return wire.ListPreviewDeployKeys(ctx, project, &api.ListPreviewDeployKeysParams{IncludeManaged: &includeManaged})
				})
			records = response.Items
		}
		if err != nil {
			return Snapshot{}, err
		}
		for _, record := range records {
			entry, err := keyMetadata(record)
			if err != nil {
				return Snapshot{}, err
			}
			result.Records = append(result.Records, entry)
		}
	case Personal:
		err := management.WalkPages(ctx, 1000,
			func(ctx context.Context, cursor *string) (management.Page[api.PersonalAccessTokenResponse], error) {
				limit := int64(100)
				response, err := management.Call[api.PaginatedPersonalAccessTokensResponse](ctx, client, "GET /list_personal_access_tokens",
					func(ctx context.Context, wire *api.Client) (*http.Response, error) {
						return wire.ListPersonalAccessTokens(ctx, &api.ListPersonalAccessTokensParams{Cursor: cursor, Limit: &limit})
					})
				return management.Page[api.PersonalAccessTokenResponse]{Items: response.Items, Pagination: response.Pagination}, err
			},
			func(record api.PersonalAccessTokenResponse) (bool, error) {
				id, err := identity.FormatInteger(record.ID)
				if err != nil {
					return false, err
				}
				ssoTeam, err := creatorID(management.OptionalQuery(record.SsoTeamID))
				if err != nil {
					return false, err
				}
				result.Records = append(result.Records, Metadata{ID: id, Name: record.Name, CreationTime: record.CreationTime,
					ExpiresAt: management.OptionalQuery(record.ExpiresAt), LastUsedTime: management.OptionalQuery(record.LastUsedTime), SsoTeamID: ssoTeam})
				return true, nil
			})
		if err != nil {
			return Snapshot{}, err
		}
	case Team:
		team, _ := identity.ParseInteger(scope.Value)
		err := management.WalkPages(ctx, 1000,
			func(ctx context.Context, cursor *string) (management.Page[api.TeamAccessTokenResponse], error) {
				limit := int64(100)
				response, err := management.Call[api.ListTeamAccessTokensResponse](ctx, client, "GET /teams/{team_id}/list_access_tokens",
					func(ctx context.Context, wire *api.Client) (*http.Response, error) {
						return wire.ListTeamAccessTokens(ctx, team, &api.ListTeamAccessTokensParams{Cursor: cursor, Limit: &limit})
					})
				return management.Page[api.TeamAccessTokenResponse]{Items: response.Items, Pagination: response.Pagination}, err
			},
			func(record api.TeamAccessTokenResponse) (bool, error) {
				id, err := identity.FormatInteger(record.ID)
				if err != nil {
					return false, err
				}
				creator, err := creatorID(management.OptionalQuery(record.Creator))
				if err != nil {
					return false, err
				}
				result.Records = append(result.Records, Metadata{ID: id, Name: record.Name, CreationTime: record.CreationTime,
					ExpiresAt: management.OptionalQuery(record.ExpiresAt), CreatorID: creator, LastUsedTime: management.OptionalQuery(record.LastUsedTime)})
				return true, nil
			})
		if err != nil {
			return Snapshot{}, err
		}
	}
	result.Complete = true
	if err := result.validate(); err != nil {
		return Snapshot{}, err
	}
	return result, nil
}

func creatorID(value *int64) (*string, error) {
	if value == nil {
		return nil, nil
	}
	text, err := identity.FormatInteger(*value)
	if err != nil {
		return nil, err
	}
	return &text, nil
}

func keyMetadata(record api.PlatformDeployKeyResponse) (Metadata, error) {
	id, err := identity.FormatInteger(record.ID)
	if err != nil {
		return Metadata{}, err
	}
	creator, err := creatorID(management.OptionalQuery(record.Creator))
	if err != nil {
		return Metadata{}, err
	}
	actions := make([]string, len(record.AllowedActions))
	for index, action := range record.AllowedActions {
		actions[index] = string(action)
	}
	return Metadata{ID: id, Name: record.Name, CreationTime: record.CreationTime, CreatorID: creator,
		ExpiresAt: management.OptionalQuery(record.ExpiresAt), AllowedActions: actions,
		Managed: record.ManagedBy.IsSpecified() && !record.ManagedBy.IsNull()}, nil
}
