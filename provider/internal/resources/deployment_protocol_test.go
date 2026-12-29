package resources_test

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

const deploymentURN = resource.URN("urn:pulumi:test::fixtures::convex:index:Deployment::deployment")

func TestDeploymentProtocolUnknownsSecretsAndPreview(t *testing.T) {
	t.Parallel()
	fixture := testutil.NewAPI(t)
	server := protocolServer(t, fixture)
	checked, err := server.Check(p.CheckRequest{Urn: deploymentURN, Inputs: property.NewMap(map[string]property.Value{
		"projectId": property.New(property.Computed), "deploymentType": property.New("prod"),
		"region": property.New("aws-eu-west-1").WithSecret(true),
	})})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("projectId").IsComputed() ||
		!checked.Inputs.Get("region").IsSecret() {
		t.Fatalf("deployment Check lost unknowns or secrets: %v", err)
	}
	preview, err := server.Create(p.CreateRequest{Urn: deploymentURN, Properties: checked.Inputs, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"name", "deploymentId", "deploymentUrl", "createTime", "isDefault"} {
		if !preview.Properties.Get(field).IsComputed() {
			t.Fatalf("preview falsely resolved deployment output %s", field)
		}
	}
	if preview.Properties.Get("region").AsString() != "aws-eu-west-1" || !preview.Properties.Get("region").IsSecret() {
		t.Fatal("preview lost the explicitly requested region or its secrecy")
	}
	if preview.Properties.Get("kind").AsString() != "cloud" || preview.Properties.Get("deploymentId").IsSecret() ||
		!preview.Properties.Get("deploymentUrl").IsSecret() || len(fixture.Records()) != 0 {
		t.Fatal("preview cloud kind, output secrecy, or mutation safety regressed")
	}
}

func TestDeploymentProtocolSettingModesAndNestedUnknowns(t *testing.T) {
	t.Parallel()
	fixture := testutil.NewAPI(t)
	server := protocolServer(t, fixture)
	inputs := property.NewMap(map[string]property.Value{
		"projectId": property.New("1"), "deploymentType": property.New("prod"),
		"dashboardEditConfirmation": property.New("default").WithSecret(true),
		"sendLogsToClient":          property.New(property.Computed),
		"expiration": property.New(property.NewMap(map[string]property.Value{
			"mode": property.New("at"), "at": property.New(property.Computed),
		})),
	})
	checked, err := server.Check(p.CheckRequest{Urn: deploymentURN, Inputs: inputs})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("sendLogsToClient").IsComputed() ||
		!checked.Inputs.Get("expiration").AsMap().Get("at").IsComputed() || !checked.Inputs.Get("dashboardEditConfirmation").IsSecret() {
		t.Fatalf("Check lost setting modes, nested unknowns, or secrets: %v", err)
	}
	preview, err := server.Create(p.CreateRequest{Urn: deploymentURN, Properties: checked.Inputs, DryRun: true})
	if err != nil || !preview.Properties.Get("sendLogsToClient").IsComputed() ||
		!preview.Properties.Get("expiration").HasComputed() || !preview.Properties.Get("dashboardEditConfirmation").IsSecret() ||
		len(fixture.Records()) != 0 {
		t.Fatalf("setting-mode preview lost unresolved prerequisites or touched API: %v", err)
	}
}

func TestDeploymentProtocolTransferPartialStateAndUnknownConsent(t *testing.T) {
	t.Parallel()
	fixture := testutil.NewAPI(t)
	var projectID atomic.Int64
	projectID.Store(1)
	var transfers atomic.Int32
	var failRead atomic.Bool
	fixture.Handle(http.MethodGet, "/v1/projects/{project}", func(w http.ResponseWriter, r *http.Request) {
		id := 1
		if r.PathValue("project") == "2" {
			id = 2
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"id": id, "teamId": 1, "name": "Fixture", "slug": "fixture", "teamSlug": "team", "tags": []string{}, "createTime": 100,
		}); err != nil {
			t.Error(err)
		}
	})
	fixture.Handle(http.MethodGet, "/v1/deployments/fixture-cloud", func(w http.ResponseWriter, r *http.Request) {
		if failRead.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"id": 10, "name": "fixture-cloud", "kind": "cloud", "projectId": projectID.Load(), "deploymentType": "prod",
			"region": "aws-us-east-1", "deploymentUrl": "https://fixture-cloud.convex.cloud", "class": "standard",
			"reference": "fixture", "isDefault": false, "createTime": 100,
		}); err != nil {
			t.Error(err)
		}
	})
	fixture.Handle(http.MethodPost, "/v1/deployments/fixture-cloud/transfer", func(w http.ResponseWriter, r *http.Request) {
		transfers.Add(1)
		projectID.Store(2)
		failRead.Store(true)
		w.WriteHeader(http.StatusNoContent)
	})
	server := protocolServer(t, fixture)
	inputs := property.NewMap(map[string]property.Value{"projectId": property.New("1"), "deploymentType": property.New("prod")})
	read, err := server.Read(p.ReadRequest{Urn: deploymentURN, ID: "fixture-cloud", Inputs: inputs})
	if err != nil {
		t.Fatal(err)
	}
	desired := inputs.Set("projectId", property.New("2")).Set("allowProjectTransfer", property.New(property.Computed))
	checked, err := server.Check(p.CheckRequest{Urn: deploymentURN, State: read.Inputs, Inputs: desired})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("allowProjectTransfer").IsComputed() {
		t.Fatalf("unknown transfer consent lost during Check: %v", err)
	}
	diff, err := server.Diff(p.DiffRequest{Urn: deploymentURN, ID: read.ID, State: read.Properties, OldInputs: inputs, Inputs: checked.Inputs})
	if err != nil || diff.DetailedDiff["projectId"].Kind != p.Update || fixture.WriteCount() != 0 {
		t.Fatalf("unknown consent failed read-only transfer preview: %v", err)
	}
	desired = desired.Set("allowProjectTransfer", property.New(true))
	updated, err := server.Update(p.UpdateRequest{Urn: deploymentURN, ID: read.ID, State: read.Properties, OldInputs: inputs, Inputs: desired})
	if err == nil || updated.PartialState == nil || updated.Properties.Get("projectId").AsString() != "2" ||
		transfers.Load() != 1 {
		t.Fatalf("protocol lost transferred project after follow-up failure: %v", err)
	}
	failRead.Store(false)
	repaired, err := server.Update(p.UpdateRequest{Urn: deploymentURN, ID: read.ID, State: updated.Properties, OldInputs: desired, Inputs: desired})
	if err != nil || repaired.Properties.Get("projectId").AsString() != "2" || transfers.Load() != 1 || fixture.WriteCount() != 1 {
		t.Fatalf("protocol repair replayed a successful transfer: %v", err)
	}
}

