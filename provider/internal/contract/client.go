package contract

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"go.yaml.in/yaml/v4"
)

// GenerateClient uses the module-pinned tool, without changing the module or
// downloading a specification. Dependencies must already be available locally.
func GenerateClient(ctx context.Context, providerDirectory, output string) error {
	// The config's output overrides -o in this generator version. Override it
	// in a private config instead, so a check cannot rewrite the source tree.
	configBytes, err := os.ReadFile(filepath.Join(providerDirectory, "api", "oapi-codegen.yaml"))
	if err != nil {
		return err
	}
	var config map[string]any
	if err := yaml.Unmarshal(configBytes, &config); err != nil {
		return err
	}
	config["output"] = output
	configBytes, err = yaml.Marshal(config)
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp("", "pulumi-convex-codegen-*.yaml")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temporary.Name()) }()
	if _, err := temporary.Write(configBytes); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	goBinary := os.Getenv("GO_BINARY")
	if goBinary == "" {
		goBinary, err = exec.LookPath("go")
		if err != nil && runtime.GOOS != "windows" {
			return err
		}
		if runtime.GOOS == "windows" {
			if err != nil {
				programFiles := os.Getenv("ProgramFiles")
				if programFiles == "" {
					programFiles = `C:\Program Files`
				}
				goBinary = filepath.Join(programFiles, "Go", "bin", "go.exe")
			}
		}
	}
	command := exec.CommandContext(ctx, goBinary, "tool", "oapi-codegen",
		"--config", temporary.Name(),
		"api/management-openapi.normalized.json")
	command.Dir = providerDirectory
	command.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off")
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("generate pinned client: %w\n%s", err, output)
	}
	return nil
}

// CheckClient regenerates into an owned temporary directory, never the checkout.
func CheckClient(ctx context.Context, providerDirectory string) error {
	directory, err := os.MkdirTemp("", "pulumi-convex-client-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(directory) }()
	output := filepath.Join(directory, "client.gen.go")
	if err := GenerateClient(ctx, providerDirectory, output); err != nil {
		return err
	}
	actual, err := os.ReadFile(output)
	if err != nil {
		return err
	}
	expected, err := os.ReadFile(filepath.Join(providerDirectory, "internal", "api", "client.gen.go"))
	if err != nil {
		return err
	}
	if !bytes.Equal(expected, actual) {
		return errors.New("generated HTTP client is stale; run go generate ./... from provider/")
	}
	return nil
}
