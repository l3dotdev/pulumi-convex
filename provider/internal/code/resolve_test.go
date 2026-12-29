package code

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, path, value string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
}

func installedWorkspace(t *testing.T) (string, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "workspace with spaces")
	app := filepath.Join(root, "apps", "backend")
	writeFixture(t, filepath.Join(app, "package.json"), `{"name":"backend","dependencies":{"convex":"1.52.0"}}`)
	writeFixture(t, filepath.Join(root, "pnpm-lock.yaml"), "lockfileVersion: '9.0'\nimporters:\n  apps/backend:\n    dependencies:\n      convex:\n        specifier: 1.52.0\n        version: 1.52.0\n")
	writeFixture(t, filepath.Join(app, "node_modules", "convex", "package.json"), `{"name":"convex","version":"1.52.0","engines":{"node":">=22.0.0"},"bin":{"convex":"bin/main.js"}}`)
	writeFixture(t, filepath.Join(app, "node_modules", "convex", "bin", "main.js"), "// fixture; never executed\n")
	// Match the resolver's physical-path contract instead of assuming t.TempDir
	// never uses a /var alias or a Windows 8.3 short name.
	canonical, err := realPath(root)
	if err != nil {
		t.Fatal(err)
	}
	return canonical, filepath.Join(canonical, "apps", "backend")
}

func TestResolveApplicationLocalLockedCLIWithoutSubprocessOrInstallation(t *testing.T) {
	root, app := installedWorkspace(t)
	resolved, err := ResolveWorkspace(app, "")
	if err != nil || resolved.Root != root || resolved.Application != app || resolved.CLIVersion != BaselineCLIVersion ||
		resolved.Entrypoint != filepath.Join(app, "node_modules", "convex", "bin", "main.js") {
		t.Fatalf("installed workspace resolution: %v", err)
	}
	// Ancestor package resolution mirrors Node and respects hoisted pnpm layouts.
	if err := os.Rename(filepath.Join(app, "node_modules"), filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}
	resolved, err = ResolveWorkspace(app, root)
	if err != nil || !within(filepath.Join(root, "node_modules"), resolved.Entrypoint) {
		t.Fatal("application did not resolve installed ancestor package")
	}
	// Dev dependencies are valid when installed and match the same importer.
	writeFixture(t, filepath.Join(app, "package.json"), `{"devDependencies":{"convex":"1.52.0"}}`)
	writeFixture(t, filepath.Join(root, "pnpm-lock.yaml"), "lockfileVersion: 9.0\nimporters:\n  apps/backend:\n    devDependencies:\n      convex:\n        specifier: 1.52.0\n        version: 1.52.0(peer@1.0.0)\n")
	if _, err := ResolveWorkspace(app, root); err != nil {
		t.Fatalf("installed locked dev CLI rejected: %v", err)
	}
}

func TestResolveRejectsMissingUninstalledUnverifiedAndEscapingCLI(t *testing.T) {
	for _, mode := range []string{"missing-app", "outside-root", "no-manifest", "transitive-only", "no-lock", "bad-lock", "missing-importer", "specifier-mismatch", "uninstalled", "bad-package", "version-mismatch", "unverified-cli", "unverified-engine", "missing-bin", "escaping-bin", "non-js-bin", "bad-bin-type"} {
		t.Run(mode, func(t *testing.T) {
			root, app := installedWorkspace(t)
			manifest := filepath.Join(app, "node_modules", "convex", "package.json")
			switch mode {
			case "missing-app":
				app = filepath.Join(root, "absent")
			case "outside-root":
				root = filepath.Join(root, "apps", "backend", "node_modules")
			case "no-manifest":
				writeFixture(t, filepath.Join(app, "package.json"), "not-json")
			case "transitive-only":
				writeFixture(t, filepath.Join(app, "package.json"), "{}")
			case "no-lock":
				if err := os.Remove(filepath.Join(root, "pnpm-lock.yaml")); err != nil {
					t.Fatal(err)
				}
			case "bad-lock":
				writeFixture(t, filepath.Join(root, "pnpm-lock.yaml"), "invalid: [")
			case "missing-importer":
				writeFixture(t, filepath.Join(root, "pnpm-lock.yaml"), "lockfileVersion: '9.0'\nimporters: {}\n")
			case "specifier-mismatch":
				writeFixture(t, filepath.Join(app, "package.json"), `{"dependencies":{"convex":"latest"}}`)
			case "uninstalled":
				if err := os.Rename(filepath.Join(app, "node_modules", "convex"), filepath.Join(app, "not-installed")); err != nil {
					t.Fatal(err)
				}
			case "bad-package":
				writeFixture(t, manifest, `{"name":"not-convex"}`)
			case "version-mismatch":
				writeFixture(t, manifest, `{"name":"convex","version":"1.53.0"}`)
			case "unverified-cli":
				writeFixture(t, manifest, `{"name":"convex","version":"1.53.0","engines":{"node":">=22.0.0"},"bin":"bin/main.js"}`)
				writeFixture(t, filepath.Join(app, "package.json"), `{"dependencies":{"convex":"1.53.0"}}`)
				writeFixture(t, filepath.Join(root, "pnpm-lock.yaml"), "lockfileVersion: '9.0'\nimporters:\n  apps/backend:\n    dependencies:\n      convex:\n        specifier: 1.53.0\n        version: 1.53.0\n")
			case "unverified-engine":
				writeFixture(t, manifest, `{"name":"convex","version":"1.52.0","engines":{"node":">=20.0.0"},"bin":"bin/main.js"}`)
			case "missing-bin":
				writeFixture(t, manifest, `{"name":"convex","version":"1.52.0","engines":{"node":">=22.0.0"}}`)
			case "escaping-bin":
				writeFixture(t, manifest, `{"name":"convex","version":"1.52.0","engines":{"node":">=22.0.0"},"bin":"../outside.js"}`)
			case "non-js-bin":
				writeFixture(t, manifest, `{"name":"convex","version":"1.52.0","engines":{"node":">=22.0.0"},"bin":"bin/main.cmd"}`)
			case "bad-bin-type":
				writeFixture(t, manifest, `{"name":"convex","version":"1.52.0","engines":{"node":">=22.0.0"},"bin":42}`)
			}
			if _, err := ResolveWorkspace(app, root); err == nil {
				t.Fatal("unsafe/uninstalled/unverified CLI prerequisite accepted")
			}
		})
	}
	if _, err := ResolveWorkspace(t.TempDir(), ""); err == nil {
		t.Fatal("missing lockfile auto-installed packages")
	}
	if _, err := ResolveWorkspace("", ""); err == nil {
		t.Fatal("missing application accepted")
	}
}

