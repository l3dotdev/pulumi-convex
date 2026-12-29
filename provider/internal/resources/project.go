package resources

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type Project struct{}

type ProjectArgs struct {
	Name   string    `pulumi:"name"`
	TeamID *string   `pulumi:"teamId,optional"`
	Slug   *string   `pulumi:"slug,optional"`
	Tags   *[]string `pulumi:"tags,optional"`
}

type ProjectState struct {
	ProjectArgs
	ProjectID  string   `pulumi:"projectId"`
	TeamSlug   *string  `pulumi:"teamSlug,optional"`
	CreateTime *float64 `pulumi:"createTime,optional"`
}

func (project *Project) Annotate(a infer.Annotator) {
	a.SetToken("index", "Project")
	a.Describe(&project, "A Convex project created without implicit deployments. Deleting it cascades to all remote deployments, including ones not owned by this stack. Consider Pulumi protection. Import with its decimal project ID.")
}

func (args *ProjectArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.Name, "Project display name. Name changes update the same project.")
	a.Describe(&args.TeamID, "Owning team ID, or the provider's convenience default. Changing the owning team replaces the project; no cross-team transfer is attempted.")
	a.Describe(&args.Slug, "Optional managed dashboard slug. Applied after creation. Omission leaves the generated or existing slug unmanaged.")
	a.Describe(&args.Tags, "Optional managed tag set. An explicitly empty array clears tags; omission preserves existing tags.")
}

func (state *ProjectState) Annotate(a infer.Annotator) {
	a.Describe(&state.ProjectID, "The server-assigned project ID as a decimal string, also used as the Pulumi resource ID.")
	a.Describe(&state.TeamSlug, "Authoritative owning team slug.")
	a.Describe(&state.CreateTime, "Authoritative creation time in milliseconds, when known.")
}

func (*Project) WireDependencies(f infer.FieldSelector, args *ProjectArgs, state *ProjectState) {
	name, team, slug, tags := f.InputField(&args.Name), f.InputField(&args.TeamID), f.InputField(&args.Slug), f.InputField(&args.Tags)
	f.OutputField(&state.Name).DependsOn(name)
	f.OutputField(&state.TeamID).DependsOn(team)
	f.OutputField(&state.Slug).DependsOn(name, team, slug)
	f.OutputField(&state.Tags).DependsOn(team, tags)
	f.OutputField(&state.ProjectID).DependsOn(name, team)
	f.OutputField(&state.ProjectID).NeverSecret()
	f.OutputField(&state.TeamSlug).DependsOn(team)
	f.OutputField(&state.CreateTime).DependsOn(name, team)
}

func (*Project) Check(ctx context.Context, request infer.CheckRequest) (infer.CheckResponse[ProjectArgs], error) {
	inputs := request.NewInputs
	if inputs.Get("teamId").IsNull() {
		if runtime := configuration.FromContext(ctx); runtime != nil {
			if value := runtime.TeamIDValue(); !value.IsNull() {
				inputs = inputs.Set("teamId", value)
			}
		}
	}
	args, failures, err := infer.DefaultCheck[ProjectArgs](ctx, inputs)
	if err != nil || len(failures) != 0 {
		return infer.CheckResponse[ProjectArgs]{Inputs: args, Failures: failures}, err
	}
	if !inputs.Get("name").IsComputed() && strings.TrimSpace(args.Name) == "" {
		failures = append(failures, p.CheckFailure{Property: "name", Reason: "must be a nonempty project name"})
	}
	if !inputs.Get("teamId").IsComputed() {
		if args.TeamID == nil {
			failures = append(failures, p.CheckFailure{Property: "teamId", Reason: "set an explicit team ID or provider teamId default"})
		} else if _, err := identity.ParseInteger(*args.TeamID); err != nil {
			failures = append(failures, p.CheckFailure{Property: "teamId", Reason: err.Error()})
		}
	}
	if !inputs.Get("slug").IsComputed() && args.Slug != nil && strings.TrimSpace(*args.Slug) == "" {
		failures = append(failures, p.CheckFailure{Property: "slug", Reason: "must be a nonempty slug when specified"})
	}
	if !inputs.HasComputed() && args.Tags != nil {
		tags := slices.Clone(*args.Tags)
		slices.Sort(tags)
		tags = slices.Compact(tags)
		if tags == nil {
			tags = []string{}
		}
		args.Tags = &tags
	}
	return infer.CheckResponse[ProjectArgs]{Inputs: args, Failures: failures}, nil
}

