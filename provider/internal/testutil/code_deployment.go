package testutil

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/code"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"
)

// CodeWorkspace is an installed-looking filesystem fixture, never a real CLI.
// Only the test-only code plugin's controlled runner can execute this package.
func CodeWorkspace(t testing.TB) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "installed workspace with spaces")
	for name, value := range map[string]string{
		"package.json":                     `{"name":"fixture","dependencies":{"convex":"1.52.0"}}`,
		"pnpm-lock.yaml":                   "lockfileVersion: '9.0'\nimporters:\n  .:\n    dependencies:\n      convex:\n        specifier: 1.52.0\n        version: 1.52.0\n",
		"convex/functions.ts":              "export const fixture = 1;\n",
		"convex.json":                      `{"functions":"convex"}`,
		"node_modules/convex/package.json": `{"name":"convex","version":"1.52.0","engines":{"node":">=22.0.0"},"bin":{"convex":"bin/main.js"}}`,
		"node_modules/convex/bin/main.js":  "// private controlled-runner fixture, never launched\n",
		".env.local":                       "CONVEX_DEPLOY_KEY=ambient-file-secret\n",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

type codeFixtureRunner struct{}

type CodeFixtureKey struct{}
type CodeFixtureKeyArgs struct {
	Name string `pulumi:"name"`
}
type CodeFixtureKeyState struct {
	CodeFixtureKeyArgs
	DeployKey string `pulumi:"deployKey" provider:"secret"`
}

func (key *CodeFixtureKey) Annotate(a infer.Annotator) { a.SetToken("testing", "CodeFixtureKey") }
func (*CodeFixtureKey) Create(_ context.Context, request infer.CreateRequest[CodeFixtureKeyArgs]) (infer.CreateResponse[CodeFixtureKeyState], error) {
	state := CodeFixtureKeyState{CodeFixtureKeyArgs: request.Inputs}
	if request.DryRun {
		return infer.CreateResponse[CodeFixtureKeyState]{Output: state}, nil
	}
	state.DeployKey = "prod:cloud|code-deploy-secret"
	return infer.CreateResponse[CodeFixtureKeyState]{ID: "fixture-key", Output: state}, nil
}
func (*CodeFixtureKey) WireDependencies(f infer.FieldSelector, _ *CodeFixtureKeyArgs, state *CodeFixtureKeyState) {
	f.OutputField(&state.DeployKey).AlwaysSecret()
}
func (*CodeFixtureKey) Delete(context.Context, infer.DeleteRequest[CodeFixtureKeyState]) (infer.DeleteResponse, error) {
	return infer.DeleteResponse{}, nil
}

func (codeFixtureRunner) Run(ctx context.Context, command code.Command) (code.Result, error) {
	if len(command.Arguments) == 1 && command.Arguments[0] == "--version" {
		return code.Result{Stdout: "v24.15.0\n"}, nil
	}
	file := ""
	preview := false
	for index, arg := range command.Arguments {
		if arg == "--env-file" && index+1 < len(command.Arguments) {
			file = command.Arguments[index+1]
		}
		if arg == "--dry-run" {
			preview = true
		}
	}
	if file == "" {
		return code.Result{}, errors.New("controlled runner requires explicit env file")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return code.Result{}, err
	}
	key := strings.TrimSuffix(strings.TrimPrefix(string(data), "CONVEX_DEPLOY_KEY="), "\n")
	for _, name := range []string{"convex/_generated/fixture.ts", ".cache/fixture"} {
		path := filepath.Join(command.Directory, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return code.Result{}, err
		}
		if err := os.WriteFile(path, []byte("isolated-generated-output"), 0o600); err != nil {
			return code.Result{}, err
		}
	}
	runtime := configuration.FromContext(ctx)
	if runtime == nil || runtime.Config().Endpoint == "" {
		return code.Result{}, errors.New("controlled runner requires selected fixture endpoint")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(runtime.Config().Endpoint, "/")+"/test-code/push", strings.NewReader("controlled snapshot"))
	if err != nil {
		return code.Result{}, err
	}
	request.Header.Set("Authorization", "Bearer "+key)
	if preview {
		request.Header.Set("X-Fixture-Dry-Run", "1")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return code.Result{Stderr: key}, &code.ExecutionError{Started: true}
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, response.Body)
	result := code.Result{Stdout: "controlled runner key " + key, Stderr: "controlled diagnostics " + key}
	if response.StatusCode != http.StatusOK {
		return result, &code.ExecutionError{Started: true}
	}
	return result, nil
}

func NewCodeProvider(extra ...infer.InferredResource) (p.Provider, error) {
	node, err := os.Executable()
	if err != nil {
		return p.Provider{}, err
	}
	runtime := configuration.New(os.Getenv)
	return runtime.Wrap(code.WithCodeReadInputs(infer.Provider(infer.Options{
		Config:    infer.Config(&configuration.Config{}),
		Resources: append([]infer.InferredResource{infer.Resource(code.WithRunner(codeFixtureRunner{}, node)), infer.Resource(&CodeFixtureKey{})}, extra...),
		ModuleMap: map[tokens.ModuleName]tokens.ModuleName{"configuration": "index", "code": "index", "resources": "index"},
	}))), nil
}
