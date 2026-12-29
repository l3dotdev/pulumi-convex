//go:build cli

package cliworkspace_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/code"
)

func TestInstalledPnpmWorkspaceStagesAndRunsPinnedCLIWithoutCheckoutWrites(t *testing.T) {
	app, err := filepath.Abs(filepath.Join("..", "..", "..", "examples", "code-workspace"))
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := code.ResolveWorkspace(app, "")
	if err != nil {
		t.Fatal(err)
	}
	settings := code.ReleaseSettings{DeploymentName: "fixture", Typecheck: "enable", Codegen: true}
	snapshot, err := code.Capture(workspace, code.Sources{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := code.StageContext(t.Context(), workspace, code.Sources{}, settings, snapshot.ReleaseFingerprint, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := stage.Close(); err != nil {
			t.Error(err)
		}
	}()
	runner := code.NewProcessRunner()
	isolated := workspace
	isolated.Application = stage.Application
	runtime, err := code.ProbeRuntime(t.Context(), "", isolated, runner)
	if err != nil {
		t.Fatal(err)
	}
	environment, err := code.ChildEnvironment(stage, runtime, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	result, err := runner.Run(t.Context(), code.Command{
		Executable: runtime.NodeExecutable, Arguments: []string{stage.Entrypoint, "--version"}, Directory: stage.Application, Environment: environment,
	})
	if err != nil || strings.TrimSpace(result.Stdout) != "1.52.0" {
		t.Fatal("copied pnpm graph could not execute the pinned CLI")
	}
	after, err := code.Capture(workspace, code.Sources{}, settings)
	if err != nil || after.ReleaseFingerprint != snapshot.ReleaseFingerprint {
		t.Fatal("installed pnpm staging/version probe changed source checkout")
	}
}