func (*Project) Diff(_ context.Context, request infer.DiffRequest[ProjectArgs, ProjectState]) (infer.DiffResponse, error) {
	diff := make(map[string]p.PropertyDiff)
	add := func(key string, replace bool) {
		kind := p.Update
		if replace {
			kind = p.UpdateReplace
		}
		diff[key] = p.PropertyDiff{Kind: kind, InputDiff: true}
	}
	if request.Inputs.Name != request.State.Name {
		add("name", false)
	}
	if !equalOptional(request.Inputs.TeamID, request.State.TeamID) {
		add("teamId", true)
	}
	if request.Inputs.Slug != nil && !equalOptional(request.Inputs.Slug, request.State.Slug) {
		add("slug", false)
	}
	if request.Inputs.Tags != nil && (request.State.Tags == nil || !slices.Equal(*request.Inputs.Tags, *request.State.Tags)) {
		add("tags", false)
	}
	if request.State.CreateTime == nil || request.State.TeamSlug == nil {
		diff["createTime"] = p.PropertyDiff{Kind: p.Update, InputDiff: false}
	}
	return infer.DiffResponse{HasChanges: len(diff) != 0, DetailedDiff: diff}, nil
}

func (*Project) Create(ctx context.Context, request infer.CreateRequest[ProjectArgs]) (infer.CreateResponse[ProjectState], error) {
	output := ProjectState{ProjectArgs: request.Inputs}
	if request.DryRun {
		return infer.CreateResponse[ProjectState]{Output: output}, nil
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.CreateResponse[ProjectState]{}, err
	}
	if request.Inputs.TeamID == nil {
		return infer.CreateResponse[ProjectState]{}, errors.New("project teamId is unresolved")
	}
	teamID, err := identity.ParseInteger(*request.Inputs.TeamID)
	if err != nil {
		return infer.CreateResponse[ProjectState]{}, err
	}
	body := api.PlatformCreateProjectArgs{ProjectName: request.Inputs.Name}
	if request.Inputs.Tags != nil {
		body.Tags = nullable.NewNullableWithValue(nonNilTags(*request.Inputs.Tags))
	}
	created, err := management.Call[api.PlatformCreateProjectResponse](ctx, client, "POST /teams/{team_id}/create_project",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.CreateProject(ctx, teamID, body)
		})
	if err != nil {
		return infer.CreateResponse[ProjectState]{}, err
	}
	id, err := identity.FormatInteger(created.ID)
	if err != nil {
		return infer.CreateResponse[ProjectState]{}, errors.New("project creation returned no valid identity; inspect remote state before explicitly retrying")
	}
	output.ProjectID, output.Slug = id, &created.Slug
	response := infer.CreateResponse[ProjectState]{ID: id, Output: output}
	if request.Inputs.Slug != nil && *request.Inputs.Slug != created.Slug {
		updated, err := patchProject(ctx, client, created.ID, api.PlatformUpdateProjectArgs{
			Slug: nullable.NewNullableWithValue(*request.Inputs.Slug),
		})
		if err != nil {
			return response, partialProject(err)
		}
		state, err := projectState(updated)
		if err != nil {
			return response, partialProject(err)
		}
		response.Output = state
	}
	remote, err := getProject(ctx, client, created.ID)
	if err != nil {
		return response, partialProject(err)
	}
	state, err := projectState(remote)
	if err != nil {
		return response, partialProject(err)
	}
	response.Output = state
	return response, nil
}

