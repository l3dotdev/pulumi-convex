package code_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	convex "github.com/l3dev/pulumi-convex/provider/internal/provider"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/integration"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

const codeURN = resource.URN("urn:pulumi:test::code::convex:index:CodeDeployment::release")

type codeService struct {
	pushes      atomic.Int64
	validations atomic.Int64
	fail        atomic.Bool
}

func codeFixture(t *testing.T) (*testutil.API, *codeService, string) {
	t.Helper()
	fixture := testutil.NewAPI(t)
	remote := testutil.AttachRecoveries(t, fixture)
	remote.DeploymentActive = true
	remote.ExpectedToken = "code-management-fixture"
	service := new(codeService)
	fixture.Handle(http.MethodPost, "/v1/test-code/push", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer prod:cloud|code-deploy-secret" && r.Header.Get("Authorization") != "Bearer prod:cloud|rotated-code-secret" {
			t.Error("runner substituted ambient/provider authentication")
		}
		if r.Header.Get("X-Fixture-Dry-Run") == "1" {
			service.validations.Add(1)
		} else {
			service.pushes.Add(1)
		}
		if service.fail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	return fixture, service, testutil.CodeWorkspace(t)
}

func codeServer(t *testing.T, fixture *testutil.API, production bool) integration.Server {
	t.Helper()
	provider, err := testutil.NewCodeProvider()
	if production {
		provider, err = convex.New()
	}
	if err != nil {
		t.Fatal(err)
	}
	server := testutil.Protocol(t, provider)
	if err := server.Configure(p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New("code-management-fixture"), "endpoint": property.New(fixture.URL()), "insecureDevelopment": property.New(true), "maxRetries": property.New(float64(0)),
	})}); err != nil {
		t.Fatal(err)
	}
	return server
}

func codeInputs(root string) property.Map {
	return property.NewMap(map[string]property.Value{
		"deploymentName": property.New("cloud"), "deployKey": property.New("prod:cloud|code-deploy-secret"), "workingDirectory": property.New(root),
	})
}

func checkCode(t *testing.T, server integration.Server, inputs property.Map) property.Map {
	t.Helper()
	checked, err := server.Check(p.CheckRequest{Urn: codeURN, Inputs: inputs})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatalf("code inputs rejected: %v %v", err, checked.Failures)
	}
	return checked.Inputs
}

