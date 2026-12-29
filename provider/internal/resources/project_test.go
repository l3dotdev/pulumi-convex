package resources

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func pointer[T any](value T) *T { return &value }

type projectFixture struct {
	mu           sync.Mutex
	project      api.ProjectResponse
	exists       bool
	readStatus   int
	patchStatus  int
	deleteStatus int
	creates      int
}

func newProjectFixture(t *testing.T) (context.Context, *testutil.API, *projectFixture) {
	t.Helper()
	fixture := testutil.NewAPI(t)
	state := &projectFixture{}
	writeJSON := func(w http.ResponseWriter, value any) {
		t.Helper()
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(value); err != nil {
			t.Error(err)
		}
	}
	fixture.Handle(http.MethodPost, "/v1/teams/1/create_project", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		defer state.mu.Unlock()
		var body api.PlatformCreateProjectArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		state.creates++
		tags := nonNilTags(body.Tags.GetOrEmpty())
		state.exists = true
		state.project = api.ProjectResponse{
			ID: 9007199254740993, TeamID: 1, Name: body.ProjectName,
			Slug: "generated", TeamSlug: "fixture-team", CreateTime: 100, Tags: tags,
		}
		writeJSON(w, api.PlatformCreateProjectResponse{ID: state.project.ID, ProjectID: state.project.ID, Slug: state.project.Slug})
	})
	fixture.Handle(http.MethodGet, "/v1/projects/9007199254740993", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		defer state.mu.Unlock()
		if state.readStatus != 0 {
			w.WriteHeader(state.readStatus)
			return
		}
		if !state.exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeJSON(w, state.project)
	})
	fixture.Handle(http.MethodPatch, "/v1/projects/9007199254740993", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		defer state.mu.Unlock()
		if state.patchStatus != 0 {
			w.WriteHeader(state.patchStatus)
			return
		}
		var body api.PlatformUpdateProjectArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Name.IsSpecified() {
			state.project.Name = body.Name.GetOrEmpty()
		}
		if body.Slug.IsSpecified() {
			state.project.Slug = body.Slug.GetOrEmpty()
		}
		if body.Tags.IsSpecified() {
			state.project.Tags = nonNilTags(body.Tags.GetOrEmpty())
		}
		writeJSON(w, state.project)
	})
	fixture.Handle(http.MethodPost, "/v1/projects/9007199254740993/delete", func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		defer state.mu.Unlock()
		if state.deleteStatus != 0 {
			w.WriteHeader(state.deleteStatus)
			return
		}
		if !state.exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		state.exists = false
		w.WriteHeader(http.StatusOK)
	})
	runtime := configuration.NewWithTransport(func(string) string { return "" }, fixture.Transport())
	if err := runtime.Configure(t.Context(), p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New("fixture-token"), "endpoint": property.New(fixture.URL()),
		"insecureDevelopment": property.New(true), "teamId": property.New("1"), "maxRetries": property.New(float64(0)),
	})}); err != nil {
		t.Fatal(err)
	}
	return runtime.Context(t.Context()), fixture, state
}

func TestProjectCheckUnknownsAndTagNormalization(t *testing.T) {
	t.Parallel()
	ctx, fixture, _ := newProjectFixture(t)
	project := &Project{}
	checked, err := project.Check(ctx, infer.CheckRequest{NewInputs: property.NewMap(map[string]property.Value{
		"name": property.New("Fixture"), "tags": property.New([]property.Value{property.New("b"), property.New("a"), property.New("b")}),
	})})
	if err != nil || len(checked.Failures) != 0 || checked.Inputs.TeamID == nil || *checked.Inputs.TeamID != "1" ||
		checked.Inputs.Tags == nil || !slices.Equal(*checked.Inputs.Tags, []string{"a", "b"}) {
		t.Fatalf("project input normalization: %v %v", err, checked.Failures)
	}
	unknown, err := project.Check(ctx, infer.CheckRequest{NewInputs: property.NewMap(map[string]property.Value{
		"name": property.New(property.Computed), "teamId": property.New(property.Computed),
	})})
	if err != nil || len(unknown.Failures) != 0 {
		t.Fatalf("unknown dependency rejected: %v", err)
	}
	for _, values := range []map[string]property.Value{
		{"name": property.New("")},
		{"name": property.New("Fixture"), "teamId": property.New("9223372036854775808")},
		{"name": property.New("Fixture"), "slug": property.New("")},
	} {
		checked, err := project.Check(ctx, infer.CheckRequest{NewInputs: property.NewMap(values)})
		if err != nil || len(checked.Failures) == 0 {
			t.Fatal("invalid project inputs accepted")
		}
	}
	if len(fixture.Records()) != 0 {
		t.Fatal("project Check performed an API call")
	}
}

