package functions

import (
	"context"
	"errors"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/l3dev/pulumi-convex/provider/internal/resources"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type CustomDomainInfo struct {
	DeploymentName     string                       `pulumi:"deploymentName"`
	Domain             string                       `pulumi:"domain"`
	RequestDestination resources.RequestDestination `pulumi:"requestDestination"`
	CreationTime       float64                      `pulumi:"creationTime"`
	VerificationTime   *float64                     `pulumi:"verificationTime,optional"`
	Verified           bool                         `pulumi:"verified"`
}
type CustomDomainsResult struct {
	Domains []CustomDomainInfo `pulumi:"domains"`
}
type ListCustomDomains struct{}

func (fn *ListCustomDomains) Annotate(a infer.Annotator) {
	a.SetToken("index", "listCustomDomains")
	a.Describe(&fn, "Read domain attachments and authoritative verification times. Pending domains remain pending; never triggers DNS verification or manages DNS records. No page controls are declared.")
}

func (*ListCustomDomains) Invoke(ctx context.Context, request infer.FunctionRequest[GetDeploymentArgs]) (infer.FunctionResponse[CustomDomainsResult], error) {
	name := request.Input.DeploymentName
	if err := pathSelector(name); err != nil {
		return infer.FunctionResponse[CustomDomainsResult]{}, err
	}
	return query(ctx, "GET /deployments/{deployment_name}/custom_domains", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListCustomDomains(ctx, name)
	}, func(remote api.PlatformListCustomDomainsResponse) (CustomDomainsResult, error) {
		items, err := convertItems(remote.Domains, func(domain api.PlatformCustomDomainResponse) (CustomDomainInfo, error) {
			if domain.DeploymentName != name {
				return CustomDomainInfo{}, errors.New("domain listing returned a different deployment association")
			}
			return customDomainInfo(domain)
		})
		return CustomDomainsResult{Domains: items}, err
	})
}

func customDomainInfo(remote api.PlatformCustomDomainResponse) (CustomDomainInfo, error) {
	created, err := identity.SafeTimestamp(remote.CreationTime)
	if err != nil {
		return CustomDomainInfo{}, err
	}
	verified, err := publicTime(management.OptionalQuery(remote.VerificationTime))
	if err != nil {
		return CustomDomainInfo{}, err
	}
	return CustomDomainInfo{DeploymentName: remote.DeploymentName, Domain: remote.Domain, RequestDestination: resources.RequestDestination(remote.RequestDestination),
		CreationTime: created, VerificationTime: verified, Verified: verified != nil}, nil
}

type ListDefaultEnvironmentVariablesArgs struct {
	ProjectID      string                    `pulumi:"projectId"`
	Name           *string                   `pulumi:"name,optional"`
	DeploymentType *resources.DeploymentType `pulumi:"deploymentType,optional"`
}
type DefaultVariableInfo struct {
	Name            string                     `pulumi:"name"`
	Value           string                     `pulumi:"value" provider:"secret"`
	DeploymentTypes []resources.DeploymentType `pulumi:"deploymentTypes"`
}
type DefaultVariablesResult struct {
	Items      []DefaultVariableInfo `pulumi:"items"`
	Pagination Pagination            `pulumi:"pagination"`
}
type ListDefaultEnvironmentVariables struct{}

func (info *DefaultVariableInfo) Annotate(a infer.Annotator) {
	a.Describe(&info.Value, "Secret default value for future deployments, not the running deployment environment. Use the Output function to retain Pulumi secrecy; plain Promise invokes unwrap secrets in the Pulumi runtime, so explicitly wrap their result with pulumi.secret before use/export.")
	a.Describe(&info.DeploymentTypes, "Exact coalesced deployment-type associations from the API; listing does not claim tuple ownership or expand associations.")
}

func (fn *ListDefaultEnvironmentVariables) Annotate(a infer.Annotator) {
	a.SetToken("index", "listDefaultEnvironmentVariables")
	a.Describe(&fn, "Read project defaults with optional exact-name/type filters and secret value outputs. No cursor/limit controls exist in the pinned API: unexpected hasMore fails safely. Does not read running deployment variables or propagate changes. Prefer the Output form for secret propagation; plain Promise callers must explicitly rewrap with pulumi.secret.")
}

