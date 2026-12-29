package operations_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/integration"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

const receiptURN = resource.URN("urn:pulumi:test::receipts::convex:operations:FixtureReceipt::action")

func inputs(key, label string) property.Map {
	return property.NewMap(map[string]property.Value{
		"executionKey": property.New(key), "deploymentName": property.New("cloud"), "auditLabel": property.New(label),
	})
}

func server(t *testing.T, fixture *testutil.API) integration.Server {
	t.Helper()
	provider, err := testutil.NewReceiptProvider()
	if err != nil {
		t.Fatal(err)
	}
	server := testutil.Protocol(t, provider)
	if err := server.Configure(p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New("receipt-fixture-token"), "endpoint": property.New(fixture.URL()),
		"insecureDevelopment": property.New(true), "maxRetries": property.New(float64(3)),
	})}); err != nil {
		t.Fatal(err)
	}
	return server
}

func TestReceiptProtocolCheckUnknownsPreviewAndRejectedImport(t *testing.T) {
	fixture := testutil.NewAPI(t)
	server := server(t, fixture)
	for _, key := range []string{"", " \t", "bad\nkey", strings.Repeat("x", 257)} {
		checked, err := server.Check(p.CheckRequest{Urn: receiptURN, Inputs: inputs(key, "submitted")})
		if err != nil || len(checked.Failures) == 0 {
			t.Fatal("invalid execution intent label accepted")
		}
	}
	for _, field := range []string{"executionKey", "deploymentName"} {
		raw := inputs("explicit-one", "submitted").Set(field, property.New(property.Computed)).Set("auditLabel", property.New("private-label").WithSecret(true))
		checked, err := server.Check(p.CheckRequest{Urn: receiptURN, Inputs: raw})
		if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get(field).IsComputed() || !checked.Inputs.Get("auditLabel").IsSecret() {
			t.Fatal("receipt Check lost unknowns or secret metadata")
		}
		preview, err := server.Create(p.CreateRequest{Urn: receiptURN, Properties: checked.Inputs, DryRun: true})
		if err != nil || preview.ID != "" || !preview.Properties.Get("receiptId").IsComputed() || !preview.Properties.Get(field).IsComputed() {
			t.Fatal("receipt preview invented execution evidence or substituted old inputs")
		}
		if _, err := server.Create(p.CreateRequest{Urn: receiptURN, Properties: checked.Inputs}); err == nil {
			t.Fatal("real execution accepted unresolved inputs")
		}
	}
	if _, err := server.Read(p.ReadRequest{Urn: receiptURN, ID: "v1/operation/fixture-validation/00000000000000000000000000000000"}); err == nil || !strings.Contains(err.Error(), "import is unsupported") {
		t.Fatal("receipt import was accepted or lacks actionable guidance")
	}
	if len(fixture.Records()) != 0 {
		t.Fatal("Check/preview/import/unknown apply contacted API")
	}
}

func TestReceiptProtocolSuccessNoOpReplacementAndHistoricalRead(t *testing.T) {
	fixture := testutil.NewAPI(t)
	fixture.Handle(http.MethodPost, "/v1/deployments/cloud/validate_custom_domains", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer receipt-fixture-token" {
			t.Error("receipt provider routing changed")
		}
		w.WriteHeader(http.StatusOK)
	})
	server := server(t, fixture)
	raw := inputs("one", "confirmed")
	created, err := server.Create(p.CreateRequest{Urn: receiptURN, Properties: raw})
	if err != nil || !strings.HasPrefix(created.ID, "v1/operation/fixture-validation/") || created.Properties.Get("outcome").AsString() != "succeeded" ||
		created.Properties.Get("receiptId").AsString() != created.ID || !created.Properties.Get("observed").AsBool() {
		t.Fatalf("receipt success lost identity/confirmed outcome: %v", err)
	}
	if created.Properties.Get("startedAt").AsNumber() > created.Properties.Get("finishedAt").AsNumber() {
		t.Fatal("receipt local evidence timestamps reversed")
	}
	diff, err := server.Diff(p.DiffRequest{Urn: receiptURN, ID: created.ID, State: created.Properties, OldInputs: raw, Inputs: raw})
	if err != nil || diff.HasChanges {
		t.Fatal("unchanged receipt did not converge")
	}
	for _, field := range []string{"executionKey", "deploymentName", "auditLabel"} {
		changed := raw.Set(field, property.New("new-intent"))
		diff, err := server.Diff(p.DiffRequest{Urn: receiptURN, ID: created.ID, State: created.Properties, OldInputs: raw, Inputs: changed})
		if err != nil || diff.DetailedDiff[field].Kind != p.UpdateReplace || diff.DeleteBeforeReplace {
			t.Fatal("action input/key did not cause create-before-delete receipt replacement")
		}
		if _, err := server.Update(p.UpdateRequest{Urn: receiptURN, ID: created.ID, State: created.Properties, Inputs: changed}); err == nil {
			t.Fatal("direct Update bypassed replace-on-intent policy")
		}
	}
	refreshed, err := server.Read(p.ReadRequest{Urn: receiptURN, ID: created.ID, Properties: created.Properties, Inputs: inputs("untrusted-new-key", "other")})
	if err != nil || refreshed.Inputs.Get("executionKey").AsString() != "one" || !refreshed.Properties.Equals(created.Properties) {
		t.Fatal("historical receipt refresh adopted new intent or reinterpreted remote absence")
	}
	if !refreshed.Inputs.Get("auditLabel").IsSecret() || refreshed.Properties.Get("outcome").IsSecret() {
		t.Fatalf("historical input secrecy or independent public receipt metadata changed: input secret=%v output secret=%v outcome secret=%v", refreshed.Inputs.Get("auditLabel").IsSecret(), refreshed.Properties.Get("auditLabel").IsSecret(), refreshed.Properties.Get("outcome").IsSecret())
	}
	if _, err := server.Update(p.UpdateRequest{Urn: receiptURN, ID: created.ID, State: created.Properties, Inputs: raw}); err != nil {
		t.Fatal("same-intent reconciliation failed")
	}
	if err := server.Delete(p.DeleteRequest{Urn: receiptURN, ID: created.ID, Properties: created.Properties}); err != nil {
		t.Fatal(err)
	}
	if err := server.Delete(p.DeleteRequest{Urn: receiptURN, ID: "malformed", Properties: created.Properties}); err != nil {
		t.Fatal("forgetting a receipt tried to reconcile remote identity")
	}
	if len(fixture.Records()) != 1 {
		t.Fatal("receipt read/update/delete issued another action or inverse mutation")
	}
}

