//go:build engine

package engine

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/pulumi/pulumi/sdk/v3/go/auto/optpreview"
	"github.com/pulumi/pulumi/sdk/v3/go/auto/optup"
	"github.com/pulumi/pulumi/sdk/v3/go/common/apitype"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

const codeTestPlugin = "./internal/testutil/cmd/code-plugin"

type fixtureCodeDeployment struct {
	pulumi.CustomResourceState
	LastAppliedFingerprint pulumi.StringPtrOutput  `pulumi:"lastAppliedFingerprint"`
	AppliedAt              pulumi.Float64PtrOutput `pulumi:"appliedAt"`
	DeployKey              pulumi.StringOutput     `pulumi:"deployKey"`
	Outcome                pulumi.StringPtrOutput  `pulumi:"outcome"`
}
type fixtureCodeKey struct {
	pulumi.CustomResourceState
	DeployKey pulumi.StringOutput `pulumi:"deployKey"`
}

func codeProgram(endpoint, root, key, trigger string, preview, dependency bool) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "code-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint), "insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(0),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		var deployKey pulumi.Input = pulumi.ToSecret(key)
		if dependency {
			var fixtureKey fixtureCodeKey
			if err := ctx.RegisterResource("convex:testing:CodeFixtureKey", "key", pulumi.Map{"name": pulumi.String("explicit-prerequisite")}, &fixtureKey, pulumi.Provider(&provider), pulumi.Version(version.Version)); err != nil {
				return err
			}
			deployKey = fixtureKey.DeployKey
		}
		var release fixtureCodeDeployment
		args := pulumi.Map{
			"deploymentName": pulumi.String("cloud"), "deployKey": deployKey, "workingDirectory": pulumi.String(root), "dryRunOnPreview": pulumi.Bool(preview),
		}
		if trigger != "" {
			args["redeployTrigger"] = pulumi.String(trigger)
		}
		if err := ctx.RegisterResource("convex:index:CodeDeployment", "release", args, &release, pulumi.Provider(&provider), pulumi.Version(version.Version)); err != nil {
			return err
		}
		ctx.Export("lastApplied", release.LastAppliedFingerprint)
		ctx.Export("appliedAt", release.AppliedAt)
		ctx.Export("key", release.DeployKey)
		ctx.Export("outcome", release.Outcome)
		return nil
	}
}

func codeEngineFixture(t *testing.T) (*testutil.API, *atomic.Int64, *atomic.Int64, *atomic.Bool, string) {
	t.Helper()
	fixture := testutil.NewAPI(t)
	remote := testutil.AttachRecoveries(t, fixture)
	remote.ExpectedToken, remote.DeploymentActive = "engine-fixture-token", true
	pushes, validations, fail := new(atomic.Int64), new(atomic.Int64), new(atomic.Bool)
	fixture.Handle(http.MethodPost, "/v1/test-code/push", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer prod:cloud|code-deploy-secret" && r.Header.Get("Authorization") != "Bearer prod:cloud|rotated-code-secret" {
			t.Error("code runner used provider/stale/ambient credential")
		}
		if r.Header.Get("X-Fixture-Dry-Run") == "1" {
			validations.Add(1)
		} else {
			pushes.Add(1)
		}
		if fail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	return fixture, pushes, validations, fail, testutil.CodeWorkspace(t)
}