func TestCodeProtocolSourcePushNoOpRotationHistoricalReadAndRetainedCode(t *testing.T) {
	fixture, service, root := codeFixture(t)
	server := codeServer(t, fixture, false)
	inputs := checkCode(t, server, codeInputs(root))
	if len(fixture.Records()) != 0 || len(inputs.Get("releaseFingerprint").AsString()) != 64 {
		t.Fatal("Check ran CLI/API or failed to track source")
	}
	preview, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: inputs, DryRun: true})
	if err != nil || preview.ID != "" || preview.Properties.Get("previewValidation").AsString() != "disabled" || len(fixture.Records()) != 0 {
		t.Fatal("default preview launched validation or allocated release evidence")
	}
	created, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: inputs})
	if err != nil || created.ID != "v1/code-deployment/cloud" || service.pushes.Load() != 1 || created.Properties.Get("lastAppliedFingerprint").AsString() != inputs.Get("releaseFingerprint").AsString() || !created.Properties.Get("deployKey").IsSecret() {
		t.Fatalf("code create did not confirm staged push: %v", err)
	}
	for _, name := range []string{"convex/_generated/fixture.ts", ".cache/fixture"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(name))); !os.IsNotExist(err) {
			t.Fatal("CLI generation/cache write modified caller checkout")
		}
	}
	moved := root + "-unmounted"
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	read, err := server.Read(p.ReadRequest{Urn: codeURN, ID: created.ID, Properties: created.Properties, Inputs: inputs})
	if restoreErr := os.Rename(moved, root); restoreErr != nil {
		t.Fatal(restoreErr)
	}
	if err != nil || !read.Properties.Equals(created.Properties) || !read.Inputs.Get("deployKey").IsSecret() || service.pushes.Load() != 1 {
		t.Fatal("Read ran CLI, lost secret or fabricated new release evidence")
	}
	diff, err := server.Diff(p.DiffRequest{Urn: codeURN, ID: created.ID, State: read.Properties, Inputs: inputs, OldInputs: inputs})
	if err != nil || diff.HasChanges {
		t.Fatal("unchanged code release did not converge")
	}
	rotated := checkCode(t, server, codeInputs(root).Set("deployKey", property.New("prod:cloud|rotated-code-secret")).Set("dryRunOnPreview", property.New(true)))
	before := len(fixture.Records())
	updated, err := server.Update(p.UpdateRequest{Urn: codeURN, ID: created.ID, State: read.Properties, Inputs: rotated, OldInputs: inputs})
	if err != nil || len(fixture.Records()) != before || updated.Properties.Get("lastAppliedFingerprint").AsString() != created.Properties.Get("lastAppliedFingerprint").AsString() || !updated.Properties.Get("deployKey").IsSecret() {
		t.Fatal("credential/preview-policy-only apply pushed code or lost successful evidence")
	}
	if err := os.WriteFile(filepath.Join(root, "convex", "functions.ts"), []byte("export const fixture = 2;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed := checkCode(t, server, codeInputs(root).Set("deployKey", property.New("prod:cloud|rotated-code-secret")))
	released, err := server.Update(p.UpdateRequest{Urn: codeURN, ID: created.ID, State: updated.Properties, Inputs: changed, OldInputs: rotated})
	if err != nil || service.pushes.Load() != 2 || released.Properties.Get("lastAppliedFingerprint").AsString() == created.Properties.Get("lastAppliedFingerprint").AsString() {
		t.Fatal("source change did not push a new release")
	}
	before = len(fixture.Records())
	if err := server.Delete(p.DeleteRequest{Urn: codeURN, ID: created.ID, Properties: released.Properties}); err != nil || len(fixture.Records()) != before {
		t.Fatal("receipt deletion cleared code/deleted backend/revoked credentials")
	}
	if _, err := server.Read(p.ReadRequest{Urn: codeURN, ID: created.ID}); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatal("static lookup/import reconstructed source release evidence")
	}
	replacement := checkCode(t, server, codeInputs(root).Set("deploymentName", property.New("other")).Set("deployKey", property.New("prod:other|secret")))
	diff, err = server.Diff(p.DiffRequest{Urn: codeURN, ID: created.ID, State: released.Properties, Inputs: replacement, OldInputs: changed})
	if err != nil || diff.DetailedDiff["deploymentName"].Kind != p.UpdateReplace || diff.DeleteBeforeReplace {
		t.Fatal("code target change did not use non-destructive receipt replacement")
	}
}

