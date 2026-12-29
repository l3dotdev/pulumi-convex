package functions

import (
	"context"
	"errors"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/resources"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type GetDeployment struct{}
type GetDeploymentArgs struct {
	DeploymentName string `pulumi:"deploymentName"`
}

func (fn *GetDeployment) Annotate(a infer.Annotator) {
	a.SetToken("index", "getDeployment")
	a.Describe(&fn, "Read a deployment by its stable server-assigned name, preserving the cloud/local variant. No mutation is performed.")
}

func (*GetDeployment) Invoke(ctx context.Context, request infer.FunctionRequest[GetDeploymentArgs]) (infer.FunctionResponse[DeploymentInfo], error) {
	name := request.Input.DeploymentName
	if err := pathSelector(name); err != nil {
		return infer.FunctionResponse[DeploymentInfo]{}, err
	}
	return query(ctx, "GET /deployments/{deployment_name}", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.PlatformGetDeployment(ctx, name)
	}, func(remote api.PlatformDeploymentResponse) (DeploymentInfo, error) {
		info, err := deploymentInfo(remote)
		if err == nil && info.Name != name {
			return DeploymentInfo{}, errors.New("deployment response does not match requested name")
		}
		return info, err
	})
}

type DeploymentSelector struct {
	Reference   *string `pulumi:"reference,optional"`
	DefaultProd *bool   `pulumi:"defaultProd,optional"`
	DefaultDev  *bool   `pulumi:"defaultDev,optional"`
}

func (args *DeploymentSelector) Annotate(a infer.Annotator) {
	a.Describe(&args.Reference, "Select an exact reference within the project. Exactly one of reference, defaultProd true, or defaultDev true must be selected.")
	a.Describe(&args.DefaultProd, "Select the default production deployment when true. False is serialized but is not an active selector.")
	a.Describe(&args.DefaultDev, "Select the calling member's default development deployment when true. False is serialized but is not an active selector.")
}

func (args DeploymentSelector) validate() error {
	if err := queryText(args.Reference, "reference"); err != nil {
		return err
	}
	count := 0
	if args.Reference != nil {
		count++
	}
	if args.DefaultProd != nil && *args.DefaultProd {
		count++
	}
	if args.DefaultDev != nil && *args.DefaultDev {
		count++
	}
	if count != 1 {
		return errors.New("select exactly one of reference, defaultProd true, or defaultDev true")
	}
	return nil
}

type GetProjectDeployment struct{}
type GetProjectDeploymentArgs struct {
	ProjectID string `pulumi:"projectId"`
	DeploymentSelector
}

func (fn *GetProjectDeployment) Annotate(a infer.Annotator) {
	a.SetToken("index", "getProjectDeployment")
	a.Describe(&fn, "Read a deployment in a project by explicit reference or one default selector. Conflicting/missing active selectors fail before a request.")
}

func (*GetProjectDeployment) Invoke(ctx context.Context, request infer.FunctionRequest[GetProjectDeploymentArgs]) (infer.FunctionResponse[DeploymentInfo], error) {
	args := request.Input
	project, err := identity.ParseInteger(args.ProjectID)
	if err != nil {
		return infer.FunctionResponse[DeploymentInfo]{}, err
	}
	if err := args.validate(); err != nil {
		return infer.FunctionResponse[DeploymentInfo]{}, err
	}
	return query(ctx, "GET /projects/{project_id}/deployment", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.GetDeploymentInProjectByProjectID(ctx, project, &api.GetDeploymentInProjectByProjectIDParams{Reference: args.Reference, DefaultProd: args.DefaultProd, DefaultDev: args.DefaultDev})
	}, func(remote api.PlatformDeploymentResponse) (DeploymentInfo, error) {
		info, err := deploymentInfo(remote)
		if err == nil && info.ProjectID != args.ProjectID {
			return DeploymentInfo{}, errors.New("deployment response does not match requested project")
		}
		return info, err
	})
}

type GetProjectDeploymentBySlug struct{}
type GetProjectDeploymentBySlugArgs struct {
	SlugArgs
	DeploymentSelector
}

func (fn *GetProjectDeploymentBySlug) Annotate(a infer.Annotator) {
	a.SetToken("index", "getProjectDeploymentBySlug")
	a.Describe(&fn, "Read a project's deployment via the explicit team-ID-or-slug/project-slug route and exactly one active deployment selector. No hidden project discovery call.")
}

func (*GetProjectDeploymentBySlug) Invoke(ctx context.Context, request infer.FunctionRequest[GetProjectDeploymentBySlugArgs]) (infer.FunctionResponse[DeploymentInfo], error) {
	args := request.Input
	if err := args.SlugArgs.validate(); err != nil {
		return infer.FunctionResponse[DeploymentInfo]{}, err
	}
	if err := args.DeploymentSelector.validate(); err != nil {
		return infer.FunctionResponse[DeploymentInfo]{}, err
	}
	return query(ctx, "GET /teams/{team_id_or_slug}/projects/{project_slug}/deployment", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.GetDeploymentInProjectByProjectSlug(ctx, args.TeamIDOrSlug, args.ProjectSlug, &api.GetDeploymentInProjectByProjectSlugParams{Reference: args.Reference, DefaultProd: args.DefaultProd, DefaultDev: args.DefaultDev})
	}, deploymentInfo)
}

