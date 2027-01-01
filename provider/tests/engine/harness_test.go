//go:build engine

package engine

import (
	"bytes"
	"context"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/blang/semver"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/pulumi/pulumi/sdk/v3/go/auto"
	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"
	"github.com/pulumi/pulumi/sdk/v3/go/common/workspace"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type localCommand struct {
	binary  string
	version semver.Version
}

func (c localCommand) Version() semver.Version { return c.version }

func (c localCommand) Run(ctx context.Context, workdir string, stdin io.Reader,
	stdout, stderr []io.Writer, environment []string, args ...string,
) (string, string, int, error) {
	command := exec.CommandContext(ctx, c.binary, args...)
	command.Dir, command.Stdin = workdir, stdin
	command.Env = append(os.Environ(), environment...)
	var out, diagnostic bytes.Buffer
	command.Stdout = io.MultiWriter(append([]io.Writer{&out}, stdout...)...)
	command.Stderr = io.MultiWriter(append([]io.Writer{&diagnostic}, stderr...)...)
	err := command.Run()
	code := 0
	if err != nil {
		code = -1
		if command.ProcessState != nil {
			code = command.ProcessState.ExitCode()
		}
	}
	return out.String(), diagnostic.String(), code, err
}

func installedPulumi(t *testing.T) localCommand {
	t.Helper()
	binary := os.Getenv("PULUMI_BINARY")
	if binary == "" {
		binary = "pulumi"
	}
	command := exec.CommandContext(t.Context(), binary, "version")
	command.Env = append(os.Environ(), "PULUMI_SKIP_UPDATE_CHECK=true")
	data, err := command.Output()
	if err != nil {
		t.Fatalf("engine tests require an installed Pulumi CLI, never an implicit download: %v", err)
	}
	current, err := semver.Parse(strings.TrimPrefix(strings.TrimSpace(string(data)), "v"))
	if err != nil || current.Major != 3 || current.LT(semver.MustParse("3.272.0")) {
		t.Fatalf("engine fixtures require Pulumi CLI >=3.272.0 within major 3: %v", err)
	}
	return localCommand{binary: binary, version: current}
}

func installedGo(t *testing.T) string {
	t.Helper()
	if binary := os.Getenv("GO_BINARY"); binary != "" {
		return binary
	}
	if binary, err := exec.LookPath("go"); err == nil {
		return binary
	}
	if runtime.GOOS == "windows" {
		programFiles := os.Getenv("ProgramFiles")
		if programFiles == "" {
			programFiles = `C:\Program Files`
		}
		return filepath.Join(programFiles, "Go", "bin", "go.exe")
	}
	t.Fatal("engine test plugin build requires Go")
	return ""
}

func fileBackend(directory string) string {
	path := filepath.ToSlash(directory)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

type harness struct {
	stack           auto.Stack
	pluginDirectory string
	root            string
}

func newHarness(t *testing.T, fixture *testutil.API, program pulumi.RunFunc) *harness {
	t.Helper()
	return newHarnessWithPlugin(t, fixture, program, "./cmd/pulumi-resource-convex")
}

func newHarnessWithPlugin(t *testing.T, fixture *testutil.API, program pulumi.RunFunc, pluginPackage string) *harness {
	t.Helper()
	command := installedPulumi(t)
	root := t.TempDir()
	home, workdir := filepath.Join(root, "private pulumi home"), filepath.Join(root, "workspace with spaces")
	backendDir := filepath.Join(root, "local backend")
	pluginDir := filepath.Join(home, "plugins", "resource-convex-v"+version.Version)
	for _, directory := range []string{pluginDir, workdir, backendDir} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	executable := "pulumi-resource-convex"
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	build := exec.CommandContext(ctx, installedGo(t), "build", "-mod=readonly", "-o", filepath.Join(pluginDir, executable), pluginPackage)
	build.Dir = filepath.Join("..", "..")
	build.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fixture plugin: %v\n%s", err, output)
	}
	backend := fileBackend(backendDir)
	proxy := strings.TrimSuffix(fixture.URL(), "/v1")
	environment := map[string]string{
		"PULUMI_HOME": home, "PULUMI_BACKEND_URL": backend,
		"PULUMI_CONFIG_PASSPHRASE": "local-fixture-passphrase", "PULUMI_CONFIG_PASSPHRASE_FILE": "",
		"PULUMI_SKIP_UPDATE_CHECK": "true", "PULUMI_DISABLE_AUTOMATIC_PLUGIN_ACQUISITION": "true",
		"PULUMI_HIDE_NOTIFICATIONS":     "true",
		"PULUMI_IGNORE_AMBIENT_PLUGINS": "true", "PULUMI_ACCESS_TOKEN": "",
		"HTTP_PROXY": proxy, "HTTPS_PROXY": proxy, "ALL_PROXY": proxy,
		"http_proxy": proxy, "https_proxy": proxy, "all_proxy": proxy,
		"NO_PROXY": "127.0.0.1,localhost,::1", "no_proxy": "127.0.0.1,localhost,::1",
	}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "CONVEX_") {
			environment[key] = ""
		}
	}
	ws, err := auto.NewLocalWorkspace(t.Context(),
		auto.WorkDir(workdir), auto.PulumiHome(home), auto.Pulumi(command), auto.Program(program),
		auto.EnvVars(environment), auto.Project(workspace.Project{
			Name:    tokens.PackageName("convex-engine-fixture"),
			Runtime: workspace.NewProjectRuntimeInfo("go", nil),
			Backend: &workspace.ProjectBackend{URL: backend},
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	stack, err := auto.NewStack(t.Context(), "fixture", ws)
	if err != nil {
		t.Fatal(err)
	}
	harness := &harness{stack: stack, pluginDirectory: pluginDir, root: root}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if _, err := harness.stack.Destroy(ctx); err != nil {
			t.Errorf("cleanup local fixture stack: %v", err)
			return
		}
		if err := ws.RemoveStack(ctx, "fixture"); err != nil {
			t.Errorf("remove local fixture stack: %v", err)
		}
	})
	return harness
}

type fixtureProvider struct{ pulumi.ProviderResourceState }
type fixtureProject struct{ pulumi.CustomResourceState }

func projectProgram(endpoint, name string) pulumi.RunFunc {
	return projectProgramWithInputs(endpoint, pulumi.Map{"name": pulumi.String(name)})
}

func projectProgramWithInputs(endpoint string, inputs pulumi.Map, options ...pulumi.ResourceOption) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "fixture-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"),
			"endpoint":    pulumi.String(endpoint), "teamId": pulumi.String("1"),
			"insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(0),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		var project fixtureProject
		resourceOptions := append([]pulumi.ResourceOption{pulumi.Provider(&provider), pulumi.Version(version.Version)}, options...)
		if err := ctx.RegisterResource("convex:index:Project", "fixture-project", inputs, &project, resourceOptions...); err != nil {
			return err
		}
		ctx.Export("projectId", project.ID())
		return nil
	}
}

func assertNoSecret(t *testing.T, output ...string) {
	t.Helper()
	for _, text := range output {
		if strings.Contains(text, "engine-fixture-token") {
			t.Fatal("engine diagnostics exposed a configured secret")
		}
	}
}

var _ auto.PulumiCommand = localCommand{}
