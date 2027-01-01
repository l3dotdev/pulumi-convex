package resources_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

const defaultVariableURN = resource.URN("urn:pulumi:test::fixtures::convex:index:DefaultEnvironmentVariable::variable")

func TestDefaultVariableProtocolSecretsUnknownsAndPartialState(t *testing.T) {
	t.Parallel()
	fixture := testutil.NewAPI(t)
	server := protocolServer(t, fixture)
	unknown := property.NewMap(map[string]property.Value{
		"projectId": property.New(property.Computed), "deploymentType": property.New("prod"),
		"name": property.New("CONFIG"), "value": property.New(property.Computed),
	})
	checked, err := server.Check(p.CheckRequest{Urn: defaultVariableURN, Inputs: unknown})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("projectId").IsComputed() || !checked.Inputs.Get("value").IsComputed() {
		t.Fatalf("default-variable Check lost unknowns: %v", err)
	}
	preview, err := server.Create(p.CreateRequest{Urn: defaultVariableURN, Properties: checked.Inputs, DryRun: true})
	if err != nil || !preview.Properties.Get("value").IsComputed() || !preview.Properties.Get("value").IsSecret() || len(fixture.Records()) != 0 {
		t.Fatalf("preview lost value secrecy/unknown or contacted API: %v", err)
	}
	var writes atomic.Int32
	var failRead atomic.Bool
	failRead.Store(true)
	fixture.Handle(http.MethodPost, "/v1/projects/1/update_default_environment_variables", func(w http.ResponseWriter, r *http.Request) {
		writes.Add(1)
		w.WriteHeader(http.StatusOK)
	})
	fixture.Handle(http.MethodGet, "/v1/projects/1/list_default_environment_variables", func(w http.ResponseWriter, r *http.Request) {
		if failRead.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.URL.Query().Get("name") != "CONFIG" || r.URL.Query().Get("deploymentType") != "prod" || len(r.URL.Query()) != 2 {
			t.Error("resource lookup did not use only declared exact selectors")
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"items":      []map[string]any{{"name": "CONFIG", "value": "value-secret-sentinel", "deploymentTypes": []string{"dev", "prod"}}},
			"pagination": map[string]any{"hasMore": false},
		}); err != nil {
			t.Error(err)
		}
	})
	inputs := property.NewMap(map[string]property.Value{
		"projectId": property.New("1"), "deploymentType": property.New("prod"), "name": property.New("CONFIG"),
		"value": property.New("value-secret-sentinel"),
	})
	checked, err = server.Check(p.CheckRequest{Urn: defaultVariableURN, Inputs: inputs})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("value").IsSecret() {
		t.Fatalf("known inputs rejected: %v", err)
	}
	created, err := server.Create(p.CreateRequest{Urn: defaultVariableURN, Properties: checked.Inputs})
	if err == nil || created.PartialState == nil || created.ID != "v1/default-variable/1/prod/CONFIG" ||
		!created.Properties.Get("value").IsSecret() || strings.Contains(err.Error(), "value-secret-sentinel") {
		t.Fatalf("partial state lost identity/secrecy: %v", err)
	}
	failRead.Store(false)
	updated, err := server.Update(p.UpdateRequest{Urn: defaultVariableURN, ID: created.ID, State: created.Properties, OldInputs: checked.Inputs, Inputs: checked.Inputs})
	if err != nil || !updated.Properties.Get("value").IsSecret() || !updated.Properties.Get("metadataComplete").AsBool() || writes.Load() != 1 {
		t.Fatalf("metadata repair replayed upsert or lost value secrecy: %v", err)
	}
	imported, err := server.Read(p.ReadRequest{Urn: defaultVariableURN, ID: created.ID})
	if err != nil || !imported.Properties.Get("value").IsSecret() || !imported.Inputs.Get("value").IsSecret() ||
		imported.Inputs.Get("deploymentType").AsString() != "prod" {
		t.Fatalf("import expanded tuple ownership or lost secrets: %v", err)
	}
	diff, err := server.Diff(p.DiffRequest{Urn: defaultVariableURN, ID: created.ID, State: imported.Properties, OldInputs: imported.Inputs, Inputs: imported.Inputs})
	if err != nil || diff.HasChanges || writes.Load() != 1 {
		t.Fatal("imported default-variable tuple did not converge")
	}
	unknownDesired := imported.Inputs.Set("value", property.New(property.Computed)).
		Set("applyToExistingDeployments", property.New(property.Computed))
	diff, err = server.Diff(p.DiffRequest{Urn: defaultVariableURN, ID: created.ID, State: imported.Properties, OldInputs: imported.Inputs, Inputs: unknownDesired})
	if err != nil || diff.DetailedDiff["value"].Kind != p.Update || diff.DetailedDiff["applyToExistingDeployments"].Kind != p.Update {
		t.Fatal("unknown value was compared as an ordinary zero value")
	}
	planned, err := server.Update(p.UpdateRequest{Urn: defaultVariableURN, ID: created.ID, State: imported.Properties, OldInputs: imported.Inputs, Inputs: unknownDesired, DryRun: true})
	if err != nil || !planned.Properties.Get("value").IsComputed() || !planned.Properties.Get("value").IsSecret() ||
		!planned.Properties.Get("applyToExistingDeployments").IsComputed() || writes.Load() != 1 {
		t.Fatal("update preview substituted old secret or performed a write")
	}
}

func TestDefaultVariableProtocolUncertainWriteCheckpoint(t *testing.T) {
	t.Parallel()
	fixture := testutil.NewAPI(t)
	service := testutil.NewDefaultVariables(t, fixture)
	zero := 0
	service.SetBehavior(testutil.DefaultVariableBehavior{Status: 500, ApplyLimit: &zero, ReadStatus: 403})
	server := protocolServer(t, fixture)
	inputs := property.NewMap(map[string]property.Value{
		"projectId": property.New("1"), "deploymentType": property.New("prod"),
		"name": property.New("CONFIG"), "value": property.New("pending-value-secret"),
	})
	checked, err := server.Check(p.CheckRequest{Urn: defaultVariableURN, Inputs: inputs})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatal(err)
	}
	created, err := server.Create(p.CreateRequest{Urn: defaultVariableURN, Properties: checked.Inputs})
	if err == nil || created.PartialState == nil || created.ID != "v1/default-variable/1/prod/CONFIG" ||
		created.Properties.Get("mutationOutcome").AsString() != "defaultPending" ||
		!created.Properties.Get("pendingValue").IsSecret() || !created.Properties.Get("value").IsSecret() ||
		strings.Contains(err.Error(), "pending-value-secret") || fixture.WriteCount() != 1 {
		t.Fatalf("uncertain-write checkpoint lost identity, intent, or secrecy: %v", err)
	}
}