func TestProjectLifecycleAndEmptyTags(t *testing.T) {
	t.Parallel()
	ctx, fixture, _ := newProjectFixture(t)
	project := &Project{}
	args := ProjectArgs{Name: "Fixture", TeamID: pointer("1"), Slug: pointer("wanted"), Tags: pointer([]string{"a", "b"})}
	if _, err := project.Create(ctx, infer.CreateRequest[ProjectArgs]{Inputs: args, DryRun: true}); err != nil || len(fixture.Records()) != 0 {
		t.Fatal("preview create contacted the API")
	}
	created, err := project.Create(ctx, infer.CreateRequest[ProjectArgs]{Inputs: args})
	if err != nil || created.ID != "9007199254740993" || created.Output.Slug == nil || *created.Output.Slug != "wanted" {
		t.Fatalf("project create/slug patch: %v", err)
	}
	records := fixture.Records()
	var body map[string]json.RawMessage
	if err := json.Unmarshal(records[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"deploymentType", "deploymentClass", "deploymentRegion"} {
		if _, exists := body[forbidden]; exists {
			t.Fatalf("project creation implicitly requested %s", forbidden)
		}
	}
	before := fixture.WriteCount()
	diff, err := project.Diff(ctx, infer.DiffRequest[ProjectArgs, ProjectState]{State: created.Output, Inputs: args})
	if err != nil || diff.HasChanges {
		t.Fatal("unchanged project did not converge")
	}
	unchanged, err := project.Update(ctx, infer.UpdateRequest[ProjectArgs, ProjectState]{ID: created.ID, State: created.Output, Inputs: args})
	if err != nil || fixture.WriteCount() != before {
		t.Fatal("unchanged project update wrote to API")
	}
	args.Name, args.Slug, args.Tags = "Renamed", pointer("next"), pointer([]string{})
	if _, err := project.Update(ctx, infer.UpdateRequest[ProjectArgs, ProjectState]{ID: created.ID, State: unchanged.Output, Inputs: args, DryRun: true}); err != nil || fixture.WriteCount() != before {
		t.Fatal("preview update wrote to API")
	}
	updated, err := project.Update(ctx, infer.UpdateRequest[ProjectArgs, ProjectState]{ID: created.ID, State: unchanged.Output, Inputs: args})
	if err != nil || updated.Output.Name != "Renamed" || updated.Output.Tags == nil || len(*updated.Output.Tags) != 0 {
		t.Fatalf("metadata update/empty tags: %v", err)
	}
	last := fixture.Records()[len(fixture.Records())-1]
	if err := json.Unmarshal(last.Body, &body); err != nil || string(body["tags"]) != "[]" {
		t.Fatal("empty tag update was not serialized as []")
	}
	diff, err = project.Diff(ctx, infer.DiffRequest[ProjectArgs, ProjectState]{State: updated.Output, Inputs: args})
	if err != nil || diff.HasChanges {
		t.Fatal("empty tags caused a perpetual diff")
	}
	if _, err := project.Delete(ctx, infer.DeleteRequest[ProjectState]{ID: created.ID, State: updated.Output}); err != nil {
		t.Fatal(err)
	}
	if _, err := project.Delete(ctx, infer.DeleteRequest[ProjectState]{ID: created.ID, State: updated.Output}); err != nil {
		t.Fatal("already missing project delete did not succeed")
	}
}

func TestProjectReadImportAndAuthorization(t *testing.T) {
	t.Parallel()
	ctx, _, remote := newProjectFixture(t)
	project := &Project{}
	args := ProjectArgs{Name: "Fixture", TeamID: pointer("1")}
	created, err := project.Create(ctx, infer.CreateRequest[ProjectArgs]{Inputs: args})
	if err != nil {
		t.Fatal(err)
	}
	imported, err := project.Read(ctx, infer.ReadRequest[ProjectArgs, ProjectState]{ID: created.ID})
	if err != nil || imported.Inputs.Name != "Fixture" || imported.Inputs.TeamID == nil ||
		imported.Inputs.Slug == nil || imported.Inputs.Tags == nil {
		t.Fatalf("decimal-ID import reconstruction: %v", err)
	}
	refreshed, err := project.Read(ctx, infer.ReadRequest[ProjectArgs, ProjectState]{ID: created.ID, Inputs: args, State: created.Output})
	if err != nil || refreshed.Inputs.Slug != nil || refreshed.Inputs.Tags != nil {
		t.Fatal("refresh adopted unmanaged optional metadata")
	}
	remote.mu.Lock()
	remote.readStatus, remote.deleteStatus = 403, 403
	remote.mu.Unlock()
	_, err = project.Read(ctx, infer.ReadRequest[ProjectArgs, ProjectState]{ID: created.ID, Inputs: args})
	var failure *management.Failure
	if !errors.As(err, &failure) || failure.Kind != management.Authorization {
		t.Fatal("forbidden read became absence")
	}
	if _, err := project.Delete(ctx, infer.DeleteRequest[ProjectState]{ID: created.ID}); err == nil {
		t.Fatal("forbidden delete was ignored")
	}
	remote.mu.Lock()
	remote.readStatus, remote.exists = 0, false
	remote.mu.Unlock()
	missing, err := project.Read(ctx, infer.ReadRequest[ProjectArgs, ProjectState]{ID: created.ID, Inputs: args})
	if err != nil || missing.ID != "" {
		t.Fatal("missing project not removed from state")
	}
}

func TestProjectPartialCreateRecoveryDoesNotCreateAgain(t *testing.T) {
	t.Parallel()
	for _, stage := range []string{"patch", "read"} {
		t.Run(stage, func(t *testing.T) {
			ctx, fixture, remote := newProjectFixture(t)
			project := &Project{}
			args := ProjectArgs{Name: "Fixture", TeamID: pointer("1")}
			remote.mu.Lock()
			if stage == "patch" {
				args.Slug = pointer("wanted")
				remote.patchStatus = 403
			} else {
				remote.readStatus = 503
			}
			remote.mu.Unlock()
			created, err := project.Create(ctx, infer.CreateRequest[ProjectArgs]{Inputs: args})
			var partial infer.ResourceInitFailedError
			if !errors.As(err, &partial) || created.ID != "9007199254740993" || created.Output.ProjectID != created.ID {
				t.Fatalf("known identity not retained: %v", err)
			}
			if stage == "patch" && (created.Output.Slug == nil || *created.Output.Slug != "generated") {
				t.Fatal("failed slug patch was recorded as successful")
			}
			remote.mu.Lock()
			remote.patchStatus, remote.readStatus = 0, 0
			remote.mu.Unlock()
			diff, err := project.Diff(ctx, infer.DiffRequest[ProjectArgs, ProjectState]{State: created.Output, Inputs: args})
			if err != nil || !diff.HasChanges {
				t.Fatal("partial initialization did not request reconciliation")
			}
			updated, err := project.Update(ctx, infer.UpdateRequest[ProjectArgs, ProjectState]{ID: created.ID, State: created.Output, Inputs: args})
			if err != nil || updated.Output.CreateTime == nil {
				t.Fatalf("partial initialization was not completed: %v", err)
			}
			remote.mu.Lock()
			creates := remote.creates
			remote.mu.Unlock()
			if creates != 1 {
				t.Fatal("reconciliation issued another create")
			}
			if len(fixture.Records()) < 3 {
				t.Fatal("partial fixture did not exercise follow-up calls")
			}
		})
	}
}

func TestProjectTeamChangeRequiresReplacementAndNoWrites(t *testing.T) {
	t.Parallel()
	ctx, fixture, _ := newProjectFixture(t)
	project := &Project{}
	args := ProjectArgs{Name: "Fixture", TeamID: pointer("1")}
	created, err := project.Create(ctx, infer.CreateRequest[ProjectArgs]{Inputs: args})
	if err != nil {
		t.Fatal(err)
	}
	args.TeamID = pointer("2")
	before := fixture.WriteCount()
	diff, err := project.Diff(ctx, infer.DiffRequest[ProjectArgs, ProjectState]{State: created.Output, Inputs: args})
	if err != nil || diff.DetailedDiff["teamId"].Kind != p.UpdateReplace {
		t.Fatal("project team change was not identified as replacement")
	}
	if _, err := project.Update(ctx, infer.UpdateRequest[ProjectArgs, ProjectState]{ID: created.ID, State: created.Output, Inputs: args}); err == nil || fixture.WriteCount() != before {
		t.Fatal("team change attempted an undocumented transfer")
	}
}

func TestProjectStateAndIDValidation(t *testing.T) {
	t.Parallel()
	project := &Project{}
	for _, id := range []string{"-1", "01", "9223372036854775808"} {
		if _, err := project.Read(context.Background(), infer.ReadRequest[ProjectArgs, ProjectState]{ID: id}); err == nil {
			t.Fatal("malformed import ID accepted")
		}
		if _, err := project.Delete(context.Background(), infer.DeleteRequest[ProjectState]{ID: id}); err == nil {
			t.Fatal("malformed delete ID accepted")
		}
	}
	state, err := projectState(api.ProjectResponse{ID: 1, TeamID: 2, Tags: []string{"b", "a", "a"}})
	if err != nil || !reflect.DeepEqual(*state.Tags, []string{"a", "b"}) {
		t.Fatal("authoritative tag normalization failed")
	}
	for _, remote := range []api.ProjectResponse{
		{ID: -1, TeamID: 1}, {ID: 1, TeamID: -1}, {ID: 1, TeamID: 1, CreateTime: 1 << 53},
	} {
		if _, err := projectState(remote); err == nil {
			t.Fatal("invalid authoritative ID/timestamp accepted")
		}
	}
}

func TestProjectValidationAndUnavailableRuntimePaths(t *testing.T) {
	t.Parallel()
	project := &Project{}
	args := ProjectArgs{Name: "Fixture", TeamID: pointer("1")}
	if _, err := project.Create(context.Background(), infer.CreateRequest[ProjectArgs]{Inputs: args}); err == nil {
		t.Fatal("create without runtime succeeded")
	}
	if _, err := project.Read(context.Background(), infer.ReadRequest[ProjectArgs, ProjectState]{ID: "123"}); err == nil {
		t.Fatal("read without runtime succeeded")
	}
	if _, err := project.Delete(context.Background(), infer.DeleteRequest[ProjectState]{ID: "123"}); err == nil {
		t.Fatal("delete without runtime succeeded")
	}
	complete := ProjectState{ProjectArgs: args, ProjectID: "123", CreateTime: pointer(float64(100)), TeamSlug: pointer("team")}
	changed := args
	changed.Name = "Changed"
	if _, err := project.Update(context.Background(), infer.UpdateRequest[ProjectArgs, ProjectState]{ID: "123", State: complete, Inputs: changed}); err == nil {
		t.Fatal("update without runtime succeeded")
	}
	if _, err := project.Update(context.Background(), infer.UpdateRequest[ProjectArgs, ProjectState]{ID: "invalid", State: complete, Inputs: changed}); err == nil {
		t.Fatal("update with invalid ID succeeded")
	}
	ctx, fixture, _ := newProjectFixture(t)
	for _, team := range []*string{nil, pointer("01")} {
		args.TeamID = team
		if _, err := project.Create(ctx, infer.CreateRequest[ProjectArgs]{Inputs: args}); err == nil {
			t.Fatal("unresolved/invalid apply team accepted")
		}
	}
	checked, err := project.Check(context.Background(), infer.CheckRequest{NewInputs: property.NewMap(map[string]property.Value{
		"name": property.New("Fixture"),
	})})
	if err != nil || len(checked.Failures) == 0 {
		t.Fatal("missing team without provider default accepted")
	}
	checked, err = project.Check(ctx, infer.CheckRequest{NewInputs: property.NewMap(map[string]property.Value{
		"name": property.New(true),
	})})
	if err != nil || len(checked.Failures) == 0 {
		t.Fatal("malformed project input type accepted")
	}
	if len(fixture.Records()) != 0 {
		t.Fatal("local validation contacted API")
	}
}

func TestProjectRejectsInconsistentAuthoritativeResponses(t *testing.T) {
	t.Parallel()
	ctx, _, remote := newProjectFixture(t)
	project := &Project{}
	args := ProjectArgs{Name: "Fixture", TeamID: pointer("1")}
	created, err := project.Create(ctx, infer.CreateRequest[ProjectArgs]{Inputs: args})
	if err != nil {
		t.Fatal(err)
	}
	remote.mu.Lock()
	remote.project.ID = 999
	remote.mu.Unlock()
	if _, err := project.Read(ctx, infer.ReadRequest[ProjectArgs, ProjectState]{ID: created.ID, Inputs: args}); err == nil {
		t.Fatal("read adopted an inconsistent identity")
	}
	changed := args
	changed.Name = "Changed"
	if _, err := project.Update(ctx, infer.UpdateRequest[ProjectArgs, ProjectState]{ID: created.ID, State: created.Output, Inputs: changed}); err == nil {
		t.Fatal("update adopted an inconsistent identity")
	}
	remote.mu.Lock()
	remote.project.ID, remote.project.TeamID = 9007199254740993, -1
	remote.mu.Unlock()
	if _, err := project.Read(ctx, infer.ReadRequest[ProjectArgs, ProjectState]{ID: created.ID, Inputs: args}); err == nil {
		t.Fatal("read adopted an invalid team identity")
	}
	if _, err := project.Update(ctx, infer.UpdateRequest[ProjectArgs, ProjectState]{ID: created.ID, State: created.Output, Inputs: changed}); err == nil {
		t.Fatal("update adopted an invalid team identity")
	}
}
