package code

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStageCustomFunctionsDirectoryAndConfigReplan(t *testing.T) {
	workspace, settings := captureFixture(t)
	config := filepath.Join(workspace.Application, "convex.json")
	writeFixture(t, config, `{"functions":"./src/backend/"}`)
	writeFixture(t, filepath.Join(workspace.Application, "src", "backend", "query.ts"), "custom source")
	writeFixture(t, filepath.Join(workspace.Application, "src", "backend", "_generated", "api.ts"), "caller generated")
	snapshot, err := Capture(workspace, Sources{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := Stage(workspace, Sources{}, settings, snapshot.ReleaseFingerprint, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := stage.Close(); err != nil {
			t.Error(err)
		}
	}()
	stagedFunction := filepath.Join(stage.Application, "src", "backend", "query.ts")
	data, err := os.ReadFile(stagedFunction)
	if err != nil || string(data) != "custom source" {
		t.Fatal("custom functions were not copied into the execution workspace", err)
	}
	data, err = os.ReadFile(filepath.Join(stage.Application, "convex.json"))
	if err != nil || string(data) != `{"functions":"./src/backend/"}` {
		t.Fatal("staging changed the effective functions config", err)
	}
	for _, name := range []string{"convex/functions.ts", "src/backend/_generated/api.ts"} {
		if _, err := os.Stat(filepath.Join(stage.Application, filepath.FromSlash(name))); !os.IsNotExist(err) {
			t.Fatal("staging copied default/generated sources outside the snapshot", err)
		}
	}
	writeFixture(t, stagedFunction, "isolated change")
	unchanged, err := Capture(workspace, Sources{}, settings)
	if err != nil || unchanged.ReleaseFingerprint != snapshot.ReleaseFingerprint {
		t.Fatal("custom-path staging wrote into the caller checkout", err)
	}
	writeFixture(t, config, `{"functions":"convex/"}`)
	parent := t.TempDir()
	if _, err := Stage(workspace, Sources{}, settings, snapshot.ReleaseFingerprint, parent); err == nil || !strings.Contains(err.Error(), "replan") {
		t.Fatal("functions config changed after planning without requiring a replan", err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 0 {
		t.Fatal("rejected config change allocated an execution copy", err)
	}
}

func TestStageCanonicalizesAliasedTemporaryParentAndKeepsCredentialContained(t *testing.T) {
	workspace, settings := captureFixture(t)
	snapshot, err := Capture(workspace, Sources{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(t.TempDir(), "physical temporary parent")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "aliased temporary parent")
	linkDirectory(t, parent, alias)
	stage, err := Stage(workspace, Sources{}, settings, snapshot.ReleaseFingerprint, alias)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := stage.Close(); err != nil {
			t.Error(err)
		}
	}()
	canonical, err := realPath(stage.Root)
	if err != nil || canonical != stage.Root {
		t.Fatal("staging root retained a temporary-directory alias")
	}
	runtime := Runtime{NodeExecutable: filepath.Join(stage.Root, "runtime", "node")}
	if err := stage.WithCredential("prod:cloud|aliased-stage-fixture", func(file string) error {
		_, err := BuildCommand(workspace, stage, runtime, settings, ExecutionPolicy{}, file, nil)
		return err
	}); err != nil {
		t.Fatal("canonical staged credential was rejected", err)
	}
	if err := stage.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(canonical); !os.IsNotExist(err) {
		t.Fatal("canonical execution copy was not cleaned up")
	}
	if _, err := os.Stat(parent); err != nil {
		t.Fatal("cleanup removed the caller-owned temporary parent")
	}
}

func TestStageRejectsTemporaryAliasPointingInsideCallerWorkspace(t *testing.T) {
	workspace, settings := captureFixture(t)
	parent := filepath.Join(workspace.Root, "caller-owned-stage-parent")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "outside alias into caller")
	linkDirectory(t, parent, alias)
	snapshot, err := Capture(workspace, Sources{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := Stage(workspace, Sources{}, settings, snapshot.ReleaseFingerprint, alias)
	if stage != nil {
		if closeErr := stage.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}
	if err == nil {
		t.Fatal("temporary alias bypassed checkout isolation")
	}
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 0 {
		t.Fatal("rejected staging left generated content in the checkout")
	}
}

func TestStageIsolatedSourcesDependenciesAndCredentialCleanup(t *testing.T) {
	workspace, settings := captureFixture(t)
	writeFixture(t, filepath.Join(workspace.Application, ".env.local"), "CONVEX_DEPLOY_KEY=ambient-secret")
	writeFixture(t, filepath.Join(workspace.Application, "convex", "_generated", "api.ts"), "caller-codegen")
	shim := filepath.Join(workspace.Application, "node_modules", ".bin", "fixture.cmd")
	writeFixture(t, shim, "NODE_PATH="+workspace.Root+"\n")
	snapshot, err := Capture(workspace, Sources{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	stage, err := Stage(workspace, Sources{}, settings, snapshot.ReleaseFingerprint, parent)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := stage.Close(); err != nil {
			t.Error(err)
		}
	}()
	root := stage.Root
	if stage.Application == workspace.Application || !within(root, stage.Application) || !within(root, stage.Entrypoint) {
		t.Fatal("execution was routed into caller checkout")
	}
	if _, err := os.Stat(filepath.Join(stage.Application, ".env.local")); !os.IsNotExist(err) {
		t.Fatal("ambient credentials copied to isolated targeting configuration")
	}
	shimBytes, err := os.ReadFile(filepath.Join(stage.Application, "node_modules", ".bin", "fixture.cmd"))
	if err != nil || strings.Contains(string(shimBytes), workspace.Root) || !strings.Contains(string(shimBytes), stage.Root) {
		t.Fatal("staged pnpm shim retained caller NODE_PATH routing")
	}
	writeFixture(t, filepath.Join(stage.Application, "convex", "_generated", "api.ts"), "staged-codegen")
	writeFixture(t, filepath.Join(stage.Application, ".cache", "build"), "staged-cache")
	// Dependencies are copies as well: a hostile/tooling write cannot alter the
	// caller package through a direct node_modules junction or shared hardlink.
	writeFixture(t, stage.Entrypoint, "// changed only inside stage")
	original, err := os.ReadFile(workspace.Entrypoint)
	if err != nil || strings.Contains(string(original), "changed only") {
		t.Fatal("stage dependency write modified original installed package")
	}
	for _, callbackError := range []error{nil, errors.New("controlled failure"), context.Canceled} {
		var credential string
		err := stage.WithCredential("deployment-specific-secret", func(path string) error {
			credential = path
			if !within(root, path) {
				t.Fatal("temporary credential escaped isolated workspace")
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "CONVEX_DEPLOY_KEY=deployment-specific-secret\n" {
				t.Fatal("private credential file contents wrong")
			}
			return callbackError
		})
		if !errors.Is(err, callbackError) {
			t.Fatal("credential callback result changed")
		}
		if _, err := os.Stat(credential); !os.IsNotExist(err) {
			t.Fatal("temporary credentials survived success/failure/cancellation")
		}
	}
	if err := stage.WithCredential("bad\nsecret", func(string) error { t.Fatal("invalid credential callback executed"); return nil }); err == nil {
		t.Fatal("line-injecting credential accepted")
	}
	after, err := Capture(workspace, Sources{}, settings)
	if err != nil || after.ReleaseFingerprint != snapshot.ReleaseFingerprint {
		t.Fatal("staging/codegen/cache/credential execution mutated source checkout")
	}
	if err := stage.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("stage close retained execution data")
	}
	if !regularFile(workspace.Entrypoint) {
		t.Fatal("stage cleanup deleted caller installation")
	}
}

func TestStagePnpmWorkspaceLinksResolveOnlyToCopiedDeclaredSources(t *testing.T) {
	workspace, settings := captureFixture(t)
	shared := filepath.Join(workspace.Root, "packages", "shared")
	writeFixture(t, filepath.Join(shared, "package.json"), `{"name":"shared"}`)
	writeFixture(t, filepath.Join(shared, "index.ts"), "original shared source")
	virtual := filepath.Join(workspace.Root, "node_modules", ".pnpm", "convex@1.52.0", "node_modules", "convex")
	if err := os.MkdirAll(filepath.Dir(virtual), 0o755); err != nil {
		t.Fatal(err)
	}
	convex := filepath.Join(workspace.Application, "node_modules", "convex")
	if err := os.Rename(convex, virtual); err != nil {
		t.Fatal(err)
	}
	linkDirectory(t, virtual, convex)
	linkDirectory(t, shared, filepath.Join(workspace.Application, "node_modules", "shared"))
	linkDirectory(t, shared, filepath.Join(workspace.Application, "convex", "shared"))
	resolved, err := ResolveWorkspace(workspace.Application, workspace.Root)
	if err != nil {
		t.Fatal(err)
	}
	sources := Sources{AdditionalPaths: []string{"packages/shared"}}
	snapshot, err := Capture(resolved, sources, settings)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := Stage(resolved, sources, settings, snapshot.ReleaseFingerprint, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := stage.Root
	stagedPackage, err := realPath(filepath.Join(stage.Application, "node_modules", "shared"))
	if err != nil || stagedPackage != filepath.Join(root, "packages", "shared") {
		t.Fatal("pnpm workspace link still points to original caller package")
	}
	stagedCLI, err := realPath(filepath.Join(stage.Application, "node_modules", "convex", "bin", "main.js"))
	if err != nil || !within(root, stagedCLI) {
		t.Fatal("pnpm CLI link escaped execution copy")
	}
	writeFixture(t, filepath.Join(stagedPackage, "index.ts"), "staged-only mutation")
	data, err := os.ReadFile(filepath.Join(shared, "index.ts"))
	if err != nil || string(data) != "original shared source" {
		t.Fatal("workspace package staging changed source checkout")
	}
	if err := stage.Close(); err != nil {
		t.Fatal(err)
	}
	if !regularFile(filepath.Join(shared, "index.ts")) || !regularFile(resolved.Entrypoint) {
		t.Fatal("junction cleanup traversed into caller sources")
	}
}

func TestStageReplanAndUndeclaredDependencyFailuresLeaveNoExecutionCopy(t *testing.T) {
	workspace, settings := captureFixture(t)
	snapshot, err := Capture(workspace, Sources{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	writeFixture(t, filepath.Join(workspace.Application, "convex", "schema.ts"), "changed since plan")
	if _, err := Stage(workspace, Sources{}, settings, snapshot.ReleaseFingerprint, parent); err == nil || !strings.Contains(err.Error(), "replan") {
		t.Fatal("stale saved-plan snapshot silently deployed different bytes")
	}
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 0 {
		t.Fatal("replan failure allocated execution copy")
	}
	undeclared := filepath.Join(workspace.Root, "packages", "undeclared")
	writeFixture(t, filepath.Join(undeclared, "package.json"), `{"name":"undeclared"}`)
	linkDirectory(t, undeclared, filepath.Join(workspace.Application, "node_modules", "undeclared"))
	current, err := Capture(workspace, Sources{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Stage(workspace, Sources{}, settings, current.ReleaseFingerprint, parent); err == nil {
		t.Fatal("undeclared installed workspace source copied silently")
	}
	entries, err = os.ReadDir(parent)
	if err != nil || len(entries) != 0 {
		t.Fatal("failed stage retained private execution data")
	}
	if err := (*Staging)(nil).Close(); err != nil {
		t.Fatal(err)
	}
	if err := (&Staging{}).WithCredential("secret", func(string) error { return nil }); err == nil {
		t.Fatal("inactive stage accepted credentials")
	}
}