func TestCodeProtocolCustomFunctionsDirectoryChangesTriggerUpdate(t *testing.T) {
	fixture, service, root := codeFixture(t)
	if err := os.MkdirAll(filepath.Join(root, "src", "backend"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "convex.json"), []byte(`{"functions":"src/backend/"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	function := filepath.Join(root, "src", "backend", "query.ts")
	if err := os.WriteFile(function, []byte("first custom source"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := codeServer(t, fixture, false)
	inputs := checkCode(t, server, codeInputs(root))
	created, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: inputs})
	if err != nil || service.pushes.Load() != 1 {
		t.Fatal("custom functions create failed", err)
	}
	if err := os.WriteFile(function, []byte("second custom source"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed := checkCode(t, server, codeInputs(root))
	diff, err := server.Diff(p.DiffRequest{Urn: codeURN, ID: created.ID, State: created.Properties, Inputs: changed, OldInputs: inputs})
	if err != nil || !diff.HasChanges {
		t.Fatal("custom functions change was invisible to the provider diff", err)
	}
	updated, err := server.Update(p.UpdateRequest{Urn: codeURN, ID: created.ID, State: created.Properties, Inputs: changed, OldInputs: inputs})
	if err != nil || service.pushes.Load() != 2 || updated.Properties.Get("lastAppliedFingerprint").AsString() == created.Properties.Get("lastAppliedFingerprint").AsString() {
		t.Fatal("custom functions change did not deploy a new release", err)
	}
	diff, err = server.Diff(p.DiffRequest{Urn: codeURN, ID: created.ID, State: updated.Properties, Inputs: changed, OldInputs: changed})
	if err != nil || diff.HasChanges {
		t.Fatal("custom functions release did not converge", err)
	}
}

func TestCodeProtocolPreviewOptInUnknownSkipsAndSnapshotMismatch(t *testing.T) {
	fixture, service, root := codeFixture(t)
	server := codeServer(t, fixture, false)
	inputs := checkCode(t, server, codeInputs(root).Set("dryRunOnPreview", property.New(true)))
	preview, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: inputs, DryRun: true})
	if err != nil || preview.ID != "" || service.validations.Load() != 1 || service.pushes.Load() != 0 || preview.Properties.Get("previewValidation").AsString() != "validated" {
		t.Fatalf("known-input opted preview did not validate without real push: %v", err)
	}
	localMissing := codeInputs(filepath.Join(root, "absent")).Set("deploymentName", property.New(property.Computed)).Set("deployKey", property.New(property.Computed)).Set("dryRunOnPreview", property.New(true))
	if checked, err := server.Check(p.CheckRequest{Urn: codeURN, Inputs: localMissing}); err != nil || len(checked.Failures) == 0 {
		t.Fatal("unknown target/key hid a known invalid local workspace")
	}
	for _, field := range []string{"deployKey", "workingDirectory", "deploymentName", "dryRunOnPreview"} {
		unknown := checkCode(t, server, codeInputs(root).Set("dryRunOnPreview", property.New(true)).Set(field, property.New(property.Computed)))
		before := len(fixture.Records())
		preview, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: unknown, DryRun: true})
		if err != nil || len(fixture.Records()) != before || preview.Properties.Get("previewValidation").AsString() != "skipped" {
			t.Fatal("unknown preview used stale/default key/source/target/policy")
		}
	}
	service.fail.Store(true)
	if _, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: inputs, DryRun: true}); err == nil || service.pushes.Load() != 0 {
		t.Fatal("known validation failure succeeded or activated code")
	}
	service.fail.Store(false)
	before := len(fixture.Records())
	if err := os.WriteFile(filepath.Join(root, "convex", "functions.ts"), []byte("changed after reviewed plan"), 0o600); err != nil {
		t.Fatal(err)
	}
	if response, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: inputs}); err == nil || !strings.Contains(err.Error(), "replan") || response.ID != "" || len(fixture.Records()) != before {
		t.Fatal("stale saved plan pushed an unreviewed source snapshot")
	}
}

func TestCodeProtocolUncertainCreateAndUpdateRetainEvidenceWithoutBlindReplay(t *testing.T) {
	for _, updating := range []bool{false, true} {
		fixture, service, root := codeFixture(t)
		server := codeServer(t, fixture, false)
		inputs := checkCode(t, server, codeInputs(root))
		var prior p.CreateResponse
		if updating {
			var err error
			prior, err = server.Create(p.CreateRequest{Urn: codeURN, Properties: inputs})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "convex", "functions.ts"), []byte("next release"), 0o600); err != nil {
				t.Fatal(err)
			}
			inputs = checkCode(t, server, codeInputs(root))
		}
		service.fail.Store(true)
		id := prior.ID
		var state property.Map
		if updating {
			failed, err := server.Update(p.UpdateRequest{Urn: codeURN, ID: id, State: prior.Properties, Inputs: inputs})
			if err == nil || failed.PartialState == nil || failed.Properties.Get("lastAppliedFingerprint").AsString() != prior.Properties.Get("lastAppliedFingerprint").AsString() || failed.Properties.Get("appliedAt").AsNumber() != prior.Properties.Get("appliedAt").AsNumber() {
				t.Fatal("failed update lost prior confirmed release metadata")
			}
			state = failed.Properties
		} else {
			failed, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: inputs})
			if err == nil || failed.PartialState == nil || failed.ID == "" || !failed.Properties.Get("lastAppliedFingerprint").IsNull() {
				t.Fatal("uncertain initial push lost receipt or fabricated success")
			}
			id, state = failed.ID, failed.Properties
		}
		if state.Get("outcome").AsString() != "uncertain" || state.Get("attemptedFingerprint").AsString() != inputs.Get("releaseFingerprint").AsString() {
			t.Fatal("uncertain release intent not recorded")
		}
		pushes := service.pushes.Load()
		read, err := server.Read(p.ReadRequest{Urn: codeURN, ID: id, Properties: state, Inputs: inputs})
		if err != nil {
			t.Fatal(err)
		}
		retry, err := server.Update(p.UpdateRequest{Urn: codeURN, ID: id, State: read.Properties, Inputs: inputs})
		if err == nil || retry.PartialState == nil || service.pushes.Load() != pushes {
			t.Fatal("retry/refresh silently replayed an uncertain code push")
		}
		service.fail.Store(false)
		deliberate := checkCode(t, server, codeInputs(root).Set("redeployTrigger", property.New("explicit-after-remote-inspection")))
		confirmed, err := server.Update(p.UpdateRequest{Urn: codeURN, ID: id, State: retry.Properties, Inputs: deliberate})
		if err != nil || service.pushes.Load() != pushes+1 || confirmed.Properties.Get("outcome").AsString() != "succeeded" || !confirmed.Properties.Get("attemptedFingerprint").IsNull() {
			t.Fatal("explicit new release intent could not execute once")
		}
	}
}

func TestCodeProtocolSecretSettingsAndUnverifiedCLIExecutionFailClosed(t *testing.T) {
	fixture, _, root := codeFixture(t)
	server := codeServer(t, fixture, true)
	checked, err := server.Check(p.CheckRequest{Urn: codeURN, Inputs: codeInputs(root).Set("redeployTrigger", property.New("secret-trigger").WithSecret(true))})
	if err != nil || len(checked.Failures) == 0 || strings.Contains(checked.Failures[0].Reason, "secret-trigger") {
		t.Fatal("public release digest accepted/leaked secret-derived settings")
	}
	inputs := checkCode(t, server, codeInputs(root))
	if err := os.WriteFile(filepath.Join(root, "node_modules", "convex", "package.json"), []byte(`{"name":"convex","version":"1.53.0","engines":{"node":">=22.0.0"},"bin":{"convex":"bin/main.js"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: inputs}); err == nil || len(fixture.Records()) != 0 {
		t.Fatal("unverified or lock-mismatched CLI executed through the production resource")
	}
}

func TestCodeProtocolPreviousSourceAfterUncertainUpdateRequiresAnotherPush(t *testing.T) {
	fixture, service, root := codeFixture(t)
	server := codeServer(t, fixture, false)
	original := checkCode(t, server, codeInputs(root))
	first, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: original})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "convex", "functions.ts")
	bytes, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("possibly activated next release"), 0o600); err != nil {
		t.Fatal(err)
	}
	next := checkCode(t, server, codeInputs(root))
	service.fail.Store(true)
	failed, err := server.Update(p.UpdateRequest{Urn: codeURN, ID: first.ID, State: first.Properties, Inputs: next})
	if err == nil {
		t.Fatal("controlled uncertainty missing")
	}
	if err := os.WriteFile(file, bytes, 0o600); err != nil {
		t.Fatal(err)
	}
	reverted := checkCode(t, server, codeInputs(root))
	service.fail.Store(false)
	confirmed, err := server.Update(p.UpdateRequest{Urn: codeURN, ID: first.ID, State: failed.Properties, Inputs: reverted})
	if err != nil || service.pushes.Load() != 3 || confirmed.Properties.Get("outcome").AsString() != "succeeded" || !confirmed.Properties.Get("attemptedFingerprint").IsNull() {
		t.Fatal("returning to prior source silently reused historical success despite an intervening uncertain push")
	}
}

