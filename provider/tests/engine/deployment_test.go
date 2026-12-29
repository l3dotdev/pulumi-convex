//go:build engine

package engine

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/oapi-codegen/nullable"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type deploymentService struct {
	mu        sync.Mutex
	clouds    map[string]api.PlatformDeploymentResponse0
	creates   int
	transfers int
	events    []string
}

func deploymentEngineFixture(t *testing.T) (*testutil.API, *deploymentService, *projectService) {
	t.Helper()
	fixture, projects := projectFixture(t)
	service := &deploymentService{clouds: map[string]api.PlatformDeploymentResponse0{}}
	reply := func(w http.ResponseWriter, value any) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(value); err != nil {
			t.Error(err)
		}
	}
	for _, id := range []int64{2, 3} {
		fixture.Handle(http.MethodGet, fmt.Sprintf("/v1/projects/%d", id), func(w http.ResponseWriter, r *http.Request) {
			team := int64(1)
			if id == 3 {
				team = 2
			}
			reply(w, api.ProjectResponse{ID: id, TeamID: team, Name: "Destination", Slug: "destination", TeamSlug: "team", Tags: []string{}, CreateTime: 100})
		})
	}
	fixture.Handle(http.MethodGet, "/v1/projects/{project}/list_deployments", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		id, err := identity.ParseInteger(r.PathValue("project"))
		if err != nil {
			t.Error(err)
		}
		result := []api.PlatformDeploymentResponse0{}
		for _, cloud := range service.clouds {
			if cloud.ProjectID == id {
				result = append(result, cloud)
			}
		}
		reply(w, result)
	})
	fixture.Handle(http.MethodPost, "/v1/projects/{project}/create_deployment", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		var body api.PlatformCreateDeploymentArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		id, err := identity.ParseInteger(r.PathValue("project"))
		if err != nil {
			t.Error(err)
		}
		service.creates++
		name := fmt.Sprintf("engine-cloud-%d", service.creates)
		region, class := body.Region.GetOrEmpty(), body.Class.GetOrEmpty()
		if region == "" {
			region = api.RegionName("aws-us-east-1")
		}
		if class == "" {
			class = "standard"
		}
		reference := body.Reference.GetOrEmpty()
		defaultStatus := !body.Reference.IsSpecified() && (string(body.Type) == "prod" || string(body.Type) == "dev")
		if body.IsDefault.IsSpecified() {
			defaultStatus = body.IsDefault.GetOrEmpty()
		}
		if reference == "" {
			reference = fmt.Sprintf("generated-%d", service.creates)
		}
		for _, other := range service.clouds {
			if other.ProjectID == id && (other.Reference == reference || defaultStatus && other.IsDefault && string(other.DeploymentType) == string(body.Type)) {
				t.Error("engine attempted a conflicting replacement before deleting the old deployment")
				w.WriteHeader(http.StatusConflict)
				return
			}
		}
		cloud := api.PlatformDeploymentResponse0{
			ID: int64(service.creates), Name: name, ProjectID: id, Kind: api.PlatformDeploymentResponse0Kind("cloud"),
			DeploymentType: api.DeploymentType(body.Type), Class: class, Region: region, Reference: reference,
			IsDefault: defaultStatus, CreateTime: 100, ExpiresAt: body.ExpiresAt,
			DeploymentURL: fmt.Sprintf("https://authoritative-%d.%s.fixture.invalid", service.creates, region),
		}
		service.clouds[name] = cloud
		service.events = append(service.events, "create/"+name)
		reply(w, cloud)
	})
	fixture.Handle(http.MethodGet, "/v1/deployments/{name}", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		cloud, exists := service.clouds[r.PathValue("name")]
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		reply(w, cloud)
	})
	fixture.Handle(http.MethodPatch, "/v1/deployments/{name}", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		name := r.PathValue("name")
		cloud, exists := service.clouds[name]
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body api.PlatformUpdateDeploymentArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Class.IsSpecified() {
			cloud.Class = body.Class.GetOrEmpty()
		}
		if body.Reference.IsSpecified() {
			cloud.Reference = body.Reference.GetOrEmpty()
		}
		if body.IsDefault.IsSpecified() {
			cloud.IsDefault = body.IsDefault.GetOrEmpty()
		}
		if body.DeploymentType.IsSpecified() {
			cloud.DeploymentType = body.DeploymentType.GetOrEmpty()
		}
		if body.DashboardEditConfirmation.IsSpecified() {
			cloud.DashboardEditConfirmation = body.DashboardEditConfirmation
		}
		if body.SendLogsToClient.IsSpecified() {
			cloud.SendLogsToClient = body.SendLogsToClient
		}
		if body.ExpiresAt.IsSpecified() {
			cloud.ExpiresAt = body.ExpiresAt
		}
		service.clouds[name] = cloud
		service.events = append(service.events, "patch/"+name)
		w.WriteHeader(http.StatusOK)
	})
	fixture.Handle(http.MethodPost, "/v1/deployments/{name}/transfer", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		name := r.PathValue("name")
		cloud, exists := service.clouds[name]
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body api.PlatformTransferDeploymentArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		cloud.ProjectID = body.DestinationProjectID
		service.clouds[name] = cloud
		service.transfers++
		service.events = append(service.events, "transfer/"+name)
		w.WriteHeader(http.StatusNoContent)
	})
	fixture.Handle(http.MethodPost, "/v1/deployments/{name}/delete", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		name := r.PathValue("name")
		if _, exists := service.clouds[name]; !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		delete(service.clouds, name)
		service.events = append(service.events, "delete/"+name)
		w.WriteHeader(http.StatusOK)
	})
	return fixture, service, projects
}