func TestDeploymentProtocolLifecycleAndPartialIdentity(t *testing.T) {
	t.Parallel()
	fixture := testutil.NewAPI(t)
	var creates atomic.Int32
	var deletes atomic.Int32
	var invalidURL atomic.Bool
	invalidURL.Store(true)
	reply := func(w http.ResponseWriter) {
		backendURL := "https://fixture.eu-west-1.convex.cloud"
		if invalidURL.Load() {
			backendURL = "https://secret-sentinel@fixture.eu-west-1.convex.cloud"
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"id": 0, "name": "fixture-cloud", "kind": "cloud", "projectId": 0, "deploymentType": "prod",
			"region": "aws-eu-west-1", "deploymentUrl": backendURL, "class": "standard",
			"reference": "fixture", "isDefault": true, "createTime": 100,
		}); err != nil {
			t.Error(err)
		}
	}
	fixture.Handle(http.MethodPost, "/v1/projects/0/create_deployment", func(w http.ResponseWriter, r *http.Request) {
		creates.Add(1)
		reply(w)
	})
	fixture.Handle(http.MethodGet, "/v1/deployments/fixture-cloud", func(w http.ResponseWriter, r *http.Request) {
		if deletes.Load() != 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		reply(w)
	})
	fixture.Handle(http.MethodPost, "/v1/deployments/fixture-cloud/delete", func(w http.ResponseWriter, r *http.Request) {
		deletes.Add(1)
		w.WriteHeader(http.StatusOK)
	})
	server := protocolServer(t, fixture)
	inputs := property.NewMap(map[string]property.Value{
		"projectId": property.New("0"), "deploymentType": property.New("prod"),
	})
	fixture.Handle(http.MethodGet, "/v1/projects/0/list_deployments", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	})
	created, err := server.Create(p.CreateRequest{Urn: deploymentURN, Properties: inputs})
	if err == nil || created.PartialState == nil || created.ID != "fixture-cloud" ||
		created.Properties.Get("deploymentId").AsString() != "0" || !created.Properties.Get("deploymentUrl").IsNull() {
		t.Fatalf("deployment partial-state protocol lost known identity: %v", err)
	}
	invalidURL.Store(false)
	read, err := server.Read(p.ReadRequest{Urn: deploymentURN, ID: created.ID, Properties: created.Properties, Inputs: inputs})
	if err != nil || read.ID != created.ID || read.Properties.Get("deploymentUrl").AsString() != "https://fixture.eu-west-1.convex.cloud" ||
		read.Inputs.Get("projectId").AsString() != "0" || !read.Inputs.Get("class").IsNull() || creates.Load() != 1 {
		t.Fatalf("authoritative deployment refresh did not recover without another create: %v", err)
	}
	imported, err := server.Read(p.ReadRequest{Urn: deploymentURN, ID: created.ID})
	if err != nil || imported.Inputs.Get("projectId").AsString() != "0" ||
		imported.Inputs.Get("deploymentType").AsString() != "prod" || !imported.Inputs.Get("expiration").IsNull() ||
		!imported.Inputs.Get("dashboardEditConfirmation").IsNull() || !imported.Inputs.Get("allowProjectTransfer").IsNull() {
		t.Fatalf("cloud import adopted unrelated optional setting/consent: %v", err)
	}
	noChange, err := server.Diff(p.DiffRequest{Urn: deploymentURN, ID: imported.ID, State: imported.Properties,
		OldInputs: imported.Inputs, Inputs: inputs})
	if err != nil || noChange.HasChanges || fixture.WriteCount() != 1 {
		t.Fatalf("imported cloud resource did not converge: %v", err)
	}
	diff, err := server.Diff(p.DiffRequest{Urn: deploymentURN, ID: read.ID, State: read.Properties,
		OldInputs: inputs, Inputs: inputs.Set("region", property.New("aws-us-east-1"))})
	if err != nil || diff.DetailedDiff["region"].Kind != p.UpdateReplace || !diff.DeleteBeforeReplace || fixture.WriteCount() != 1 {
		t.Fatalf("protocol preview did not identify default region replacement ordering: %v", err)
	}
	if err := server.Delete(p.DeleteRequest{Urn: deploymentURN, ID: read.ID, Properties: read.Properties}); err != nil {
		t.Fatal(err)
	}
	if err := server.Delete(p.DeleteRequest{Urn: deploymentURN, ID: read.ID, Properties: read.Properties}); err != nil || deletes.Load() != 1 {
		t.Fatal("protocol repeated deletion was not idempotent")
	}
}