func TestCodeProtocolRejectsBypassedValidationUnknownApplyAndMalformedReceipts(t *testing.T) {
	fixture, service, root := codeFixture(t)
	server := codeServer(t, fixture, false)
	inputs := checkCode(t, server, codeInputs(root))
	for index, raw := range []property.Map{
		codeInputs(root).Set("workspaceRoot", property.New("")),
		codeInputs(root).Set("timeoutSeconds", property.New(float64(0))),
		codeInputs(root).Set("timeoutSeconds", property.New(float64(-1))),
		codeInputs(root).Set("timeoutSeconds", property.New(float64(1801))),
		codeInputs(root).Set("timeoutSeconds", property.New(1.5)),
		codeInputs(root).Set("typecheck", property.New("arbitrary-mode")),
		codeInputs(root).Set("deployKey", property.New("prod:other|secret")),
		codeInputs(root).Set("sources", property.New(map[string]property.Value{"includes": property.New([]property.Value{property.New("../escape/**")})})),
	} {
		checked, err := server.Check(p.CheckRequest{Urn: codeURN, Inputs: raw})
		if err == nil && len(checked.Failures) == 0 {
			t.Fatalf("invalid code settings case %d passed Check", index)
		}
	}
	for _, raw := range []property.Map{
		inputs.Set("deployKey", property.New(property.Computed)),
		inputs.Set("sourceFingerprint", property.New(property.Computed)),
		inputs.Set("auditMessage", property.New("private-audit").WithSecret(true)),
		inputs.Set("allowDeletingLargeIndexes", property.New(true).WithSecret(true)),
		inputs.Set("timeoutSeconds", property.New(1.5)),
		inputs.Set("releaseFingerprint", property.Value{}),
	} {
		if _, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: raw}); err == nil {
			t.Fatal("direct Create bypassed validation or executed unknown inputs")
		}
	}
	if service.pushes.Load() != 0 || len(fixture.Records()) != 0 {
		t.Fatal("invalid inputs reached API or CLI")
	}
	created, err := server.Create(p.CreateRequest{Urn: codeURN, Properties: inputs})
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []property.Map{
		inputs.Set("deployKey", property.New(property.Computed)),
		inputs.Set("deployKey", property.New("prod:other|secret")),
		inputs.Set("deploymentName", property.New("other")),
		inputs.Set("releaseFingerprint", property.Value{}),
		inputs.Set("auditMessage", property.New("private-audit").WithSecret(true)),
	} {
		if _, err := server.Update(p.UpdateRequest{Urn: codeURN, ID: created.ID, State: created.Properties, Inputs: raw}); err == nil {
			t.Fatal("direct Update bypassed explicit target/auth/source validation")
		}
	}
	for _, state := range []property.Map{
		created.Properties.Set("deploymentName", property.New("../invalid")),
		created.Properties.Set("deploymentName", property.New("other")),
		property.NewMap(nil),
	} {
		if _, err := server.Read(p.ReadRequest{Urn: codeURN, ID: created.ID, Properties: state}); err == nil {
			t.Fatal("malformed or imported receipt read accepted")
		}
		if _, err := server.Diff(p.DiffRequest{Urn: codeURN, ID: created.ID, State: state, Inputs: inputs}); err == nil {
			t.Fatal("malformed receipt diff accepted")
		}
		if _, err := server.Update(p.UpdateRequest{Urn: codeURN, ID: created.ID, State: state, Inputs: inputs}); err == nil {
			t.Fatal("malformed receipt update accepted")
		}
	}
	for _, field := range []string{"deploymentName", "deployKey", "dryRunOnPreview"} {
		diff, err := server.Diff(p.DiffRequest{Urn: codeURN, ID: created.ID, State: created.Properties, Inputs: inputs.Set(field, property.New(property.Computed)), OldInputs: inputs})
		kind := p.Update
		if field == "deploymentName" {
			kind = p.UpdateReplace
		}
		if err != nil || !diff.HasChanges || diff.DetailedDiff[field].Kind != kind {
			t.Fatal("unknown desired field lost its diff/replacement semantics")
		}
	}
	uncertain := created.Properties.Set("attemptedFingerprint", inputs.Get("releaseFingerprint")).Set("outcome", property.New("uncertain"))
	diff, err := server.Diff(p.DiffRequest{Urn: codeURN, ID: created.ID, State: uncertain, Inputs: inputs, OldInputs: inputs})
	if err != nil || !diff.HasChanges || diff.DetailedDiff["outcome"].InputDiff {
		t.Fatal("uncertain intent was silently accepted as converged")
	}
	if service.pushes.Load() != 1 {
		t.Fatal("failed guard checks replayed code")
	}
}

