//go:build engine

package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/pulumi/pulumi/sdk/v3/go/common/apitype"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type variableKey struct {
	project int64
	kind    api.DeploymentType
	name    string
}
type variableService struct {
	mu       sync.Mutex
	values   map[variableKey]string
	changes  []api.DefaultEnvironmentVariableChangeArgs
	rollouts int
}

func variableEngineFixture(t *testing.T, fixture *testutil.API) *variableService {
	t.Helper()
	service := &variableService{values: map[variableKey]string{}}
	fixture.Handle(http.MethodGet, "/v1/projects/{project}/list_default_environment_variables", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		project, err := identity.ParseInteger(r.PathValue("project"))
		if err != nil {
			t.Error(err)
		}
		query := r.URL.Query()
		items := []api.DefaultEnvironmentVariableResponse{}
		for key, value := range service.values {
			if key.project != project || query.Has("name") && key.name != query.Get("name") {
				continue
			}
			// Deliberately coalesce other types; provider must still select the
			// requested tuple, not claim all types returned in an entry.
			found := -1
			for index, item := range items {
				if item.Name == key.name && item.Value == value {
					found = index
					break
				}
			}
			if found < 0 {
				items = append(items, api.DefaultEnvironmentVariableResponse{Name: key.name, Value: value, DeploymentTypes: []api.DeploymentType{key.kind}})
			} else {
				items[found].DeploymentTypes = append(items[found].DeploymentTypes, key.kind)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(api.PaginatedDefaultEnvironmentVariablesResponse{Items: items, Pagination: api.PaginationMetadata{HasMore: false}}); err != nil {
			t.Error(err)
		}
	})
	fixture.Handle(http.MethodPost, "/v1/projects/{project}/update_default_environment_variables", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		project, err := identity.ParseInteger(r.PathValue("project"))
		if err != nil {
			t.Error(err)
		}
		var body api.UpdateDefaultEnvironmentVariablesArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if len(body.Changes) == 0 {
			t.Error("engine default-variable mutation contained no tuples")
		}
		seen := map[variableKey]bool{}
		for _, change := range body.Changes {
			key := variableKey{project, change.DeploymentType, change.Name}
			if seen[key] {
				t.Error("engine batch repeated a tuple")
			}
			seen[key] = true
			if (change.Value.IsNull() || change.ApplyToExistingDeployments != nil && *change.ApplyToExistingDeployments) &&
				len(body.Changes) != 1 {
				t.Error("engine aggregated a propagation or deletion")
			}
			service.changes = append(service.changes, change)
			if change.ApplyToExistingDeployments == nil {
				t.Error("propagation default was not explicit")
			} else if *change.ApplyToExistingDeployments {
				// Submission evidence only: the fixture does not claim any
				// running deployment has applied this asynchronous request.
				service.rollouts++
			}
			if change.Value.IsNull() {
				delete(service.values, key)
			} else if change.Value.IsSpecified() {
				service.values[key] = change.Value.GetOrEmpty()
			} else {
				t.Error("mutation omitted value")
			}
		}
		w.WriteHeader(http.StatusOK)
	})
	return service
}

type fixtureVariable struct {
	pulumi.CustomResourceState
	Value pulumi.StringOutput `pulumi:"value"`
}

func variableProgram(endpoint string, desired pulumi.Map, withProject bool, options ...pulumi.ResourceOption) pulumi.RunFunc {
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
		var variable fixtureVariable
		opts := append([]pulumi.ResourceOption{pulumi.Provider(&provider), pulumi.Version(version.Version)}, options...)
		if err := ctx.RegisterResource("convex:index:DefaultEnvironmentVariable", "fixture-variable", args, &variable, opts...); err != nil {
			return err
		}
		ctx.Export("variableId", variable.ID())
		ctx.Export("value", variable.Value)
		return nil
	}
}