func TestCodeEngineStagedLifecycleSourceUpdatesRotationAndNoInverse(t *testing.T) {
	fixture, pushes, validations, _, root := codeEngineFixture(t)
	harness := newHarnessWithPlugin(t, fixture, codeProgram(fixture.URL(), root, "prod:cloud|code-deploy-secret", "", false, false), codeTestPlugin)
	preview, err := harness.stack.Preview(t.Context())
	if err != nil || len(fixture.Records()) != 0 || validations.Load() != 0 {
		t.Fatal("default code preview launched CLI/API")
	}
	created, err := harness.stack.Up(t.Context())
	if err != nil || pushes.Load() != 1 || created.Outputs["lastApplied"].Value == nil || !created.Outputs["key"].Secret {
		t.Fatalf("code release failed real staged create: %v", err)
	}
	assertCodeCheckpoint(t, harness, false)
	initial := created.Outputs["lastApplied"].Value
	before := len(fixture.Records())
	if _, err := harness.stack.Up(t.Context()); err != nil || len(fixture.Records()) != before {
		t.Fatal("unchanged code apply ran CLI or remote reads")
	}
	harness.stack.Workspace().SetProgram(codeProgram(fixture.URL(), root, "prod:cloud|rotated-code-secret", "", true, false))
	rotated, err := harness.stack.Up(t.Context())
	if err != nil || pushes.Load() != 1 || rotated.Outputs["lastApplied"].Value != initial {
		t.Fatal("credential/preview-only update pushed code")
	}
	before = len(fixture.Records())
	if _, err := harness.stack.Preview(t.Context()); err != nil || len(fixture.Records()) != before || validations.Load() != 0 {
		t.Fatal("opt-in preview manufactured a diff merely to run validation")
	}
	if err := os.WriteFile(filepath.Join(root, "convex", "functions.ts"), []byte("export const fixture = 2;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	updated, err := harness.stack.Up(t.Context())
	if err != nil || pushes.Load() != 2 || updated.Outputs["lastApplied"].Value == initial {
		t.Fatal("source edit not detected through provider Check fingerprint")
	}
	for _, name := range []string{"convex/_generated/fixture.ts", ".cache/fixture"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(name))); !os.IsNotExist(err) {
			t.Fatal("controlled CLI wrote generated/cache files into checkout")
		}
	}
	generated := filepath.Join(root, "convex", "_generated")
	if err := os.MkdirAll(generated, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(generated, "caller.ts"), []byte("changed generated bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	before = len(fixture.Records())
	if _, err := harness.stack.Up(t.Context()); err != nil || len(fixture.Records()) != before {
		t.Fatal("excluded generated bytes caused a deployment loop")
	}
	harness.stack.Workspace().SetProgram(codeProgram(fixture.URL(), root, "prod:cloud|rotated-code-secret", "explicit-redeploy", true, false))
	if _, err := harness.stack.Up(t.Context()); err != nil || pushes.Load() != 3 {
		t.Fatal("explicit redeploy did not push unchanged source once")
	}
	beforePushes := pushes.Load()
	if _, err := harness.stack.Refresh(t.Context()); err != nil || pushes.Load() != beforePushes {
		t.Fatal("refresh launched CLI")
	}
	assertCodeCheckpoint(t, harness, false)
	before = len(fixture.Records())
	if _, err := harness.stack.Destroy(t.Context()); err != nil || len(fixture.Records()) != before {
		t.Fatal("code receipt delete mutated backend/key/code")
	}
	for _, text := range []string{preview.StdOut, preview.StdErr, created.StdOut, created.StdErr, rotated.StdOut, rotated.StdErr, updated.StdOut, updated.StdErr} {
		if strings.Contains(text, "code-deploy-secret") || strings.Contains(text, "rotated-code-secret") || strings.Contains(text, "engine-fixture-token") {
			t.Fatal("engine code logs exposed execution/provider secrets")
		}
	}
}

func TestCodeEngineCustomFunctionsDirectory(t *testing.T) {
	fixture, pushes, _, _, root := codeEngineFixture(t)
	custom := filepath.Join(root, "src", "backend")
	if err := os.MkdirAll(filepath.Dir(custom), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "convex"), custom); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "convex.json"), []byte(`{"functions":"src/backend/"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	harness := newHarnessWithPlugin(t, fixture, codeProgram(fixture.URL(), root, "prod:cloud|code-deploy-secret", "", false, false), codeTestPlugin)
	created, err := harness.stack.Up(t.Context())
	if err != nil || pushes.Load() != 1 {
		t.Fatal("custom functions create failed", err)
	}
	if err := os.WriteFile(filepath.Join(custom, "functions.ts"), []byte("export const fixture = 2;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	updated, err := harness.stack.Up(t.Context())
	if err != nil || pushes.Load() != 2 || updated.Outputs["lastApplied"].Value == created.Outputs["lastApplied"].Value {
		t.Fatal("custom functions edit did not trigger an engine update", err)
	}
	before := len(fixture.Records())
	if _, err := harness.stack.Up(t.Context()); err != nil || len(fixture.Records()) != before {
		t.Fatal("unchanged custom functions apply did not converge", err)
	}
	if _, err := harness.stack.Destroy(t.Context()); err != nil || len(fixture.Records()) != before {
		t.Fatal("custom functions receipt deletion mutated the backend", err)
	}
}

func TestCodeEngineSavedPlanRejectsChangedSourceBeforePush(t *testing.T) {
	fixture, pushes, _, _, root := codeEngineFixture(t)
	harness := newHarnessWithPlugin(t, fixture, codeProgram(fixture.URL(), root, "prod:cloud|code-deploy-secret", "", false, false), codeTestPlugin)
	plan := filepath.Join(harness.root, "reviewed-plan.json")
	if _, err := harness.stack.Preview(t.Context(), optpreview.Plan(plan)); err != nil {
		t.Fatal("could not save reviewed code plan")
	}
	if err := os.WriteFile(filepath.Join(root, "convex", "functions.ts"), []byte("unreviewed source after saved plan"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := harness.stack.Up(t.Context(), optup.Plan(plan)); err == nil || pushes.Load() != 0 {
		t.Fatal("saved-plan mismatch deployed unreviewed source")
	}
	if _, err := harness.stack.Up(t.Context()); err != nil || pushes.Load() != 1 {
		t.Fatal("new plan could not deploy reviewed source after mismatch")
	}
}

func TestCodeEngineUncertainInitialCreateIsNotReplayed(t *testing.T) {
	fixture, pushes, _, fail, root := codeEngineFixture(t)
	harness := newHarnessWithPlugin(t, fixture, codeProgram(fixture.URL(), root, "prod:cloud|code-deploy-secret", "", false, false), codeTestPlugin)
	fail.Store(true)
	if _, err := harness.stack.Up(t.Context()); err == nil || pushes.Load() != 1 {
		t.Fatal("uncertain initial code push succeeded or replayed")
	}
	deployment, err := harness.stack.Export(t.Context())
	if err != nil {
		t.Fatal("cannot inspect initial uncertainty checkpoint")
	}
	var checkpoint apitype.DeploymentV3
	if err := json.Unmarshal(deployment.Deployment, &checkpoint); err != nil {
		t.Fatal("cannot decode initial uncertainty checkpoint")
	}
	found := false
	for _, state := range checkpoint.Resources {
		if state.Type == "convex:index:CodeDeployment" {
			found = true
			if state.ID == "" || state.Outputs["lastAppliedFingerprint"] != nil || state.Outputs["attemptedFingerprint"] == nil || state.Outputs["outcome"] != "uncertain" {
				t.Fatal("uncertain initial checkpoint lost intent or fabricated success")
			}
		}
	}
	if !found {
		t.Fatal("uncertain create lost code receipt")
	}
	fail.Store(false)
	if _, err := harness.stack.Refresh(t.Context()); err != nil || pushes.Load() != 1 {
		t.Fatal("initial uncertain refresh launched code")
	}
	if _, err := harness.stack.Up(t.Context()); err == nil || pushes.Load() != 1 {
		t.Fatal("same uncertain initial intent was replayed")
	}
	harness.stack.Workspace().SetProgram(codeProgram(fixture.URL(), root, "prod:cloud|code-deploy-secret", "inspected-initial-outcome", false, false))
	if _, err := harness.stack.Up(t.Context()); err != nil || pushes.Load() != 2 {
		t.Fatal("explicit new intent did not recover initial uncertainty")
	}
}

func TestCodeEngineUnknownKeySkipsAndOptedPreviewNeverActivates(t *testing.T) {
	fixture, pushes, validations, fail, root := codeEngineFixture(t)
	harness := newHarnessWithPlugin(t, fixture, codeProgram(fixture.URL(), root, "", "", true, true), codeTestPlugin)
	preview, err := harness.stack.Preview(t.Context())
	if err != nil || pushes.Load() != 0 || validations.Load() != 0 || len(fixture.Records()) != 0 || !strings.Contains(preview.StdOut+preview.StdErr, "skipped") {
		t.Fatal("new dependency preview did not visibly skip unresolved key")
	}
	if _, err := harness.stack.Up(t.Context()); err != nil || pushes.Load() != 1 {
		t.Fatalf("resolved key graph failed: %v", err)
	}
	// Change source so the engine genuinely invokes preview Update.
	if err := os.WriteFile(filepath.Join(root, "convex", "functions.ts"), []byte("source for preview"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := harness.stack.Preview(t.Context()); err != nil || pushes.Load() != 1 || validations.Load() != 1 {
		t.Fatal("opted preview failed validation or activated code")
	}
	fail.Store(true)
	if _, err := harness.stack.Preview(t.Context()); err == nil || pushes.Load() != 1 || validations.Load() != 2 {
		t.Fatal("known validation error did not fail preview mutation-free")
	}
	fail.Store(false)
}

func TestCodeEngineUncertainUpdatePreservesSuccessAcrossRefreshWithoutReplay(t *testing.T) {
	fixture, pushes, _, fail, root := codeEngineFixture(t)
	harness := newHarnessWithPlugin(t, fixture, codeProgram(fixture.URL(), root, "prod:cloud|code-deploy-secret", "", false, false), codeTestPlugin)
	first, err := harness.stack.Up(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "convex", "functions.ts"), []byte("ambiguous next source"), 0o600); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	if _, err := harness.stack.Up(t.Context()); err == nil || pushes.Load() != 2 {
		t.Fatal("ambiguous update succeeded or automatically retried")
	}
	assertCodeCheckpoint(t, harness, true)
	if _, err := harness.stack.Refresh(t.Context()); err != nil || pushes.Load() != 2 {
		t.Fatal("uncertain refresh pushed code")
	}
	if _, err := harness.stack.Up(t.Context()); err == nil || pushes.Load() != 2 {
		t.Fatal("refresh cleared uncertainty or replayed same intent")
	}
	fail.Store(false)
	harness.stack.Workspace().SetProgram(codeProgram(fixture.URL(), root, "prod:cloud|code-deploy-secret", "explicit-after-inspection", false, false))
	next, err := harness.stack.Up(t.Context())
	if err != nil || pushes.Load() != 3 || next.Outputs["lastApplied"].Value == first.Outputs["lastApplied"].Value {
		t.Fatal("deliberate new intent did not confirm a new successful release")
	}
}

func assertCodeCheckpoint(t *testing.T, harness *harness, uncertain bool) {
	t.Helper()
	ws := harness.stack.Workspace()
	env := []string{}
	for key, value := range ws.GetEnvVars() {
		env = append(env, key+"="+value)
	}
	output, _, _, err := installedPulumi(t).Run(t.Context(), ws.WorkDir(), nil, nil, nil, env, "stack", "export", "--stack", harness.stack.Name())
	if err != nil || strings.Contains(output, "code-deploy-secret") || strings.Contains(output, "rotated-code-secret") {
		t.Fatal("code deployment checkpoint exposed plaintext credential")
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
	for _, state := range checkpoint.Resources {
		if state.Type != "convex:index:CodeDeployment" {
			continue
		}
		found = true
		for _, values := range []map[string]any{state.Inputs, state.Outputs} {
			envelope, ok := values["deployKey"].(map[string]any)
			if !ok || envelope["ciphertext"] == nil {
				t.Fatal("code input/output key lost encrypted envelope")
			}
		}
		if state.Outputs["lastAppliedFingerprint"] == nil {
			t.Fatal("code checkpoint lost prior successful release")
		}
		if uncertain && (state.Outputs["outcome"] != "uncertain" || state.Outputs["attemptedFingerprint"] == nil) {
			t.Fatal("code checkpoint cleared uncertain attempt")
		}
	}
	if !found {
		t.Fatal("code resource checkpoint missing")
	}
}
