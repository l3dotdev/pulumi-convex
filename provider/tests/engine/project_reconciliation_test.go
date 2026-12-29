//go:build engine

package engine

import (
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type projectService struct {
	mu                   sync.Mutex
	project              api.ProjectResponse
	exists               bool
	unmanagedDeployments int
	creates              int
}

func projectFixture(t *testing.T) (*testutil.API, *projectService) {
	t.Helper()
	fixture := testutil.NewAPI(t)
	service := &projectService{}
	reply := func(w http.ResponseWriter) {
		t.Helper()
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(service.project); err != nil {
			t.Error(err)
		}
	}
	fixture.Handle(http.MethodPost, "/v1/teams/1/create_project", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		var body api.PlatformCreateProjectArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.DeploymentType.IsSpecified() || body.DeploymentClass.IsSpecified() || body.DeploymentRegion.IsSpecified() {
			t.Error("engine project create requested an implicit deployment")
		}
		tags := body.Tags.GetOrEmpty()
		if tags == nil {
			tags = []string{}
		}
		service.exists, service.creates = true, service.creates+1
		service.project = api.ProjectResponse{ID: 123, TeamID: 1, TeamSlug: "team", Name: body.ProjectName, Slug: "fixture", Tags: tags, CreateTime: 100}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(api.PlatformCreateProjectResponse{ID: 123, ProjectID: 123, Slug: "fixture"}); err != nil {
			t.Error(err)
		}
	})
	fixture.Handle(http.MethodGet, "/v1/projects/123", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		if !service.exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		reply(w)
	})
	fixture.Handle(http.MethodPatch, "/v1/projects/123", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		var body api.PlatformUpdateProjectArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Name.IsSpecified() {
			service.project.Name = body.Name.GetOrEmpty()
		}
		if body.Slug.IsSpecified() {
			service.project.Slug = body.Slug.GetOrEmpty()
		}
		if body.Tags.IsSpecified() {
			service.project.Tags = body.Tags.GetOrEmpty()
		}
		reply(w)
	})
	fixture.Handle(http.MethodPost, "/v1/projects/123/delete", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		if !service.exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		service.exists = false
		// Simulate Convex's documented cascade, including objects absent from
		// the Pulumi graph. This is fixture evidence, not a live cascade test.
		service.unmanagedDeployments = 0
		w.WriteHeader(http.StatusOK)
	})
	return fixture, service
}

func TestProjectEngineNoOpUpdateDriftAndCascade(t *testing.T) {
	fixture, service := projectFixture(t)
	initial := pulumi.Map{
		"name": pulumi.String("Fixture"), "slug": pulumi.String("initial"),
		"tags": pulumi.StringArray{pulumi.String("base")},
	}
	harness := newHarness(t, fixture, projectProgramWithInputs(fixture.URL(), initial))
	if _, err := harness.stack.Preview(t.Context()); err != nil {
		t.Fatal(err)
	}
	if fixture.WriteCount() != 0 {
		t.Fatal("initial preview wrote to Management API")
	}
	if _, err := harness.stack.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := fixture.WriteCount()
	noop, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != before ||
		noop.Summary.ResourceChanges == nil || (*noop.Summary.ResourceChanges)["update"] != 0 {
		t.Fatalf("unchanged engine reapply did not converge: %v", err)
	}
	desired := pulumi.Map{
		"name": pulumi.String("Renamed"), "slug": pulumi.String("updated"),
		"tags": pulumi.StringArray{},
	}
	harness.stack.Workspace().SetProgram(projectProgramWithInputs(fixture.URL(), desired))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatalf("update preview mutated API: %v", err)
	}
	updated, err := harness.stack.Up(t.Context())
	if err != nil || updated.Outputs["projectId"].Value != "123" || fixture.WriteCount() != before+1 {
		t.Fatalf("in-place engine update: %v", err)
	}
	service.mu.Lock()
	if service.project.Name != "Renamed" || service.project.Slug != "updated" || len(service.project.Tags) != 0 {
		t.Error("engine did not apply all metadata or clear tags")
	}
	service.project.Name = "External drift"
	service.unmanagedDeployments = 2
	service.mu.Unlock()
	before = fixture.WriteCount()
	if _, err := harness.stack.Refresh(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatalf("refresh mutated API: %v", err)
	}
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatalf("drift preview mutated API: %v", err)
	}
	if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before+1 {
		t.Fatalf("drift did not reconcile in place: %v", err)
	}
	if _, err := harness.stack.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.exists || service.unmanagedDeployments != 0 || service.creates != 1 {
		t.Fatal("cascade or stable project identity behavior regressed")
	}
	assertNoSecret(t, noop.StdOut, noop.StdErr, updated.StdOut, updated.StdErr)
}

func TestProjectEngineImportConvergesWithoutCreate(t *testing.T) {
	fixture, service := projectFixture(t)
	service.mu.Lock()
	service.exists = true
	service.project = api.ProjectResponse{
		ID: 123, TeamID: 1, TeamSlug: "team", Name: "Imported",
		Slug: "imported", Tags: []string{"existing"}, CreateTime: 100,
	}
	service.mu.Unlock()
	inputs := pulumi.Map{"name": pulumi.String("Imported")}
	harness := newHarness(t, fixture, projectProgramWithInputs(fixture.URL(), inputs,
		pulumi.Import(pulumi.ID("123")), pulumi.Protect(false)))
	imported, err := harness.stack.Up(t.Context())
	if err != nil || imported.Outputs["projectId"].Value != "123" || fixture.WriteCount() != 0 {
		t.Fatalf("engine import performed creation/mutation: %v", err)
	}
	harness.stack.Workspace().SetProgram(projectProgramWithInputs(fixture.URL(), inputs))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != 0 {
		t.Fatalf("imported preview did not converge: %v", err)
	}
	reapplied, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 0 || reapplied.Summary.ResourceChanges == nil ||
		(*reapplied.Summary.ResourceChanges)["update"] != 0 {
		t.Fatalf("imported reapply did not converge: %v", err)
	}
	service.mu.Lock()
	if service.creates != 0 || !slices.Equal(service.project.Tags, []string{"existing"}) || service.project.Slug != "imported" {
		t.Error("import adopted/changed unrelated metadata")
	}
	service.mu.Unlock()
	assertNoSecret(t, imported.StdOut, imported.StdErr, reapplied.StdOut, reapplied.StdErr)
}