func assertVariableSecrets(t *testing.T, harness *harness, id string, secrets []string, diagnostics ...string) {
	t.Helper()
	for _, text := range diagnostics {
		for _, secret := range secrets {
			if strings.Contains(text, secret) {
				t.Fatal("engine diagnostics exposed a default-variable value")
			}
		}
	}
	// Automation API ExportStack intentionally requests --show-secrets. Use the
	// same private workspace but a normal encrypted export for this assertion.
	ws := harness.stack.Workspace()
	environment := []string{}
	for key, value := range ws.GetEnvVars() {
		environment = append(environment, key+"="+value)
	}
	output, _, _, err := installedPulumi(t).Run(t.Context(), ws.WorkDir(), nil, nil, nil, environment, "stack", "export", "--stack", harness.stack.Name())
	if err != nil {
		t.Fatal("could not export encrypted fixture checkpoint")
	}
	for _, secret := range secrets {
		if strings.Contains(output, secret) {
			t.Fatal("checkpoint stored a default-variable secret as plaintext")
		}
	}
	var deployment apitype.UntypedDeployment
	if err := json.Unmarshal([]byte(output), &deployment); err != nil {
		t.Fatal(err)
	}
	var checkpoint apitype.DeploymentV3
	if err := json.Unmarshal(deployment.Deployment, &checkpoint); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, resource := range checkpoint.Resources {
		if resource.Type != "convex:index:DefaultEnvironmentVariable" || string(resource.ID) != id {
			continue
		}
		found = true
		for _, values := range []map[string]any{resource.Inputs, resource.Outputs} {
			secret, ok := values["value"].(map[string]any)
			if !ok || secret["ciphertext"] == nil {
				t.Fatal("default-variable inputs/outputs lack encrypted secret envelopes")
			}
		}
	}
	if !found {
		t.Fatal("default-variable identity missing from encrypted checkpoint")
	}
}

func TestDefaultVariableEngineLifecycleSecretsDriftReplacementAndPropagation(t *testing.T) {
	fixture, projects := projectFixture(t)
	service := variableEngineFixture(t, fixture)
	args := pulumi.Map{"deploymentType": pulumi.String("prod"), "name": pulumi.String("CONFIG"), "value": pulumi.String("engine-variable-secret-one")}
	harness := newHarness(t, fixture, variableProgram(fixture.URL(), args, true))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != 0 {
		t.Fatalf("unknown-project variable preview mutated API or failed: %v", err)
	}
	created, err := harness.stack.Up(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := created.Outputs["variableId"].Value.(string)
	if id != "v1/default-variable/123/prod/CONFIG" || !created.Outputs["value"].Secret {
		t.Fatal("engine lost tuple identity or secret output classification")
	}
	assertVariableSecrets(t, harness, id, []string{"engine-variable-secret-one"}, created.StdOut, created.StdErr)
	assertNoOp := func() {
		t.Helper()
		before := fixture.WriteCount()
		result, err := harness.stack.Up(t.Context())
		if err != nil || fixture.WriteCount() != before || result.Summary.ResourceChanges == nil || (*result.Summary.ResourceChanges)["update"] != 0 {
			t.Fatalf("default-variable reapply did not converge: %v", err)
		}
		assertNoSecret(t, result.StdOut, result.StdErr)
	}
	assertNoOp()
	service.mu.Lock()
	service.values[variableKey{123, api.DeploymentTypeDev, "CONFIG"}] = "unmanaged-secret-value"
	service.mu.Unlock()
	args["value"] = pulumi.String("engine-variable-secret-two")
	args["applyToExistingDeployments"] = pulumi.Bool(true)
	harness.stack.Workspace().SetProgram(variableProgram(fixture.URL(), args, true))
	before := fixture.WriteCount()
	preview, err := harness.stack.Preview(t.Context())
	if err != nil || fixture.WriteCount() != before {
		t.Fatalf("secret-value/rollout preview mutated API: %v", err)
	}
	updated, err := harness.stack.Up(t.Context())
	if err != nil || updated.Outputs["variableId"].Value != id || fixture.WriteCount() != before+1 {
		t.Fatalf("secret value did not update in place: %v", err)
	}
	assertVariableSecrets(t, harness, id, []string{"engine-variable-secret-one", "engine-variable-secret-two"}, preview.StdOut, preview.StdErr, updated.StdOut, updated.StdErr)
	assertNoOp()
	service.mu.Lock()
	if service.rollouts != 1 || service.values[variableKey{123, api.DeploymentTypeDev, "CONFIG"}] != "unmanaged-secret-value" {
		t.Error("rollout submission repeated or affected another type")
	}
	service.values[variableKey{123, api.DeploymentTypeProd, "CONFIG"}] = "external-secret-drift"
	service.mu.Unlock()
	before = fixture.WriteCount()
	if _, err := harness.stack.Refresh(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("variable refresh mutated API")
	}
	assertVariableSecrets(t, harness, id, []string{"external-secret-drift"})
	restored, err := harness.stack.Up(t.Context())
	if err != nil || restored.Outputs["variableId"].Value != id || fixture.WriteCount() != before+1 {
		t.Fatalf("variable drift did not reconcile: %v", err)
	}
	args["applyToExistingDeployments"] = pulumi.Bool(false)
	harness.stack.Workspace().SetProgram(variableProgram(fixture.URL(), args, true))
	before = fixture.WriteCount()
	if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("disabling propagation performed remote write")
	}
	args["name"] = pulumi.String("RENAMED")
	harness.stack.Workspace().SetProgram(variableProgram(fixture.URL(), args, true))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("tuple replacement preview mutated API")
	}
	replaced, err := harness.stack.Up(t.Context())
	if err != nil || replaced.Outputs["variableId"].Value == id || fixture.WriteCount() != before+2 {
		t.Fatalf("identity replacement did not isolate new/old tuples: %v", err)
	}
	service.mu.Lock()
	if service.values[variableKey{123, api.DeploymentTypeDev, "CONFIG"}] != "unmanaged-secret-value" {
		t.Error("tuple replacement affected another type")
	}
	service.mu.Unlock()
	assertNoOp()
	if _, err := harness.stack.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	service.mu.Lock()
	if _, exists := service.values[variableKey{123, api.DeploymentTypeProd, "RENAMED"}]; exists {
		t.Error("destroy retained owned variable")
	}
	service.mu.Unlock()
	projects.mu.Lock()
	defer projects.mu.Unlock()
	if projects.exists {
		t.Fatal("fixture project was not destroyed")
	}
}

