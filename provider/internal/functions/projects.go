package functions

import (
	"context"
	"errors"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type GetProject struct{}
type GetProjectArgs struct {
	ProjectID string `pulumi:"projectId"`
}

func (fn *GetProject) Annotate(a infer.Annotator) {
	a.SetToken("index", "getProject")
	a.Describe(&fn, "Read a project by canonical decimal ID using the selected provider; never creates a project or deployment.")
}

func (*GetProject) Invoke(ctx context.Context, request infer.FunctionRequest[GetProjectArgs]) (infer.FunctionResponse[ProjectInfo], error) {
	id, err := identity.ParseInteger(request.Input.ProjectID)
	if err != nil {
		return infer.FunctionResponse[ProjectInfo]{}, err
	}
	return query(ctx, "GET /projects/{project_id}", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.GetProjectByID(ctx, id)
	}, func(remote api.ProjectResponse) (ProjectInfo, error) {
		if remote.ID != id {
			return ProjectInfo{}, errors.New("project response does not match requested ID")
		}
		return projectInfo(remote)
	})
}

type SlugArgs struct {
	TeamIDOrSlug string `pulumi:"teamIdOrSlug"`
	ProjectSlug  string `pulumi:"projectSlug"`
}

func (args SlugArgs) validate() error {
	if err := pathSelector(args.TeamIDOrSlug); err != nil {
		return err
	}
	return pathSelector(args.ProjectSlug)
}

type GetProjectBySlug struct{}

func (fn *GetProjectBySlug) Annotate(a infer.Annotator) {
	a.SetToken("index", "getProjectBySlug")
	a.Describe(&fn, "Read a project through the documented team-ID-or-slug/project-slug route. Both path selectors are explicit; no team default rewrites them.")
}

func (*GetProjectBySlug) Invoke(ctx context.Context, request infer.FunctionRequest[SlugArgs]) (infer.FunctionResponse[ProjectInfo], error) {
	args := request.Input
	if err := args.validate(); err != nil {
		return infer.FunctionResponse[ProjectInfo]{}, err
	}
	return query(ctx, "GET /teams/{team_id_or_slug}/projects/{project_slug}", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.GetProjectBySlug(ctx, args.TeamIDOrSlug, args.ProjectSlug)
	}, func(remote api.ProjectResponse) (ProjectInfo, error) {
		if remote.Slug != args.ProjectSlug {
			return ProjectInfo{}, errors.New("project response does not match requested slug")
		}
		if remote.TeamSlug != args.TeamIDOrSlug {
			id, err := identity.ParseInteger(args.TeamIDOrSlug)
			if err != nil || remote.TeamID != id {
				return ProjectInfo{}, errors.New("project response does not match requested team")
			}
		}
		return projectInfo(remote)
	})
}

type ListProjects struct{}
type ListProjectsArgs struct {
	TeamArgs
	PageArgs
	Query *string   `pulumi:"query,optional"`
	Tags  *[]string `pulumi:"tags,optional"`
}
type ProjectsPage struct {
	Items      []ProjectInfo `pulumi:"items"`
	Pagination Pagination    `pulumi:"pagination"`
}

func (fn *ListProjects) Annotate(a infer.Annotator) {
	a.SetToken("index", "listProjects")
	a.Describe(&fn, "Read one page of projects. query maps to q; tags are repeated tag parameters with API any-tag semantics. No automatic page traversal.")
}

