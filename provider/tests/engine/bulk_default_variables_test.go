//go:build engine

package engine

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/pulumi/pulumi/sdk/v3/go/auto/optup"
	"github.com/pulumi/pulumi/sdk/v3/go/common/apitype"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func bulkVariableName(index int) string  { return fmt.Sprintf("BULK_%03d", index) }
func bulkVariableValue(index int) string { return fmt.Sprintf("bulk-value-secret-%03d", index) }

func bulkVariableProgram(endpoint string, count, batchSize int, propagate bool) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		config := pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint),
			"insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(0),
		}
		if batchSize != 0 {
			config["defaultVariableBatchSize"] = pulumi.Int(batchSize)
		}
		if err := ctx.RegisterResource("pulumi:providers:convex", "fixture-provider", config, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		ids, values := pulumi.Map{}, pulumi.Map{}
		for index := range count {
			name := bulkVariableName(index)
			var variable fixtureVariable
			if err := ctx.RegisterResource("convex:index:DefaultEnvironmentVariable", name, pulumi.Map{
				"projectId": pulumi.String("1"), "deploymentType": pulumi.String("prod"),
				"name": pulumi.String(name), "value": pulumi.String(bulkVariableValue(index)),
				"applyToExistingDeployments": pulumi.Bool(propagate),
			}, &variable, pulumi.Provider(&provider), pulumi.Version(version.Version)); err != nil {
				return err
			}
			ids[name], values[name] = variable.ID(), variable.Value
		}
		ctx.Export("ids", ids)
		ctx.Export("values", values)
		return nil
	}
}

// Normal CLI export deliberately does not pass --show-secrets.
func encryptedVariableCheckpoint(t *testing.T, harness *harness) []apitype.ResourceV3 {
	t.Helper()
	ws := harness.stack.Workspace()
	environment := []string{}
	for key, value := range ws.GetEnvVars() {
		environment = append(environment, key+"="+value)
	}
	output, _, _, err := installedPulumi(t).Run(t.Context(), ws.WorkDir(), nil, nil, nil, environment,
		"stack", "export", "--stack", harness.stack.Name())
	if err != nil {
		t.Fatal("could not export encrypted variable checkpoint")
	}
	if strings.Contains(output, "bulk-value-secret-") || strings.Contains(output, "engine-fixture-token") {
		t.Fatal("normal export exposed a fixture secret")
	}
	var deployment apitype.UntypedDeployment
	if err := json.Unmarshal([]byte(output), &deployment); err != nil {
		t.Fatal(err)
	}
	var checkpoint apitype.DeploymentV3
	if err := json.Unmarshal(deployment.Deployment, &checkpoint); err != nil {
		t.Fatal(err)
	}
	resources := []apitype.ResourceV3{}
	for _, resource := range checkpoint.Resources {
		if resource.Type != "convex:index:DefaultEnvironmentVariable" {
			continue
		}
		for _, fields := range []map[string]any{resource.Inputs, resource.Outputs} {
			value, ok := fields["value"].(map[string]any)
			if !ok || value["ciphertext"] == nil {
				t.Fatal("variable value was not encrypted in its checkpoint")
			}
		}
		if value, present := resource.Outputs["pendingValue"]; present && value != nil {
			secret, ok := value.(map[string]any)
			if !ok || secret["ciphertext"] == nil {
				t.Fatal("pending variable value was not encrypted")
			}
		}
		resources = append(resources, resource)
	}
	return resources
}

func assertBulkRequestLimits(t *testing.T, fixture *testutil.API, writes, reads int) {
	t.Helper()
	records := fixture.Records()
	if len(records) != writes+reads || fixture.PeakRequests() > 5 {
		t.Fatal("bulk fixture observed an incorrect request count or excess handler overlap")
	}
	var previousWriteFinish time.Time
	for index, record := range records {
		// The client-side controlled-clock test asserts exact start spacing.
		// This server-side envelope tolerates one network/scheduling interval.
		if index > 0 && record.Started.Sub(records[0].Started) < time.Duration(index-1)*200*time.Millisecond {
			t.Fatal("bulk engine traffic exceeded the default paced envelope")
		}
		if record.Finished.IsZero() {
			t.Fatal("bulk fixture retained an open request")
		}
		if record.Method == http.MethodPost {
			if record.Started.Before(previousWriteFinish) {
				t.Fatal("same-project default-variable writes overlapped")
			}
			previousWriteFinish = record.Finished
		}
	}
}