func (*Project) Read(ctx context.Context, request infer.ReadRequest[ProjectArgs, ProjectState]) (infer.ReadResponse[ProjectArgs, ProjectState], error) {
	id, err := identity.ParseInteger(request.ID)
	if err != nil {
		return infer.ReadResponse[ProjectArgs, ProjectState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.ReadResponse[ProjectArgs, ProjectState]{}, err
	}
	remote, err := getProject(ctx, client, id)
	if isMissing(err) {
		return infer.ReadResponse[ProjectArgs, ProjectState]{}, nil
	}
	if err != nil {
		return infer.ReadResponse[ProjectArgs, ProjectState]{}, err
	}
	state, err := projectState(remote)
	if err != nil {
		return infer.ReadResponse[ProjectArgs, ProjectState]{}, err
	}
	inputs := state.ProjectArgs
	importing := request.Inputs.Name == "" && request.Inputs.TeamID == nil
	if !importing && request.Inputs.Slug == nil {
		inputs.Slug = nil
	}
	if !importing && request.Inputs.Tags == nil {
		inputs.Tags = nil
	}
	return infer.ReadResponse[ProjectArgs, ProjectState]{ID: request.ID, Inputs: inputs, State: state}, nil
}

func (*Project) Update(ctx context.Context, request infer.UpdateRequest[ProjectArgs, ProjectState]) (infer.UpdateResponse[ProjectState], error) {
	if request.DryRun {
		output := request.State
		output.Name, output.TeamID = request.Inputs.Name, request.Inputs.TeamID
		if request.Inputs.Slug != nil {
			output.Slug = request.Inputs.Slug
		}
		if request.Inputs.Tags != nil {
			output.Tags = request.Inputs.Tags
		}
		return infer.UpdateResponse[ProjectState]{Output: output}, nil
	}
	if !equalOptional(request.Inputs.TeamID, request.State.TeamID) {
		return infer.UpdateResponse[ProjectState]{}, errors.New("changing project teamId requires replacement; no team transfer is attempted")
	}
	id, err := identity.ParseInteger(request.ID)
	if err != nil {
		return infer.UpdateResponse[ProjectState]{}, err
	}
	body := api.PlatformUpdateProjectArgs{}
	if request.Inputs.Name != request.State.Name {
		body.Name = nullable.NewNullableWithValue(request.Inputs.Name)
	}
	if request.Inputs.Slug != nil && !equalOptional(request.Inputs.Slug, request.State.Slug) {
		body.Slug = nullable.NewNullableWithValue(*request.Inputs.Slug)
	}
	if request.Inputs.Tags != nil && (request.State.Tags == nil || !slices.Equal(*request.Inputs.Tags, *request.State.Tags)) {
		body.Tags = nullable.NewNullableWithValue(nonNilTags(*request.Inputs.Tags))
	}
	if !body.Name.IsSpecified() && !body.Slug.IsSpecified() && !body.Tags.IsSpecified() {
		if request.State.CreateTime == nil || request.State.TeamSlug == nil {
			client, err := clientFromContext(ctx)
			if err != nil {
				return infer.UpdateResponse[ProjectState]{}, err
			}
			remote, err := getProject(ctx, client, id)
			if err != nil {
				return infer.UpdateResponse[ProjectState]{Output: request.State}, partialProject(err)
			}
			state, err := projectState(remote)
			if err != nil {
				return infer.UpdateResponse[ProjectState]{Output: request.State}, partialProject(err)
			}
			return infer.UpdateResponse[ProjectState]{Output: state}, nil
		}
		return infer.UpdateResponse[ProjectState]{Output: request.State}, nil
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.UpdateResponse[ProjectState]{}, err
	}
	remote, err := patchProject(ctx, client, id, body)
	if err != nil {
		return infer.UpdateResponse[ProjectState]{}, err
	}
	state, err := projectState(remote)
	return infer.UpdateResponse[ProjectState]{Output: state}, err
}

func (*Project) Delete(ctx context.Context, request infer.DeleteRequest[ProjectState]) (infer.DeleteResponse, error) {
	id, err := identity.ParseInteger(request.ID)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	_, err = management.Call[struct{}](ctx, client, "POST /projects/{project_id}/delete",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.DeleteProject(ctx, id)
		})
	if isMissing(err) {
		err = nil
	}
	return infer.DeleteResponse{}, err
}

func getProject(ctx context.Context, client *management.Client, id int64) (api.ProjectResponse, error) {
	project, err := management.Call[api.ProjectResponse](ctx, client, "GET /projects/{project_id}",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.GetProjectByID(ctx, id)
		})
	if err == nil && project.ID != id {
		return api.ProjectResponse{}, errors.New("project read returned a different identity")
	}
	return project, err
}

func patchProject(ctx context.Context, client *management.Client, id int64, body api.PlatformUpdateProjectArgs) (api.ProjectResponse, error) {
	project, err := management.Call[api.ProjectResponse](ctx, client, "PATCH /projects/{project_id}",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.UpdateProject(ctx, id, body)
		})
	if err == nil && project.ID != id {
		return api.ProjectResponse{}, errors.New("project update returned a different identity; inspect remote state")
	}
	return project, err
}

func projectState(project api.ProjectResponse) (ProjectState, error) {
	id, err := identity.FormatInteger(project.ID)
	if err != nil {
		return ProjectState{}, err
	}
	teamID, err := identity.FormatInteger(project.TeamID)
	if err != nil {
		return ProjectState{}, err
	}
	timestamp, err := identity.SafeTimestamp(project.CreateTime)
	if err != nil {
		return ProjectState{}, err
	}
	tags := nonNilTags(project.Tags)
	slices.Sort(tags)
	tags = slices.Compact(tags)
	return ProjectState{
		ProjectArgs: ProjectArgs{Name: project.Name, TeamID: &teamID, Slug: &project.Slug, Tags: &tags},
		ProjectID:   id, TeamSlug: &project.TeamSlug, CreateTime: &timestamp,
	}, nil
}

func clientFromContext(ctx context.Context) (*management.Client, error) {
	runtime := configuration.FromContext(ctx)
	if runtime == nil {
		return nil, errors.New("provider runtime is unavailable")
	}
	return runtime.Client()
}

func isMissing(err error) bool {
	var failure *management.Failure
	return errors.As(err, &failure) && failure.Kind == management.Missing
}

func partialProject(err error) error {
	return infer.ResourceInitFailedError{Reasons: []string{err.Error(), "Known project identity retained; reconcile this resource instead of creating another project."}}
}

func nonNilTags(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return slices.Clone(tags)
}

func equalOptional[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
