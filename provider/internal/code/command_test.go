package code

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCommandAlwaysSuppressesIntegrationWithoutArbitraryFlagsOrSecretArguments(t *testing.T) {
	workspace, settings := captureFixture(t)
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
	runtime := Runtime{NodeExecutable: filepath.Join(stage.Root, "runtime with spaces", "node")}
	environment, err := ChildEnvironment(stage, runtime, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if err := stage.WithCredential("prod:cloud|secret-sentinel", func(file string) error {
		for _, dryRun := range []bool{false, true} {
			settings.AuditMessage = "reviewed deployment"
			command, err := BuildCommand(workspace, stage, runtime, settings, ExecutionPolicy{DryRun: dryRun}, file, environment)
			if err != nil || command.Executable != runtime.NodeExecutable || command.Directory != stage.Application {
				t.Fatal("code command escaped isolated argument-array execution")
			}
			expected := []string{stage.Entrypoint, "deploy", "--env-file", file, "--skip-workos-check", "--typecheck", "enable", "--codegen", "enable", "--message", "reviewed deployment"}
			if dryRun {
				expected = append(expected, "--dry-run")
			}
			if !slices.Equal(command.Arguments, expected) || strings.Contains(strings.Join(command.Arguments, " "), "secret-sentinel") {
				t.Fatal("integration suppression, preview flags or secret arguments changed")
			}
			for _, forbidden := range []string{"--yes", "--admin-key", "--url", "--cmd", "--preview-run", "--preview-create", "--preview-name", "--skip-large-indexes-check"} {
				if slices.Contains(command.Arguments, forbidden) {
					t.Fatal("command bypassed target/confirmation safeguards or exposed arbitrary hooks")
				}
			}
		}
		settings.Codegen = false
		settings.AllowDeletingLargeIndexes, settings.AllowUnstagingSchema = true, true
		acknowledged, err := BuildCommand(workspace, stage, runtime, settings, ExecutionPolicy{}, file, environment)
		if err != nil || !slices.Contains(acknowledged.Arguments, "--allow-deleting-large-indexes") || !slices.Contains(acknowledged.Arguments, "--allow-unstaging-schema") || slices.Contains(acknowledged.Arguments, "--skip-large-indexes-check") {
			t.Fatal("narrow acknowledgments became blanket confirmation bypass")
		}
		for _, version := range []string{"", "1.51.0", "1.53.0"} {
			unverified := workspace
			unverified.CLIVersion = version
			if _, err := BuildCommand(unverified, stage, runtime, settings, ExecutionPolicy{}, file, environment); err == nil {
				t.Fatal("unverified CLI received undocumented integration suppression")
			}
		}
		settings.Typecheck = "try"
		if _, err := BuildCommand(workspace, stage, runtime, settings, ExecutionPolicy{}, file, environment); err == nil {
			t.Fatal("unverified typecheck fallback accepted")
		}
		settings.Typecheck, settings.AuditMessage = "enable", "bad\nmessage"
		if _, err := BuildCommand(workspace, stage, runtime, settings, ExecutionPolicy{}, file, environment); err == nil {
			t.Fatal("multiline audit payload accepted")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildCommand(workspace, stage, runtime, settings, ExecutionPolicy{}, "missing", environment); err == nil {
		t.Fatal("missing private credential used ambient fallback")
	}
	if _, err := BuildCommand(workspace, nil, runtime, settings, ExecutionPolicy{}, "missing", environment); err == nil {
		t.Fatal("missing stage accepted")
	}
}