func TestReceiptProtocolUnknownDiffAndUncertainSubmissionNeverReplay(t *testing.T) {
	fixture := testutil.NewAPI(t)
	status := http.StatusServiceUnavailable
	fixture.Handle(http.MethodPost, "/v1/deployments/cloud/validate_custom_domains", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"operation-secret-sentinel"}`))
	})
	server := server(t, fixture)
	raw := inputs("one", "")
	created, err := server.Create(p.CreateRequest{Urn: receiptURN, Properties: raw})
	if err == nil || created.PartialState == nil || created.ID == "" || created.Properties.Get("outcome").AsString() != "uncertain" || strings.Contains(err.Error(), "operation-secret-sentinel") {
		t.Fatal("uncertain submission lost receipt evidence, leaked response data, or claimed success")
	}
	if len(fixture.Records()) != 1 {
		t.Fatal("ambiguous operation was automatically replayed")
	}
	diff, err := server.Diff(p.DiffRequest{Urn: receiptURN, ID: created.ID, State: created.Properties, OldInputs: raw, Inputs: raw.Set("auditLabel", property.New(property.Computed))})
	if err != nil || diff.DetailedDiff["auditLabel"].Kind != p.UpdateReplace {
		t.Fatal("unknown desired intent was replaced with its old zero value")
	}
	diff, err = server.Diff(p.DiffRequest{Urn: receiptURN, ID: created.ID, State: created.Properties, OldInputs: raw, Inputs: raw})
	if err != nil || !diff.HasChanges || diff.DetailedDiff["outcome"].InputDiff {
		t.Fatal("refresh could silently clear uncertainty into apparent success")
	}
	for range 2 {
		read, err := server.Read(p.ReadRequest{Urn: receiptURN, ID: created.ID, Properties: created.Properties, Inputs: raw})
		if err != nil || read.Properties.Get("outcome").AsString() != "uncertain" {
			t.Fatal("refresh rewrote uncertain history")
		}
		updated, err := server.Update(p.UpdateRequest{Urn: receiptURN, ID: created.ID, State: read.Properties, Inputs: raw})
		if err == nil || updated.PartialState == nil || updated.Properties.Get("receiptId").AsString() != created.ID || len(fixture.Records()) != 1 {
			t.Fatal("uncertain same-intent repair re-executed or lost the receipt")
		}
	}
	status = http.StatusOK
	next, err := server.Create(p.CreateRequest{Urn: receiptURN, Properties: raw.Set("executionKey", property.New("inspected-explicit-two"))})
	if err != nil || next.ID == created.ID || next.Properties.Get("outcome").AsString() != "submitted" || len(fixture.Records()) != 2 {
		t.Fatal("explicit post-inspection execution did not get a distinct receipt")
	}
	if err := server.Delete(p.DeleteRequest{Urn: receiptURN, ID: created.ID, Properties: created.Properties}); err != nil || len(fixture.Records()) != 2 {
		t.Fatal("discarding uncertainty caused an inverse operation")
	}
}

func TestReceiptProtocolRejectedMutationAndAcceptedObservationFailure(t *testing.T) {
	fixture := testutil.NewAPI(t)
	status := http.StatusForbidden
	fixture.Handle(http.MethodPost, "/v1/deployments/cloud/validate_custom_domains", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
	server := server(t, fixture)
	raw := inputs("one", "observation-fails")
	rejected, err := server.Create(p.CreateRequest{Urn: receiptURN, Properties: raw})
	if err == nil || rejected.ID != "" || rejected.PartialState != nil || len(fixture.Records()) != 1 {
		t.Fatal("rejected action fabricated accepted receipt state or was replayed")
	}
	status = http.StatusOK
	partial, err := server.Create(p.CreateRequest{Urn: receiptURN, Properties: raw})
	if err == nil || partial.ID == "" || partial.PartialState == nil || partial.Properties.Get("outcome").AsString() != "submitted" || strings.Contains(err.Error(), "operation-secret-sentinel") {
		t.Fatal("accepted action with failed observation lost evidence or leaked callback errors")
	}
	repaired, err := server.Update(p.UpdateRequest{Urn: receiptURN, ID: partial.ID, State: partial.Properties, Inputs: raw})
	if err != nil || repaired.Properties.Get("outcome").AsString() != "submitted" || len(fixture.Records()) != 2 {
		t.Fatal("accepted action was resubmitted to repair optional observation")
	}
	if _, err := server.Read(p.ReadRequest{Urn: receiptURN, ID: partial.ID, Properties: partial.Properties.Set("receiptId", property.New("other"))}); err == nil {
		t.Fatal("mismatched receipt state identity was accepted")
	}
}