func (*ListProjects) Invoke(ctx context.Context, request infer.FunctionRequest[ListProjectsArgs]) (infer.FunctionResponse[ProjectsPage], error) {
	args := request.Input
	team, err := teamID(ctx, args.TeamArgs)
	if err != nil {
		return infer.FunctionResponse[ProjectsPage]{}, err
	}
	if err := args.validate(); err != nil {
		return infer.FunctionResponse[ProjectsPage]{}, err
	}
	if err := queryText(args.Query, "query"); err != nil {
		return infer.FunctionResponse[ProjectsPage]{}, err
	}
	if args.Tags != nil {
		for _, tag := range *args.Tags {
			if err := queryText(&tag, "tag"); err != nil {
				return infer.FunctionResponse[ProjectsPage]{}, err
			}
		}
	}
	return query(ctx, "GET /teams/{team_id}/projects", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListProjects(ctx, team, &api.ListProjectsParams{Cursor: args.Cursor, Limit: args.wireLimit(), Q: args.Query, Tag: args.Tags})
	}, func(remote api.PlatformPaginatedProjectsResponse) (ProjectsPage, error) {
		page, err := pageInfo(remote.Pagination, args.PageArgs)
		if err != nil {
			return ProjectsPage{}, err
		}
		items, err := convertItems(remote.Items, func(item api.ProjectResponse) (ProjectInfo, error) {
			if item.TeamID != team {
				return ProjectInfo{}, errors.New("project listing returned a different team")
			}
			return projectInfo(item)
		})
		return ProjectsPage{Items: items, Pagination: page}, err
	})
}

type TeamPageArgs struct {
	TeamArgs
	PageArgs
}
type ProjectTagInfo struct {
	Name string `pulumi:"name"`
}
type ProjectTagsPage struct {
	Items      []ProjectTagInfo `pulumi:"items"`
	Pagination Pagination       `pulumi:"pagination"`
}
type ListProjectTags struct{}

func (fn *ListProjectTags) Annotate(a infer.Annotator) {
	a.SetToken("index", "listProjectTags")
	a.Describe(&fn, "Read one cursor page of project tag names for the selected team.")
}

func (*ListProjectTags) Invoke(ctx context.Context, request infer.FunctionRequest[TeamPageArgs]) (infer.FunctionResponse[ProjectTagsPage], error) {
	args := request.Input
	team, err := teamID(ctx, args.TeamArgs)
	if err != nil {
		return infer.FunctionResponse[ProjectTagsPage]{}, err
	}
	if err := args.validate(); err != nil {
		return infer.FunctionResponse[ProjectTagsPage]{}, err
	}
	return query(ctx, "GET /teams/{team_id}/list_project_tags", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListProjectTags(ctx, team, &api.ListProjectTagsParams{Cursor: args.Cursor, Limit: args.wireLimit()})
	}, func(remote api.ProjectTagsResponse) (ProjectTagsPage, error) {
		page, err := pageInfo(remote.Pagination, args.PageArgs)
		if err != nil {
			return ProjectTagsPage{}, err
		}
		items, err := convertItems(remote.Items, func(item api.ProjectTagResponse) (ProjectTagInfo, error) { return ProjectTagInfo{Name: item.Name}, nil })
		return ProjectTagsPage{Items: items, Pagination: page}, err
	})
}

type DeletedProjectsPage struct {
	Items      []DeletedProjectInfo `pulumi:"items"`
	Pagination Pagination           `pulumi:"pagination"`
}
type ListDeletedProjects struct{}

func (fn *ListDeletedProjects) Annotate(a infer.Annotator) {
	a.SetToken("index", "listDeletedProjects")
	a.Describe(&fn, "Read one page of deleted projects and their API recovery deadlines; never performs recovery.")
}

func (*ListDeletedProjects) Invoke(ctx context.Context, request infer.FunctionRequest[TeamPageArgs]) (infer.FunctionResponse[DeletedProjectsPage], error) {
	args := request.Input
	team, err := teamID(ctx, args.TeamArgs)
	if err != nil {
		return infer.FunctionResponse[DeletedProjectsPage]{}, err
	}
	if err := args.validate(); err != nil {
		return infer.FunctionResponse[DeletedProjectsPage]{}, err
	}
	return query(ctx, "GET /teams/{team_id}/list_deleted_projects", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListDeletedProjects(ctx, team, &api.ListDeletedProjectsParams{Cursor: args.Cursor, Limit: args.wireLimit()})
	}, func(remote api.PaginatedDeletedProjectsResponse) (DeletedProjectsPage, error) {
		page, err := pageInfo(remote.Pagination, args.PageArgs)
		if err != nil {
			return DeletedProjectsPage{}, err
		}
		items, err := convertItems(remote.Items, deletedProjectInfo)
		return DeletedProjectsPage{Items: items, Pagination: page}, err
	})
}