type fixtureDeployment struct {
	pulumi.CustomResourceState
	Name          pulumi.StringOutput `pulumi:"name"`
	DeploymentURL pulumi.StringOutput `pulumi:"deploymentUrl"`
}

func deploymentProgram(endpoint string, desired pulumi.Map, withProject bool, options ...pulumi.ResourceOption) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "fixture-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint),
			"teamId": pulumi.String("1"), "insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(0),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		args := pulumi.Map{}
		for key, value := range desired {
			args[key] = value
		}
		if withProject {
			var project fixtureProject
			if err := ctx.RegisterResource("convex:index:Project", "fixture-project", pulumi.Map{"name": pulumi.String("Fixture")},
				&project, pulumi.Provider(&provider), pulumi.Version(version.Version)); err != nil {
				return err
			}
			if args["projectId"] == nil {
				args["projectId"] = project.ID()
			}
		}
		var deployment fixtureDeployment
		resourceOptions := append([]pulumi.ResourceOption{pulumi.Provider(&provider), pulumi.Version(version.Version)}, options...)
		if err := ctx.RegisterResource("convex:index:Deployment", "fixture-deployment", args, &deployment, resourceOptions...); err != nil {
			return err
		}
		ctx.Export("deploymentName", deployment.Name)
		ctx.Export("deploymentId", deployment.ID())
		ctx.Export("deploymentUrl", deployment.DeploymentURL)
		return nil
	}
}

