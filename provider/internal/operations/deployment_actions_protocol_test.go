package operations_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func deploymentActionInputs() property.Map {
	return property.NewMap(map[string]property.Value{"executionKey": property.New("reviewed-one"), "deploymentName": property.New("cloud")})
}

func TestDeploymentActionProtocolDomainValidationRemainsSubmitted(t *testing.T) {
	fixture := testutil.NewAPI(t)
	fixture.Handle(http.MethodPost, "/v1/deployments/cloud/validate_custom_domains", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || len(body) != 0 || r.URL.RawQuery != "" {
			t.Error("domain validation fabricated arguments")
		}
		w.WriteHeader(http.StatusOK)
	})
	server, urn, inputs := recoveryServer(t, fixture), membershipURN("CustomDomainValidation"), deploymentActionInputs()
	if _, err := server.Create(p.CreateRequest{Urn: urn, Properties: inputs, DryRun: true}); err != nil || len(fixture.Records()) != 0 {
		t.Fatal("domain validation preview executed")
	}
	created, err := server.Create(p.CreateRequest{Urn: urn, Properties: inputs})
	if err != nil || created.Properties.Get("outcome").AsString() != "submitted" || fixture.WriteCount() != 1 {
		t.Fatal("domain validation pretended pending DNS was verified")
	}
	if _, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID, Properties: created.Properties, Inputs: inputs}); err != nil {
		t.Fatal(err)
	}
	if _, err := server.Update(p.UpdateRequest{Urn: urn, ID: created.ID, State: created.Properties, Inputs: inputs}); err != nil {
		t.Fatal(err)
	}
	if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: created.Properties}); err != nil || len(fixture.Records()) != 1 {
		t.Fatal("historical validation reconciled DNS or deleted domains")
	}
}

func TestDeploymentActionProtocolLocalTokenContractsSecretsAndExpiryNonReplay(t *testing.T) {
	for _, attribution := range []bool{false, true} {
		fixture := testutil.NewAPI(t)
		remote := testutil.AttachRecoveries(t, fixture)
		remote.Local, remote.DeploymentActive = true, true
		mints := 0
		fixture.Handle(http.MethodPost, "/v1/deployments/cloud/mint_ai_gateway_jwt", func(w http.ResponseWriter, r *http.Request) {
			mints++
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			expected := `{}`
			if attribution {
				expected = `{"componentPath":"component","functionName":"module:handler","functionType":"action"}`
			}
			if len(body) != 1 || string(body["attribution"]) != expected || r.Header.Get("Authorization") != "Bearer recovery-fixture-token" {
				t.Error("mint lost exact attribution/selected credential")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"gateway-short-lived-secret"}`))
		})
		inputs := deploymentActionInputs()
		if attribution {
			inputs = inputs.Set("attribution", property.New(property.NewMap(map[string]property.Value{
				"componentPath": property.New("component"), "functionName": property.New("module:handler"), "functionType": property.New("action"),
			})))
		}
		server, urn := recoveryServer(t, fixture), membershipURN("LocalAiGatewayToken")
		for _, props := range []property.Map{inputs, inputs.Set("deploymentName", property.New(property.Computed)), inputs.Set("executionKey", property.New(property.Computed))} {
			if _, err := server.Create(p.CreateRequest{Urn: urn, Properties: props, DryRun: true}); err != nil || len(fixture.Records()) != 0 {
				t.Fatal("preview read/minted local token")
			}
		}
		created, err := server.Create(p.CreateRequest{Urn: urn, Properties: inputs})
		if err != nil || created.Properties.Get("outcome").AsString() != "succeeded" || !created.Properties.Get("token").IsSecret() || created.Properties.Get("token").AsString() != "gateway-short-lived-secret" || mints != 1 || remote.DeploymentReads != 1 {
			t.Fatalf("mint did not preserve secret after verified local target: %v", err)
		}
		before := len(fixture.Records())
		// Expiry or revocation is intentionally invisible to this historical receipt.
		remote.DeploymentActive = false
		read, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID, Properties: created.Properties, Inputs: inputs})
		if err != nil || !read.Properties.Get("token").IsSecret() || read.Properties.Get("token").AsString() != "gateway-short-lived-secret" {
			t.Fatal("refresh lost one-time historical secret")
		}
		diff, err := server.Diff(p.DiffRequest{Urn: urn, ID: created.ID, State: read.Properties, Inputs: inputs, OldInputs: inputs})
		if err != nil || diff.HasChanges {
			t.Fatal("expiry caused automatic mint diff")
		}
		if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: created.Properties}); err != nil || len(fixture.Records()) != before {
			t.Fatal("refresh/delete minted or revoked token")
		}
		remote.DeploymentActive = true
		repeated, err := server.Create(p.CreateRequest{Urn: urn, Properties: inputs.Set("executionKey", property.New("after-expiry-reviewed"))})
		if err != nil || repeated.ID == created.ID || mints != 2 {
			t.Fatal("new explicit intent did not mint a distinct receipt")
		}
	}
}

func TestDeploymentActionProtocolRejectsCloudAndRetainsUncertainMint(t *testing.T) {
	for _, mode := range []string{"cloud", "wrong-name", "read-forbidden", "empty-token", "malformed-token-response", "mint-uncertain"} {
		t.Run(mode, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			remote := testutil.AttachRecoveries(t, fixture)
			remote.Local, remote.DeploymentActive = mode != "cloud", true
			if mode == "wrong-name" {
				// The local fixture is fixed-name cloud; ask for another target.
				fixture.Handle(http.MethodGet, "/v1/deployments/other", func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"name":"cloud","kind":"local","projectId":0,"creator":0,"createTime":0,"deploymentType":"dev","port":3210,"deviceName":"fixture","isActive":true}`))
				})
			}
			if mode == "read-forbidden" {
				remote.DeploymentReadStatus = http.StatusForbidden
			}
			fixture.Handle(http.MethodPost, "/v1/deployments/cloud/mint_ai_gateway_jwt", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch mode {
				case "mint-uncertain":
					w.WriteHeader(http.StatusServiceUnavailable)
					_, _ = w.Write([]byte(`{"message":"gateway-secret-sentinel"}`))
				case "malformed-token-response":
					_, _ = w.Write([]byte(`{"token":1}`))
				default:
					_, _ = w.Write([]byte(`{"token":""}`))
				}
			})
			server, urn, inputs := recoveryServer(t, fixture), membershipURN("LocalAiGatewayToken"), deploymentActionInputs()
			if mode == "wrong-name" {
				inputs = inputs.Set("deploymentName", property.New("other"))
			}
			created, err := server.Create(p.CreateRequest{Urn: urn, Properties: inputs})
			if err == nil || strings.Contains(err.Error(), "gateway-secret-sentinel") {
				t.Fatal("failed mint accepted or leaked secret")
			}
			if mode == "cloud" || mode == "wrong-name" || mode == "read-forbidden" {
				if fixture.WriteCount() != 0 || created.ID != "" {
					t.Fatal("unverified local target minted anyway")
				}
				return
			}
			expected := "uncertain"
			if mode == "empty-token" {
				expected = "submitted"
			}
			if created.ID == "" || created.PartialState == nil || created.Properties.Get("outcome").AsString() != expected || !created.Properties.Get("token").IsNull() {
				t.Fatal("failed/uncertain mint fabricated or lost evidence")
			}
			before := len(fixture.Records())
			_, _ = server.Update(p.UpdateRequest{Urn: urn, ID: created.ID, State: created.Properties, Inputs: inputs})
			if len(fixture.Records()) != before {
				t.Fatal("missing token caused a second mint")
			}
		})
	}
}