func TestResolvePnpmLinkedPackageAndDeclaredBinBoundary(t *testing.T) {
	root, app := installedWorkspace(t)
	virtual := filepath.Join(root, "node_modules", ".pnpm", "convex@1.52.0", "node_modules", "convex")
	if err := os.MkdirAll(filepath.Dir(virtual), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(app, "node_modules", "convex")
	if err := os.Rename(link, virtual); err != nil {
		t.Fatal(err)
	}
	linkDirectory(t, virtual, link)
	resolved, err := ResolveWorkspace(app, root)
	if err != nil || resolved.PackageDirectory != virtual {
		t.Fatalf("pnpm package link not resolved: %v; actual=%q expected=%q", err, resolved.PackageDirectory, virtual)
	}
	writeFixture(t, filepath.Join(virtual, "package.json"), `{"name":"convex","version":"1.52.0","engines":{"node":">=22.0.0"},"bin":"bin/main.js"}`)
	if _, err := ResolveWorkspace(app, root); err != nil {
		t.Fatal("declared string bin rejected")
	}
	escaped := filepath.Join(root, "outside-bin")
	if err := os.Rename(filepath.Join(virtual, "bin"), escaped); err != nil {
		t.Fatal(err)
	}
	linkDirectory(t, escaped, filepath.Join(virtual, "bin"))
	if _, err := ResolveWorkspace(app, root); err == nil {
		t.Fatal("CLI bin symlink escaped the resolved package")
	}
}

func linkDirectory(t *testing.T, target, link string) {
	t.Helper()
	if err := createDirectoryLink(target, link); err != nil {
		t.Fatalf("cannot create native pnpm-style fixture link: %v", err)
	}
}

type runnerFunc func(context.Context, Command) (Result, error)

func (run runnerFunc) Run(ctx context.Context, command Command) (Result, error) {
	return run(ctx, command)
}

func TestNodePreflightUsesArgumentArraysAndRejectsUnsafeRuntime(t *testing.T) {
	root, app := installedWorkspace(t)
	workspace, err := ResolveWorkspace(app, root)
	if err != nil {
		t.Fatal(err)
	}
	node := filepath.Join(root, "runtime with spaces", "node")
	for _, output := range []string{"v22.0.0\n", "v24.15.0\n", "v20.0.0\n", "v22.0.0-rc.1\n", "invalid\n"} {
		calls := 0
		runner := runnerFunc(func(_ context.Context, command Command) (Result, error) {
			calls++
			if command.Executable != node || len(command.Arguments) != 1 || command.Arguments[0] != "--version" ||
				command.Directory != app || len(command.Environment) != 0 {
				t.Fatal("runtime probe used a shell, CLI, install or ambient deployment arguments")
			}
			return Result{Stdout: output}, nil
		})
		runtime, err := ProbeRuntime(t.Context(), node, workspace, runner)
		valid := strings.HasPrefix(output, "v22.0.0\n") || strings.HasPrefix(output, "v24.15.0\n")
		if (err == nil) != valid || calls != 1 {
			t.Fatal("Node runtime baseline changed")
		}
		if valid && (runtime.NodeExecutable != node || runtime.NodeVersion == "") {
			t.Fatal("runtime metadata lost")
		}
	}
	if _, err := ProbeRuntime(t.Context(), node, workspace, nil); err == nil {
		t.Fatal("missing runner accepted")
	}
	if _, err := ProbeRuntime(t.Context(), "node --bad", workspace, runnerFunc(func(context.Context, Command) (Result, error) {
		t.Fatal("relative command executed")
		return Result{}, nil
	})); err == nil {
		t.Fatal("relative shell command accepted")
	}
	if _, err := ProbeRuntime(t.Context(), node, workspace, runnerFunc(func(context.Context, Command) (Result, error) { return Result{}, errors.New("secret-sentinel") })); err == nil || strings.Contains(err.Error(), "secret-sentinel") {
		t.Fatal("runtime probe exposed raw subprocess failure")
	}
}
