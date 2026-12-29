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

const domainURN = resource.URN("urn:pulumi:test::fixtures::convex:index:CustomDomain::domain")

func TestCustomDomainProtocolUnknownsAndPartialIdentity(t *testing.T) {
	t.Parallel()
	fixture := testutil.NewAPI(t)
	server := protocolServer(t, fixture)
	unknown := property.NewMap(map[string]property.Value{
		"deploymentName": property.New(property.Computed), "requestDestination": property.New(property.Computed),
		"domain": property.New(property.Computed).WithSecret(true),
	})
	checked, err := server.Check(p.CheckRequest{Urn: domainURN, Inputs: unknown})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("domain").IsComputed() || !checked.Inputs.Get("domain").IsSecret() {
		t.Fatalf("domain Check lost unknowns or secrecy: %v", err)
	}
	preview, err := server.Create(p.CreateRequest{Urn: domainURN, Properties: checked.Inputs, DryRun: true})
	if err != nil || !preview.Properties.Get("creationTime").IsComputed() ||
		!preview.Properties.Get("verified").IsComputed() || len(fixture.Records()) != 0 {
		t.Fatalf("domain preview resolved pending status or performed requests: %v", err)
	}
	var creates atomic.Int32
	var failing atomic.Bool
	failing.Store(true)
	fixture.Handle(http.MethodGet, "/v1/deployments/fixture-cloud/custom_domains", func(w http.ResponseWriter, r *http.Request) {
		if failing.Load() && creates.Load() > 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		domains := []map[string]any{}
		if creates.Load() > 0 {
			domains = append(domains, map[string]any{"creationTime": 100, "deploymentName": "fixture-cloud",
				"requestDestination": "convexCloud", "domain": "api.example.test", "verificationTime": nil})
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"domains": domains}); err != nil {
			t.Error(err)
		}
	})
	fixture.Handle(http.MethodPost, "/v1/deployments/fixture-cloud/create_custom_domain", func(w http.ResponseWriter, r *http.Request) {
		creates.Add(1)
		w.WriteHeader(http.StatusOK)
	})
	inputs := property.NewMap(map[string]property.Value{"deploymentName": property.New("fixture-cloud"),
		"requestDestination": property.New("convexCloud"), "domain": property.New("API.Example.Test.")})
	checked, err = server.Check(p.CheckRequest{Urn: domainURN, Inputs: inputs})
	if err != nil || len(checked.Failures) != 0 || checked.Inputs.Get("domain").AsString() != "api.example.test" {
		t.Fatal("canonical hostname Check failed")
	}
	created, err := server.Create(p.CreateRequest{Urn: domainURN, Properties: checked.Inputs})
	if err == nil || created.PartialState == nil || created.ID != "v1/domain/fixture-cloud/convexCloud/api.example.test" {
		t.Fatalf("domain partial create lost deterministic tuple identity: %v", err)
	}
	failing.Store(false)
	updated, err := server.Update(p.UpdateRequest{Urn: domainURN, ID: created.ID, State: created.Properties, OldInputs: checked.Inputs, Inputs: checked.Inputs})
	if err != nil || updated.Properties.Get("creationTime").IsNull() || updated.Properties.Get("verified").AsBool() || creates.Load() != 1 {
		t.Fatalf("domain metadata repair recreated or revalidated the attachment: %v", err)
	}
	imported, err := server.Read(p.ReadRequest{Urn: domainURN, ID: created.ID})
	if err != nil || imported.ID != created.ID || imported.Inputs.Get("requestDestination").AsString() != "convexCloud" {
		t.Fatalf("protocol domain import did not reconstruct tuple inputs: %v", err)
	}
	diff, err := server.Diff(p.DiffRequest{Urn: domainURN, ID: created.ID, State: imported.Properties,
		Inputs: imported.Inputs, OldInputs: imported.Inputs})
	if err != nil || diff.HasChanges || fixture.WriteCount() != 1 {
		t.Fatal("imported domain did not converge without writes")
	}
}