func TestDefaultVariableEngineBulkHundredConverges(t *testing.T) {
	for _, batchSize := range []int{0, 1} {
		name := "default-batching"
		if batchSize == 1 {
			name = "individual"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fixture := testutil.NewAPI(t)
			service := testutil.NewDefaultVariables(t, fixture)
			unmanaged := testutil.DefaultVariableKey{Project: 1, Type: api.DeploymentTypeDev, Name: bulkVariableName(0)}
			service.Set(unmanaged, "unmanaged-value")
			harness := newHarness(t, fixture, bulkVariableProgram(fixture.URL(), 100, batchSize, false))
			if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != 0 {
				t.Fatalf("bulk preview failed or wrote defaults: %v", err)
			}
			result, err := harness.stack.Up(t.Context(), optup.Parallel(120))
			if err != nil {
				t.Fatalf("one bulk apply failed: %v", err)
			}
			if !result.Outputs["values"].Secret {
				t.Fatal("bulk values lost secret classification")
			}
			ids, ok := result.Outputs["ids"].Value.(map[string]any)
			if !ok || len(ids) != 100 {
				t.Fatal("bulk apply lost independent outputs")
			}
			for index := range 100 {
				name := bulkVariableName(index)
				if ids[name] != "v1/default-variable/1/prod/"+name {
					t.Fatal("bulk resource identity changed")
				}
			}
			values, changes, requests := service.Snapshot()
			if len(values) != 101 || len(changes) != 100 || values[unmanaged] != "unmanaged-value" {
				t.Fatal("bulk apply lost tuple isolation")
			}
			if batchSize == 1 && requests != 100 || batchSize == 0 && requests >= 100 {
				t.Fatalf("batching fallback/request reduction did not work: requests=%d", requests)
			}
			for _, count := range changes {
				if count != 1 {
					t.Fatal("bulk apply repeated a tuple change")
				}
			}
			assertBulkRequestLimits(t, fixture, requests, 100)
			checkpoint := encryptedVariableCheckpoint(t, harness)
			if len(checkpoint) != 100 {
				t.Fatal("bulk checkpoint lost independent resources")
			}
			for _, resource := range checkpoint {
				if resource.Outputs["metadataComplete"] != true || resource.Outputs["mutationOutcome"] != nil {
					t.Fatal("healthy bulk apply retained incomplete recovery")
				}
			}
			before := fixture.WriteCount()
			if _, err := harness.stack.Refresh(t.Context()); err != nil || fixture.WriteCount() != before {
				t.Fatalf("bulk refresh failed or wrote defaults: %v", err)
			}
			again, err := harness.stack.Up(t.Context(), optup.Parallel(120))
			if err != nil || fixture.WriteCount() != before || again.Summary.ResourceChanges == nil ||
				(*again.Summary.ResourceChanges)["update"] != 0 {
				t.Fatalf("bulk no-change apply did not converge: %v", err)
			}
			for _, text := range []string{result.StdOut, result.StdErr, again.StdOut, again.StdErr} {
				if strings.Contains(text, "bulk-value-secret-") {
					t.Fatal("bulk diagnostics exposed default values")
				}
			}
			t.Logf("100 tuples: %d write requests; refresh/reapply added no writes", requests)
		})
	}
}

func TestDefaultVariableEngineBulkAmbiguousOutcomes(t *testing.T) {
	for _, partial := range []bool{false, true} {
		name := "committed500"
		if partial {
			name = "partial-batch"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fixture := testutil.NewAPI(t)
			service := testutil.NewDefaultVariables(t, fixture)
			behavior := testutil.DefaultVariableBehavior{Status: 500}
			if partial {
				one := 1
				behavior.ApplyLimit = &one
			}
			service.SetBehavior(behavior)
			t.Cleanup(func() { service.SetBehavior(testutil.DefaultVariableBehavior{}) })
			const count = 12
			harness := newHarness(t, fixture, bulkVariableProgram(fixture.URL(), count, 0, false))
			result, err := harness.stack.Up(t.Context(), optup.Parallel(120))
			if partial && err == nil || !partial && err != nil {
				t.Fatalf("incorrect ambiguous batch outcome: partial=%t error=%v", partial, err)
			}
			values, changes, requests := service.Snapshot()
			if len(changes) != count || requests >= count {
				t.Fatal("ambiguous engine case did not exercise shared requests")
			}
			for _, submissions := range changes {
				if submissions != 1 {
					t.Fatal("engine automatically replayed an ambiguous batch change")
				}
			}
			checkpoint := encryptedVariableCheckpoint(t, harness)
			if len(checkpoint) != count {
				t.Fatal("failed batch members lost their checkpointed identities")
			}
			pending := 0
			for _, resource := range checkpoint {
				name := resource.Outputs["name"].(string)
				if string(resource.ID) != "v1/default-variable/1/prod/"+name {
					t.Fatal("ambiguous batch member lost its tuple identity")
				}
				key := testutil.DefaultVariableKey{Project: 1, Type: api.DeploymentTypeProd, Name: name}
				if _, confirmed := values[key]; confirmed {
					if resource.Outputs["metadataComplete"] != true || resource.Outputs["mutationOutcome"] != nil {
						t.Fatal("visible committed batch member did not independently complete")
					}
				} else {
					pending++
					if resource.Outputs["mutationOutcome"] != "defaultPending" || resource.Outputs["pendingValue"] == nil {
						t.Fatal("unconfirmed batch member lost pending recovery state")
					}
				}
			}
			if partial && pending == 0 || !partial && pending != 0 {
				t.Fatal("batch recovery confused confirmed and unconfirmed members")
			}
			for _, text := range []string{result.StdOut, result.StdErr, fmt.Sprint(err)} {
				if strings.Contains(text, "bulk-value-secret-") || strings.Contains(text, "fixture-value-secret") {
					t.Fatal("ambiguous engine diagnostics exposed raw values")
				}
			}
			before := fixture.WriteCount()
			service.SetBehavior(testutil.DefaultVariableBehavior{})
			// Simulate late visibility, not another provider mutation.
			for index := range count {
				service.Set(testutil.DefaultVariableKey{Project: 1, Type: api.DeploymentTypeProd, Name: bulkVariableName(index)},
					bulkVariableValue(index))
			}
			if _, err := harness.stack.Refresh(t.Context()); err != nil || fixture.WriteCount() != before {
				t.Fatalf("late batch confirmation did not recover through read-only refresh: %v", err)
			}
			if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
				t.Fatalf("confirmed batch outcomes caused duplicate writes on reapply: %v", err)
			}
		})
	}
}