type DeploymentsResult struct {
	Items []DeploymentInfo `pulumi:"items"`
}
type ListProjectDeployments struct{}
type ListProjectDeploymentsArgs struct {
	ProjectID      string                    `pulumi:"projectId"`
	IncludeLocal   *bool                     `pulumi:"includeLocal,optional"`
	IsDefault      *bool                     `pulumi:"isDefault,optional"`
	DeploymentType *resources.DeploymentType `pulumi:"deploymentType,optional"`
}

func (fn *ListProjectDeployments) Annotate(a infer.Annotator) {
	a.SetToken("index", "listProjectDeployments")
	a.Describe(&fn, "Read a project's deployment array with optional includeLocal, isDefault, and deploymentType filters. Local visibility is member-scoped; this endpoint has no pagination controls.")
}

func (*ListProjectDeployments) Invoke(ctx context.Context, request infer.FunctionRequest[ListProjectDeploymentsArgs]) (infer.FunctionResponse[DeploymentsResult], error) {
	args := request.Input
	project, err := identity.ParseInteger(args.ProjectID)
	if err != nil {
		return infer.FunctionResponse[DeploymentsResult]{}, err
	}
	filter, err := deploymentType(args.DeploymentType)
	if err != nil {
		return infer.FunctionResponse[DeploymentsResult]{}, err
	}
	return query(ctx, "GET /projects/{project_id}/list_deployments", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListDeployments(ctx, project, &api.ListDeploymentsParams{IncludeLocal: args.IncludeLocal, IsDefault: args.IsDefault, DeploymentType: filter})
	}, func(remote []api.PlatformDeploymentResponse) (DeploymentsResult, error) {
		items, err := convertItems(remote, func(item api.PlatformDeploymentResponse) (DeploymentInfo, error) {
			info, err := deploymentInfo(item)
			if err == nil && info.ProjectID != args.ProjectID {
				return DeploymentInfo{}, errors.New("deployment listing returned a different project")
			}
			return info, err
		})
		return DeploymentsResult{Items: items}, err
	})
}

type DeploymentSortField string

func (DeploymentSortField) Values() []infer.EnumValue[DeploymentSortField] {
	return []infer.EnumValue[DeploymentSortField]{{Name: "CreateTime", Value: "createTime"}, {Name: "LastDeployTime", Value: "lastDeployTime"}, {Name: "Reference", Value: "reference"}}
}

type SortOrder string

func (SortOrder) Values() []infer.EnumValue[SortOrder] {
	return []infer.EnumValue[SortOrder]{{Name: "Ascending", Value: "asc"}, {Name: "Descending", Value: "desc"}}
}

type ListTeamDeployments struct{}
type ListTeamDeploymentsArgs struct {
	TeamArgs
	PageArgs
	SortBy         *DeploymentSortField      `pulumi:"sortBy,optional"`
	SortOrder      *SortOrder                `pulumi:"sortOrder,optional"`
	DeploymentType *resources.DeploymentType `pulumi:"deploymentType,optional"`
	Query          *string                   `pulumi:"query,optional"`
	ProjectID      *string                   `pulumi:"projectId,optional"`
	CreatorID      *string                   `pulumi:"creatorId,optional"`
	IsDefault      *bool                     `pulumi:"isDefault,optional"`
}
type DeploymentsPage struct {
	Items      []DeploymentInfo `pulumi:"items"`
	Pagination Pagination       `pulumi:"pagination"`
}

func (fn *ListTeamDeployments) Annotate(a infer.Annotator) {
	a.SetToken("index", "listTeamDeployments")
	a.Describe(&fn, "Read one team deployment page with supported sort/search/type/project/creator/default filters. IDs remain exact decimal strings. No automatic traversal or local-deployment visibility guarantee.")
}