func TestCodeProtocolReadDistinguishesMissingFromDeniedWithoutLocalRuntime(t *testing.T) {
	fixture := testutil.NewAPI(t)
	status := new(atomic.Int64)
	fixture.Handle(http.MethodGet, "/v1/deployments/cloud", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(int(status.Load()))
		_, _ = w.Write([]byte(`{"code":"FixtureReadFailure"}`))
	})
	server := codeServer(t, fixture, false)
	inputs := codeInputs(filepath.Join(t.TempDir(), "not-mounted"))
	state := inputs.Set("lastAppliedFingerprint", property.New("historical-success"))
	for _, code := range []int{http.StatusForbidden, http.StatusUnauthorized, http.StatusNotFound, http.StatusServiceUnavailable} {
		status.Store(int64(code))
		read, err := server.Read(p.ReadRequest{Urn: codeURN, ID: "v1/code-deployment/cloud", Properties: state, Inputs: inputs})
		if code == http.StatusNotFound {
			if err != nil || read.ID != "" {
				t.Fatal("confirmed missing target did not remove code receipt")
			}
		} else if err == nil {
			t.Fatal("failed target read fabricated missing or synchronized code")
		}
	}
	if len(fixture.Records()) != 4 {
		t.Fatal("Read retried despite disabled retries or launched unexpected CLI/API work")
	}
}