func TestDefaultVariableEnginePropagationRecoveryAcrossRestarts(t *testing.T) {
	for _, uncertain := range []bool{true, false} {
		name := "uncertain-submission"
		if !uncertain {
			name = "accepted-unread-submission"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fixture := testutil.NewAPI(t)
			service := testutil.NewDefaultVariables(t, fixture)
			behavior := testutil.DefaultVariableBehavior{ReadStatusAfterWrite: 503}
			if uncertain {
				behavior = testutil.DefaultVariableBehavior{Status: 500}
			}
			service.SetBehavior(behavior)
			harness := newHarness(t, fixture, bulkVariableProgram(fixture.URL(), 1, 0, true))
			t.Cleanup(func() { service.SetBehavior(testutil.DefaultVariableBehavior{}) })
			created, err := harness.stack.Up(t.Context())
			if err == nil || fixture.WriteCount() != 1 {
				t.Fatal("fixture did not establish a checkpointed propagation failure")
			}
			checkpoint := encryptedVariableCheckpoint(t, harness)
			if len(checkpoint) != 1 || checkpoint[0].Outputs["applyToExistingDeployments"] != true {
				t.Fatal("partial checkpoint lost explicit propagation intent")
			}
			expectedOutcome := any(nil)
			if uncertain {
				expectedOutcome = "propagationUncertain"
			}
			if checkpoint[0].Outputs["mutationOutcome"] != expectedOutcome {
				t.Fatal("accepted and uncertain propagation submissions were conflated")
			}
			service.SetBehavior(testutil.DefaultVariableBehavior{})
			// Each Automation operation launches a new CLI/provider process;
			// recovery must come from the checkpoint, not a client-local map.
			if _, err := harness.stack.Refresh(t.Context()); err != nil || fixture.WriteCount() != 1 {
				t.Fatalf("propagation refresh lost recovery state or submitted a rollout: %v", err)
			}
			reapplied, err := harness.stack.Up(t.Context())
			if uncertain && err == nil || !uncertain && err != nil || fixture.WriteCount() != 1 {
				t.Fatal("unchanged reapply lost uncertainty or repeated an accepted/uncertain rollout")
			}
			checkpoint = encryptedVariableCheckpoint(t, harness)
			if checkpoint[0].Outputs["mutationOutcome"] != expectedOutcome ||
				checkpoint[0].Outputs["metadataComplete"] != true {
				t.Fatal("matching default metadata cleared unresolved rollout evidence")
			}
			if uncertain {
				harness.stack.Workspace().SetProgram(bulkVariableProgram(fixture.URL(), 1, 0, false))
				if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != 1 {
					t.Fatalf("explicit propagation acknowledgement issued a rollout: %v", err)
				}
				checkpoint = encryptedVariableCheckpoint(t, harness)
				if checkpoint[0].Outputs["mutationOutcome"] != nil ||
					checkpoint[0].Outputs["applyToExistingDeployments"] != false {
					t.Fatal("acknowledgement was not saved before allowing new intent")
				}
				harness.stack.Workspace().SetProgram(bulkVariableProgram(fixture.URL(), 1, 0, true))
				if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != 2 {
					t.Fatalf("deliberate false-to-true transition did not submit exactly one rollout: %v", err)
				}
			}
			for _, text := range []string{created.StdOut, created.StdErr, reapplied.StdOut, reapplied.StdErr} {
				if strings.Contains(text, "bulk-value-secret-") || strings.Contains(text, "fixture-value-secret") {
					t.Fatal("propagation recovery diagnostics exposed raw secrets")
				}
			}
		})
	}
}