func TestDefaultVariableEngineImportSecretsAndIdempotentDeletion(t *testing.T) {
	fixture := testutil.NewAPI(t)
	service := variableEngineFixture(t, fixture)
	service.values[variableKey{1, api.DeploymentTypeProd, "CONFIG"}] = "imported-variable-secret"
	service.values[variableKey{1, api.DeploymentTypeDev, "CONFIG"}] = "imported-variable-secret"
	args := pulumi.Map{"projectId": pulumi.String("1"), "deploymentType": pulumi.String("prod"), "name": pulumi.String("CONFIG"), "value": pulumi.String("imported-variable-secret")}
	harness := newHarness(t, fixture, variableProgram(fixture.URL(), args, false, pulumi.Import(pulumi.ID("v1/default-variable/1/prod/CONFIG")), pulumi.Protect(false)))
	imported, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 0 || !imported.Outputs["value"].Secret {
		t.Fatalf("import wrote values or lost secrets: %v", err)
	}
	assertVariableSecrets(t, harness, "v1/default-variable/1/prod/CONFIG", []string{"imported-variable-secret"}, imported.StdOut, imported.StdErr)
	harness.stack.Workspace().SetProgram(variableProgram(fixture.URL(), args, false))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != 0 {
		t.Fatal("imported tuple preview did not converge")
	}
	if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != 0 {
		t.Fatal("imported tuple reapplied an upsert")
	}
	// Simulate an external deletion and let engine destroy observe absence.
	service.mu.Lock()
	delete(service.values, variableKey{1, api.DeploymentTypeProd, "CONFIG"})
	service.mu.Unlock()
	if _, err := harness.stack.Destroy(context.Background()); err != nil || fixture.WriteCount() != 0 {
		t.Fatal("already-absent default deletion was not idempotent")
	}
}
