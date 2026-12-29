package functions

import (
	"context"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type ListDeployKeys struct{}
type DeployKeysResult struct {
	Items []DeployKeyInfo `pulumi:"items"`
}

func (fn *ListDeployKeys) Annotate(a infer.Annotator) {
	a.SetToken("index", "listDeployKeys")
	a.Describe(&fn, "Read deploy-key metadata for a deployment. No secrets are returned, minted, or reconstructed; no pagination controls are declared. API authorization remains authoritative.")
}

func (*ListDeployKeys) Invoke(ctx context.Context, request infer.FunctionRequest[GetDeploymentArgs]) (infer.FunctionResponse[DeployKeysResult], error) {
	name := request.Input.DeploymentName
	if err := pathSelector(name); err != nil {
		return infer.FunctionResponse[DeployKeysResult]{}, err
	}
	return query(ctx, "GET /deployments/{deployment_name}/list_deploy_keys", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListDeployKeys(ctx, name)
	}, func(remote []api.PlatformDeployKeyResponse) (DeployKeysResult, error) {
		items, err := convertItems(remote, deployKeyInfo)
		return DeployKeysResult{Items: items}, err
	})
}

type ListPreviewDeployKeys struct{}
type ListPreviewDeployKeysArgs struct {
	ProjectID      string `pulumi:"projectId"`
	IncludeManaged *bool  `pulumi:"includeManaged,optional"`
}

func (args *ListPreviewDeployKeysArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.IncludeManaged, "Include integration-managed preview keys when true. Omitted uses the API default false; explicit false is serialized.")
}

func (fn *ListPreviewDeployKeys) Annotate(a infer.Annotator) {
	a.SetToken("index", "listPreviewDeployKeys")
	a.Describe(&fn, "Read project preview-key metadata, optionally including integration-managed keys. Never mints a key or exposes a usable secret. No invented page controls.")
}

func (*ListPreviewDeployKeys) Invoke(ctx context.Context, request infer.FunctionRequest[ListPreviewDeployKeysArgs]) (infer.FunctionResponse[DeployKeysResult], error) {
	args := request.Input
	project, err := identity.ParseInteger(args.ProjectID)
	if err != nil {
		return infer.FunctionResponse[DeployKeysResult]{}, err
	}
	return query(ctx, "GET /projects/{project_id}/list_preview_deploy_keys", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListPreviewDeployKeys(ctx, project, &api.ListPreviewDeployKeysParams{IncludeManaged: args.IncludeManaged})
	}, func(remote api.PlatformListPreviewDeployKeysResponse) (DeployKeysResult, error) {
		items, err := convertItems(remote.Items, deployKeyInfo)
		return DeployKeysResult{Items: items}, err
	})
}

type AccessTokensPage struct {
	Items      []AccessTokenInfo `pulumi:"items"`
	Pagination Pagination        `pulumi:"pagination"`
}
type ListPersonalAccessTokens struct{}

func (fn *ListPersonalAccessTokens) Annotate(a infer.Annotator) {
	a.SetToken("index", "listPersonalAccessTokens")
	a.Describe(&fn, "Read one metadata page of the authenticated user's personal tokens. PAT-only API; visibility is user-scoped, not a global absence assertion. No secret extraction, minting, fallback identity, or hidden token-details probe.")
}

func (*ListPersonalAccessTokens) Invoke(ctx context.Context, request infer.FunctionRequest[PageArgs]) (infer.FunctionResponse[AccessTokensPage], error) {
	args := request.Input
	if err := args.validate(); err != nil {
		return infer.FunctionResponse[AccessTokensPage]{}, err
	}
	return query(ctx, "GET /list_personal_access_tokens", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListPersonalAccessTokens(ctx, &api.ListPersonalAccessTokensParams{Cursor: args.Cursor, Limit: args.wireLimit()})
	}, func(remote api.PaginatedPersonalAccessTokensResponse) (AccessTokensPage, error) {
		page, err := pageInfo(remote.Pagination, args)
		if err != nil {
			return AccessTokensPage{}, err
		}
		items, err := convertItems(remote.Items, personalTokenInfo)
		return AccessTokensPage{Items: items, Pagination: page}, err
	})
}

type ListTeamAccessTokens struct{}

func (fn *ListTeamAccessTokens) Annotate(a infer.Annotator) {
	a.SetToken("index", "listTeamAccessTokens")
	a.Describe(&fn, "Read one team-token metadata page created by the authenticated member. PAT/OAuth-team/team-token API authorization is authoritative. Member-scoped visibility cannot prove global absence or ownership; no usable secrets are returned.")
}

func (*ListTeamAccessTokens) Invoke(ctx context.Context, request infer.FunctionRequest[TeamPageArgs]) (infer.FunctionResponse[AccessTokensPage], error) {
	args := request.Input
	team, err := teamID(ctx, args.TeamArgs)
	if err != nil {
		return infer.FunctionResponse[AccessTokensPage]{}, err
	}
	if err := args.validate(); err != nil {
		return infer.FunctionResponse[AccessTokensPage]{}, err
	}
	return query(ctx, "GET /teams/{team_id}/list_access_tokens", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListTeamAccessTokens(ctx, team, &api.ListTeamAccessTokensParams{Cursor: args.Cursor, Limit: args.wireLimit()})
	}, func(remote api.ListTeamAccessTokensResponse) (AccessTokensPage, error) {
		page, err := pageInfo(remote.Pagination, args.PageArgs)
		if err != nil {
			return AccessTokensPage{}, err
		}
		items, err := convertItems(remote.Items, teamTokenInfo)
		return AccessTokensPage{Items: items, Pagination: page}, err
	})
}

type GetTokenDetails struct{}
type NoArgs struct{}

func (fn *GetTokenDetails) Annotate(a infer.Annotator) {
	a.SetToken("index", "getTokenDetails")
	a.Describe(&fn, "Explicitly read the selected provider credential's declared teamToken/projectToken metadata variant. No token is accepted in arguments or minted. This is not a universal credential/PAT validation endpoint and does not establish OAuth-independent ownership.")
}

func (*GetTokenDetails) Invoke(ctx context.Context, _ infer.FunctionRequest[NoArgs]) (infer.FunctionResponse[TokenDetailsInfo], error) {
	return query(ctx, "GET /token_details", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.GetTokenDetails(ctx)
	}, tokenDetailsInfo)
}
