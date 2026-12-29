// Package code supplies local, explicit workspace code-deployment prerequisites.
// Importing it never resolves a runtime, installs packages, or contacts Convex.
package code

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/blang/semver"
	"go.yaml.in/yaml/v4"
)

const BaselineCLIVersion = "1.52.0"

type Workspace struct {
	Root             string
	Application      string
	Lockfile         string
	PackageDirectory string
	Entrypoint       string
	CLIVersion       string
	NodeEngine       string
}

type packageManifest struct {
	Name            string            `json:"name"`
	Version         string            `json:"version"`
	Bin             json.RawMessage   `json:"bin"`
	Engines         map[string]string `json:"engines"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

type lockedDependency struct {
	Specifier string `yaml:"specifier"`
	Version   string `yaml:"version"`
}

type lockImporter struct {
	Dependencies    map[string]lockedDependency `yaml:"dependencies"`
	DevDependencies map[string]lockedDependency `yaml:"devDependencies"`
}

type pnpmLock struct {
	LockfileVersion string                  `yaml:"lockfileVersion"`
	Importers       map[string]lockImporter `yaml:"importers"`
}

// ResolveWorkspace uses Node-style ancestor node_modules lookup within a
// declared workspace. It never resolves a global CLI or runs a package manager.
// pnpm package links are followed only to inspect the installed package/bin.
func ResolveWorkspace(workingDirectory, workspaceRoot string) (Workspace, error) {
	app, err := canonicalDirectory(workingDirectory)
	if err != nil {
		return Workspace{}, errors.New("workingDirectory must name an existing installed application directory")
	}
	root := workspaceRoot
	if root == "" {
		for cursor := app; ; cursor = filepath.Dir(cursor) {
			if regularFile(filepath.Join(cursor, "pnpm-lock.yaml")) {
				root = cursor
				break
			}
			if filepath.Dir(cursor) == cursor {
				return Workspace{}, errors.New("no pnpm-lock.yaml found: declare workspaceRoot and install the application with its lockfile before code deployment")
			}
		}
	}
	root, err = canonicalDirectory(root)
	if err != nil || !within(root, app) {
		return Workspace{}, errors.New("workingDirectory must be inside the existing declared workspaceRoot")
	}
	lockfile := filepath.Join(root, "pnpm-lock.yaml")
	var application packageManifest
	if err := readJSON(filepath.Join(app, "package.json"), &application); err != nil {
		return Workspace{}, errors.New("application requires a readable package.json with an explicit convex dependency")
	}
	specifier, dev := application.Dependencies["convex"], false
	if specifier == "" {
		specifier, dev = application.DevDependencies["convex"], true
	}
	if specifier == "" {
		return Workspace{}, errors.New("application package.json must directly declare convex; global/transitive/latest CLI fallback and automatic installation are unsupported")
	}
	lockBytes, err := os.ReadFile(lockfile)
	if err != nil {
		return Workspace{}, errors.New("workspaceRoot requires its installed pnpm-lock.yaml; the provider never installs dependencies")
	}
	var lock pnpmLock
	if err := yaml.Unmarshal(lockBytes, &lock); err != nil || lock.LockfileVersion != "9.0" {
		return Workspace{}, errors.New("code deployment requires a readable pnpm v9-format workspace lockfile")
	}
	relative, err := filepath.Rel(root, app)
	if err != nil {
		return Workspace{}, errors.New("cannot identify the application lockfile importer")
	}
	importer, exists := lock.Importers[filepath.ToSlash(relative)]
	if !exists {
		return Workspace{}, errors.New("pnpm-lock.yaml has no importer for the declared application")
	}
	locked := importer.Dependencies["convex"]
	if dev {
		locked = importer.DevDependencies["convex"]
	}
	if locked.Specifier != specifier || locked.Version == "" {
		return Workspace{}, errors.New("application convex dependency does not match its pnpm lockfile; run a reviewed frozen install outside the provider")
	}
	var packageDirectory string
	for cursor := app; ; cursor = filepath.Dir(cursor) {
		candidate := filepath.Join(cursor, "node_modules", "convex")
		if regularFile(filepath.Join(candidate, "package.json")) {
			packageDirectory = candidate
			break
		}
		if cursor == root {
			return Workspace{}, errors.New("application-local convex package is not installed; no global/latest CLI or package-manager fallback is used")
		}
	}
	packageDirectory, err = canonicalDirectory(packageDirectory)
	if err != nil {
		return Workspace{}, errors.New("installed Convex package link cannot be resolved")
	}
	var installed packageManifest
	if err := readJSON(filepath.Join(packageDirectory, "package.json"), &installed); err != nil || installed.Name != "convex" {
		return Workspace{}, errors.New("resolved application package is not a readable convex installation")
	}
	lockedVersion, _, _ := strings.Cut(locked.Version, "(")
	if installed.Version != lockedVersion {
		return Workspace{}, errors.New("installed Convex version differs from the application lockfile; perform a reviewed frozen install before deployment")
	}
	if installed.Version != BaselineCLIVersion || installed.Engines["node"] != ">=22.0.0" {
		return Workspace{}, errors.New("unverified Convex CLI/runtime compatibility: only the inspected convex 1.52.0 Node >=22.0.0 baseline is eligible for compatibility validation; no automatic upgrade or downgrade")
	}
	var entry string
	if json.Unmarshal(installed.Bin, &entry) != nil {
		var bins map[string]string
		if err := json.Unmarshal(installed.Bin, &bins); err != nil {
			return Workspace{}, errors.New("installed convex package has no declared JavaScript CLI bin")
		}
		entry = bins["convex"]
	}
	if entry == "" || filepath.IsAbs(entry) {
		return Workspace{}, errors.New("installed convex package must declare a package-relative CLI bin")
	}
	entrypoint, err := realPath(filepath.Join(packageDirectory, filepath.FromSlash(entry)))
	if err != nil || !within(packageDirectory, entrypoint) || filepath.Ext(entrypoint) != ".js" || !regularFile(entrypoint) {
		return Workspace{}, errors.New("installed convex CLI bin must resolve to an existing JavaScript file inside its package")
	}
	return Workspace{Root: root, Application: app, Lockfile: lockfile, PackageDirectory: packageDirectory,
		Entrypoint: entrypoint, CLIVersion: installed.Version, NodeEngine: installed.Engines["node"]}, nil
}

func canonicalDirectory(value string) (string, error) {
	if value == "" {
		return "", errors.New("directory is required")
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	real, err := realPath(absolute)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() {
		return "", errors.New("not an existing directory")
	}
	return real, nil
}

func within(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func readJSON(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

type Command struct {
	Executable   string
	Arguments    []string
	Directory    string
	Environment  []string
	SecretValues []string
}

func (Command) String() string   { return "<redacted code execution command>" }
func (Command) GoString() string { return "<redacted code execution command>" }

type Result struct {
	Stdout string
	Stderr string
}

type Runner interface {
	Run(context.Context, Command) (Result, error)
}

type Runtime struct {
	NodeExecutable string
	NodeVersion    string
}

// ProbeRuntime invokes only node --version, never the application CLI.
// The injected runner is also the seam for cancellation/redacted execution.
func ProbeRuntime(ctx context.Context, node string, workspace Workspace, runner Runner) (Runtime, error) {
	if runner == nil {
		return Runtime{}, errors.New("code deployment requires a configured local process runner")
	}
	if node == "" {
		resolved, err := exec.LookPath("node")
		if err != nil {
			return Runtime{}, errors.New("code deployment requires Node.js >=22 on the provider host; management-only resources do not require Node")
		}
		node = resolved
	}
	if !filepath.IsAbs(node) {
		return Runtime{}, errors.New("node runtime must resolve to an absolute executable path, not a shell command")
	}
	result, err := runner.Run(ctx, Command{Executable: node, Arguments: []string{"--version"}, Directory: workspace.Application})
	if err != nil {
		return Runtime{}, errors.New("cannot run the provider host Node version preflight; no Convex CLI was launched")
	}
	version := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(result.Stdout), "v"))
	parsed, err := semver.Parse(version)
	requirement, rangeErr := semver.ParseRange(workspace.NodeEngine)
	if err != nil || rangeErr != nil || len(parsed.Pre) != 0 || !requirement(parsed) || parsed.Major < 22 {
		return Runtime{}, errors.New("provider host Node version does not satisfy the installed/tested Convex CLI runtime baseline (stable Node >=22)")
	}
	return Runtime{NodeExecutable: node, NodeVersion: version}, nil
}