func (*ListDefaultEnvironmentVariables) Invoke(ctx context.Context, request infer.FunctionRequest[ListDefaultEnvironmentVariablesArgs]) (infer.FunctionResponse[DefaultVariablesResult], error) {
	args := request.Input
	project, err := identity.ParseInteger(args.ProjectID)
	if err != nil {
		return infer.FunctionResponse[DefaultVariablesResult]{}, err
	}
	if err := queryText(args.Name, "name"); err != nil {
		return infer.FunctionResponse[DefaultVariablesResult]{}, err
	}
	filter, err := deploymentType(args.DeploymentType)
	if err != nil {
		return infer.FunctionResponse[DefaultVariablesResult]{}, err
	}
	return query(ctx, "GET /projects/{project_id}/list_default_environment_variables", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListDefaultEnvironmentVariables(ctx, project, &api.ListDefaultEnvironmentVariablesParams{Name: args.Name, DeploymentType: filter})
	}, func(remote api.PaginatedDefaultEnvironmentVariablesResponse) (DefaultVariablesResult, error) {
		if remote.Pagination.HasMore {
			return DefaultVariablesResult{}, errors.New("unexpected incomplete pagination for default variables; no verified continuation request is available")
		}
		items, err := convertItems(remote.Items, func(value api.DefaultEnvironmentVariableResponse) (DefaultVariableInfo, error) {
			types := make([]resources.DeploymentType, len(value.DeploymentTypes))
			for index, kind := range value.DeploymentTypes {
				types[index] = resources.DeploymentType(kind)
			}
			return DefaultVariableInfo{Name: value.Name, Value: value.Value, DeploymentTypes: types}, nil
		})
		return DefaultVariablesResult{Items: items, Pagination: Pagination{NextCursor: management.OptionalQuery(remote.Pagination.NextCursor)}}, err
	})
}

type CustomRoleInfo struct {
	RoleID      string                    `pulumi:"roleId"`
	TeamID      string                    `pulumi:"teamId"`
	Name        string                    `pulumi:"name"`
	Description *string                   `pulumi:"description,optional"`
	Statements  []resources.RoleStatement `pulumi:"statements"`
	CreatorID   *string                   `pulumi:"creatorId,optional"`
	CreateTime  float64                   `pulumi:"createTime"`
}
type CustomRolesPage struct {
	Items      []CustomRoleInfo `pulumi:"items"`
	Pagination Pagination       `pulumi:"pagination"`
}
type ListCustomRoles struct{}

func (fn *ListCustomRoles) Annotate(a infer.Annotator) {
	a.SetToken("index", "listCustomRoles")
	a.Describe(&fn, "Read one custom-role cursor page. Pinned API permits PAT/team-token access, not OAuth. Preserves statement order, allow/deny, explicit wildcard/action-list, and exact resource selectors without assigning members.")
}

func (*ListCustomRoles) Invoke(ctx context.Context, request infer.FunctionRequest[TeamPageArgs]) (infer.FunctionResponse[CustomRolesPage], error) {
	args := request.Input
	team, err := teamID(ctx, args.TeamArgs)
	if err != nil {
		return infer.FunctionResponse[CustomRolesPage]{}, err
	}
	if err := args.validate(); err != nil {
		return infer.FunctionResponse[CustomRolesPage]{}, err
	}
	return query(ctx, "GET /teams/{team_id}/list_custom_roles", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListCustomRoles(ctx, team, &api.ListCustomRolesParams{Cursor: args.Cursor, Limit: args.wireLimit()})
	}, func(remote api.ListCustomRolesResponse) (CustomRolesPage, error) {
		page, err := pageInfo(remote.Pagination, args.PageArgs)
		if err != nil {
			return CustomRolesPage{}, err
		}
		items, err := convertItems(remote.Items, func(role api.CustomRoleResponse) (CustomRoleInfo, error) {
			if role.TeamID != team {
				return CustomRoleInfo{}, errors.New("custom-role listing returned a different team association")
			}
			return customRoleInfo(role)
		})
		return CustomRolesPage{Items: items, Pagination: page}, err
	})
}

func customRoleInfo(remote api.CustomRoleResponse) (CustomRoleInfo, error) {
	id, err := identity.FormatInteger(remote.ID)
	if err != nil {
		return CustomRoleInfo{}, err
	}
	team, err := identity.FormatInteger(remote.TeamID)
	if err != nil {
		return CustomRoleInfo{}, err
	}
	created, err := identity.SafeTimestamp(remote.CreateTime)
	if err != nil {
		return CustomRoleInfo{}, err
	}
	creator, err := publicID(management.OptionalQuery(remote.Creator))
	if err != nil {
		return CustomRoleInfo{}, err
	}
	statements, err := resources.PublicRoleStatements(remote.Statements)
	if err != nil {
		return CustomRoleInfo{}, err
	}
	return CustomRoleInfo{RoleID: id, TeamID: team, Name: remote.Name, Description: management.OptionalQuery(remote.Description), Statements: statements, CreatorID: creator, CreateTime: created}, nil
}