func TestDeploymentEngineLifecycleUpdatesTransfersAndReplacementOrdering(t *testing.T) {
	fixture, service, _ := deploymentEngineFixture(t)
	args := pulumi.Map{
		"deploymentType": pulumi.String("prod"), "region": pulumi.String("aws-eu-west-1"),
		"reference": pulumi.String("engine-ref"), "dashboardEditConfirmation": pulumi.String("enabled"),
		"sendLogsToClient": pulumi.String("disabled"),
		"expiration":       pulumi.Map{"mode": pulumi.String("at"), "at": pulumi.Float64(1900000000000)},
	}
	harness := newHarness(t, fixture, deploymentProgram(fixture.URL(), args, true))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != 0 {
		t.Fatalf("dependent-unknown deployment preview mutated API or failed: %v", err)
	}
	created, err := harness.stack.Up(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	name := created.Outputs["deploymentName"].Value.(string)
	if created.Outputs["deploymentId"].Value != name || created.Outputs["deploymentUrl"].Value != "https://authoritative-1.aws-eu-west-1.fixture.invalid" {
		t.Fatal("engine lost authoritative name/URL")
	}
	assertNoOp := func() {
		t.Helper()
		before := fixture.WriteCount()
		result, err := harness.stack.Up(t.Context())
		if err != nil || fixture.WriteCount() != before || result.Summary.ResourceChanges == nil ||
			(*result.Summary.ResourceChanges)["update"] != 0 {
			t.Fatalf("deployment engine reapply did not converge: %v", err)
		}
		assertNoSecret(t, result.StdOut, result.StdErr)
	}
	assertPreview := func() {
		t.Helper()
		before := fixture.WriteCount()
		if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != before {
			t.Fatalf("deployment preview mutated API or failed: %v", err)
		}
	}
	assertNoOp()
	args = pulumi.Map{
		"deploymentType": pulumi.String("dev"), "region": pulumi.String("aws-eu-west-1"), "isDefault": pulumi.Bool(false),
		"class": pulumi.String("s16"), "reference": pulumi.String("changed-ref"),
		"dashboardEditConfirmation": pulumi.String("default"), "sendLogsToClient": pulumi.String("default"),
		"expiration": pulumi.Map{"mode": pulumi.String("never")},
	}
	harness.stack.Workspace().SetProgram(deploymentProgram(fixture.URL(), args, true))
	assertPreview()
	before := fixture.WriteCount()
	updated, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != before+1 || updated.Outputs["deploymentName"].Value != name {
		t.Fatalf("settings update replaced deployment or did not use one PATCH: %v", err)
	}
	if _, err := harness.stack.Refresh(t.Context()); err != nil || fixture.WriteCount() != before+1 {
		t.Fatalf("refresh mutated deployment: %v", err)
	}
	assertNoOp()
	service.mu.Lock()
	cloud := service.clouds[name]
	cloud.Class, cloud.DashboardEditConfirmation = "s256", nullable.NewNullableWithValue(false)
	service.clouds[name] = cloud
	service.mu.Unlock()
	if _, err := harness.stack.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertPreview()
	before = fixture.WriteCount()
	if result, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before+1 || result.Outputs["deploymentName"].Value != name {
		t.Fatalf("deployment drift did not reconcile in-place: %v", err)
	}
	assertNoOp()
	args["projectId"] = pulumi.String("2")
	harness.stack.Workspace().SetProgram(deploymentProgram(fixture.URL(), args, true))
	before = fixture.WriteCount()
	if _, err := harness.stack.Preview(t.Context()); err == nil || fixture.WriteCount() != before {
		t.Fatal("engine accepted unconsented project move or mutated during failed preview")
	}
	args["allowProjectTransfer"] = pulumi.Bool(true)
	args["projectId"] = pulumi.String("3")
	harness.stack.Workspace().SetProgram(deploymentProgram(fixture.URL(), args, true))
	if _, err := harness.stack.Preview(t.Context()); err == nil || fixture.WriteCount() != before {
		t.Fatal("engine accepted cross-team project move or mutated during failed preview")
	}
	args["projectId"] = pulumi.String("2")
	harness.stack.Workspace().SetProgram(deploymentProgram(fixture.URL(), args, true))
	assertPreview()
	transferred, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != before+1 || transferred.Outputs["deploymentName"].Value != name {
		t.Fatalf("engine transfer did not retain identity: %v", err)
	}
	assertNoOp()
	// Retained reference requires delete-before-create.
	args["region"] = pulumi.String("aws-us-east-1")
	harness.stack.Workspace().SetProgram(deploymentProgram(fixture.URL(), args, true))
	assertPreview()
	replaced, err := harness.stack.Up(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	newName := replaced.Outputs["deploymentName"].Value.(string)
	service.mu.Lock()
	deleteIndex, createIndex := slices.Index(service.events, "delete/"+name), slices.Index(service.events, "create/"+newName)
	service.mu.Unlock()
	if name == newName || deleteIndex < 0 || createIndex < deleteIndex {
		t.Fatal("unique-reference replacement did not delete before create")
	}
	assertNoOp()
	// A non-default backend with a new reference can coexist.
	args["region"], args["reference"] = pulumi.String("aws-eu-west-1"), pulumi.String("replacement-ref")
	harness.stack.Workspace().SetProgram(deploymentProgram(fixture.URL(), args, true))
	assertPreview()
	replaced, err = harness.stack.Up(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	coexistingName := replaced.Outputs["deploymentName"].Value.(string)
	service.mu.Lock()
	deleteIndex, createIndex = slices.Index(service.events, "delete/"+newName), slices.Index(service.events, "create/"+coexistingName)
	service.mu.Unlock()
	if newName == coexistingName || createIndex < 0 || deleteIndex < createIndex {
		t.Fatal("nonconflicting replacement did not create before delete")
	}
	assertNoOp()
	if _, err := harness.stack.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if len(service.clouds) != 0 || service.transfers != 1 || service.creates != 3 {
		t.Fatal("engine lifecycle orphaned or unexpectedly recreated/transferred a backend")
	}
	assertNoSecret(t, created.StdOut, created.StdErr, updated.StdOut, updated.StdErr, transferred.StdOut, transferred.StdErr)
}

func TestDeploymentEngineImportConvergesWithoutAdoptingSettings(t *testing.T) {
	fixture, service, _ := deploymentEngineFixture(t)
	service.clouds["imported-cloud"] = api.PlatformDeploymentResponse0{
		ID: 9007199254740993, Name: "imported-cloud", ProjectID: 123, Kind: api.PlatformDeploymentResponse0Kind("cloud"),
		DeploymentType: api.DeploymentTypeProd, Region: api.RegionName("aws-eu-west-1"), Class: "s16", Reference: "imported-ref",
		IsDefault: true, CreateTime: 100, DeploymentURL: "https://imported.eu-west-1.fixture.invalid",
		DashboardEditConfirmation: nullable.NewNullableWithValue(true), ExpiresAt: nullable.NewNullableWithValue(int64(1900000000000)),
	}
	args := pulumi.Map{"projectId": pulumi.String("123"), "deploymentType": pulumi.String("prod")}
	harness := newHarness(t, fixture, deploymentProgram(fixture.URL(), args, false, pulumi.Import(pulumi.ID("imported-cloud")), pulumi.Protect(false)))
	imported, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 0 || imported.Outputs["deploymentName"].Value != "imported-cloud" {
		t.Fatalf("cloud import performed mutations or lost identity: %v", err)
	}
	harness.stack.Workspace().SetProgram(deploymentProgram(fixture.URL(), args, false))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != 0 {
		t.Fatalf("imported cloud preview did not converge: %v", err)
	}
	if result, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != 0 || result.Summary.ResourceChanges == nil ||
		(*result.Summary.ResourceChanges)["update"] != 0 {
		t.Fatalf("imported cloud reapply adopted optional settings: %v", err)
	}
	if _, err := harness.stack.Destroy(t.Context()); err != nil || fixture.WriteCount() != 1 {
		t.Fatalf("imported cloud destroy failed: %v", err)
	}
	assertNoSecret(t, imported.StdOut, imported.StdErr)
}
