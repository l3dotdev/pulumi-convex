package code

import (
	"errors"
	"path/filepath"
	"strings"
)

type ExecutionPolicy struct {
	DryRun bool
}

// BuildCommand exposes no arbitrary CLI flags, hooks, shell or target overrides.
// The hidden AuthKit suppression flag is allowed only for the pinned version
// covered by the installed real-preflight compatibility fixture.
func BuildCommand(workspace Workspace, stage *Staging, runtime Runtime, settings ReleaseSettings, policy ExecutionPolicy, credentialFile string, environment []string) (Command, error) {
	if workspace.CLIVersion != BaselineCLIVersion || workspace.NodeEngine != ">=22.0.0" {
		return Command{}, errors.New("unverified CLI integration suppression: only convex 1.52.0 has the required pinned preflight compatibility evidence")
	}
	if stage == nil || stage.Root == "" || runtime.NodeExecutable == "" || !filepath.IsAbs(runtime.NodeExecutable) || !regularFile(stage.Entrypoint) || !within(stage.Root, stage.Entrypoint) || !within(stage.Root, stage.Application) {
		return Command{}, errors.New("code execution requires an isolated installed workspace and resolved Node runtime")
	}
	realCredential, err := realPath(credentialFile)
	if err != nil || !within(stage.Root, realCredential) || !regularFile(realCredential) {
		return Command{}, errors.New("code execution credential must be the private staged env file; no argument/environment authentication fallback")
	}
	if settings.Typecheck != "enable" && settings.Typecheck != "disable" {
		return Command{}, errors.New("unverified typecheck setting")
	}
	if len(settings.AuditMessage) > 1024 || strings.ContainsAny(settings.AuditMessage, "\r\n\x00") {
		return Command{}, errors.New("audit message must be a non-secret single-line label of at most 1024 bytes")
	}
	args := []string{stage.Entrypoint, "deploy", "--env-file", credentialFile, "--skip-workos-check", "--typecheck", settings.Typecheck, "--codegen"}
	if settings.Codegen {
		args = append(args, "enable")
	} else {
		args = append(args, "disable")
	}
	if settings.AuditMessage != "" {
		args = append(args, "--message", settings.AuditMessage)
	}
	if policy.DryRun {
		args = append(args, "--dry-run")
	}
	if settings.AllowDeletingLargeIndexes {
		args = append(args, "--allow-deleting-large-indexes")
	}
	if settings.AllowUnstagingSchema {
		args = append(args, "--allow-unstaging-schema")
	}
	return Command{Executable: runtime.NodeExecutable, Arguments: args, Directory: stage.Application, Environment: append([]string{}, environment...)}, nil
}