func (*ListTeamDeployments) Invoke(ctx context.Context, request infer.FunctionRequest[ListTeamDeploymentsArgs]) (infer.FunctionResponse[DeploymentsPage], error) {
	args := request.Input
	team, err := teamID(ctx, args.TeamArgs)
	if err != nil {
		return infer.FunctionResponse[DeploymentsPage]{}, err
	}
	if err := args.validate(); err != nil {
		return infer.FunctionResponse[DeploymentsPage]{}, err
	}
	if err := queryText(args.Query, "query"); err != nil {
		return infer.FunctionResponse[DeploymentsPage]{}, err
	}
	project, err := optionalID(args.ProjectID)
	if err != nil {
		return infer.FunctionResponse[DeploymentsPage]{}, err
	}
	creator, err := optionalID(args.CreatorID)
	if err != nil {
		return infer.FunctionResponse[DeploymentsPage]{}, err
	}
	filter, err := deploymentType(args.DeploymentType)
	if err != nil {
		return infer.FunctionResponse[DeploymentsPage]{}, err
	}
	if args.SortBy != nil && *args.SortBy != "createTime" && *args.SortBy != "lastDeployTime" && *args.SortBy != "reference" {
		return infer.FunctionResponse[DeploymentsPage]{}, errors.New("unsupported deployment sort field")
	}
	if args.SortOrder != nil && *args.SortOrder != "asc" && *args.SortOrder != "desc" {
		return infer.FunctionResponse[DeploymentsPage]{}, errors.New("sortOrder must be asc or desc")
	}
	params := api.ListDeploymentsForTeamParams{Cursor: args.Cursor, Limit: args.wireLimit(), Q: args.Query, ProjectID: project, Creator: creator, IsDefault: args.IsDefault}
	if args.SortBy != nil {
		params.SortBy = new(string(*args.SortBy))
	}
	if args.SortOrder != nil {
		params.SortOrder = new(string(*args.SortOrder))
	}
	if filter != nil {
		params.DeploymentType = new(string(*filter))
	}
	return query(ctx, "GET /teams/{team_id}/list_deployments", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListDeploymentsForTeam(ctx, team, &params)
	}, func(remote api.PaginatedDeploymentsResponse) (DeploymentsPage, error) {
		page, err := pageInfo(remote.Pagination, args.PageArgs)
		if err != nil {
			return DeploymentsPage{}, err
		}
		items, err := convertItems(remote.Items, deploymentInfo)
		return DeploymentsPage{Items: items, Pagination: page}, err
	})
}

type ListLocalDeployments struct{}

func (fn *ListLocalDeployments) Annotate(a infer.Annotator) {
	a.SetToken("index", "listLocalDeployments")
	a.Describe(&fn, "Read visible local deployments for a team, preserving port/device/activity metadata. No invented cursor controls or remote mutations.")
}

func (*ListLocalDeployments) Invoke(ctx context.Context, request infer.FunctionRequest[TeamArgs]) (infer.FunctionResponse[DeploymentsResult], error) {
	team, err := teamID(ctx, request.Input)
	if err != nil {
		return infer.FunctionResponse[DeploymentsResult]{}, err
	}
	return query(ctx, "GET /teams/{team_id}/list_local_deployments", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListLocalDeploymentsForTeam(ctx, team)
	}, func(remote api.ListLocalDeploymentsResponse) (DeploymentsResult, error) {
		items, err := convertItems(remote.Items, func(item api.PlatformDeploymentResponse) (DeploymentInfo, error) {
			info, err := deploymentInfo(item)
			if err == nil && info.Kind != "local" {
				return DeploymentInfo{}, errors.New("local listing returned a non-local deployment")
			}
			return info, err
		})
		return DeploymentsResult{Items: items}, err
	})
}

type ProjectPageArgs struct {
	ProjectID string `pulumi:"projectId"`
	PageArgs
}
type DeletedDeploymentsPage struct {
	Items      []DeletedDeploymentInfo `pulumi:"items"`
	Pagination Pagination              `pulumi:"pagination"`
}
type ListDeletedDeployments struct{}

func (fn *ListDeletedDeployments) Annotate(a infer.Annotator) {
	a.SetToken("index", "listDeletedDeployments")
	a.Describe(&fn, "Read one page of deleted deployments, recovery deadlines and unrecoverable reasons. Does not recover or recreate deployments.")
}

func (*ListDeletedDeployments) Invoke(ctx context.Context, request infer.FunctionRequest[ProjectPageArgs]) (infer.FunctionResponse[DeletedDeploymentsPage], error) {
	args := request.Input
	project, err := identity.ParseInteger(args.ProjectID)
	if err != nil {
		return infer.FunctionResponse[DeletedDeploymentsPage]{}, err
	}
	if err := args.validate(); err != nil {
		return infer.FunctionResponse[DeletedDeploymentsPage]{}, err
	}
	return query(ctx, "GET /projects/{project_id}/list_deleted_deployments", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListDeletedDeployments(ctx, project, &api.ListDeletedDeploymentsParams{Cursor: args.Cursor, Limit: args.wireLimit()})
	}, func(remote api.PaginatedDeletedDeploymentsResponse) (DeletedDeploymentsPage, error) {
		page, err := pageInfo(remote.Pagination, args.PageArgs)
		if err != nil {
			return DeletedDeploymentsPage{}, err
		}
		items, err := convertItems(remote.Items, deletedDeploymentInfo)
		return DeletedDeploymentsPage{Items: items, Pagination: page}, err
	})
}

func deploymentType(value *resources.DeploymentType) (*api.DeploymentType, error) {
	if value == nil {
		return nil, nil
	}
	result := api.DeploymentType(*value)
	if !result.Valid() {
		return nil, errors.New("unsupported deploymentType")
	}
	return &result, nil
}
