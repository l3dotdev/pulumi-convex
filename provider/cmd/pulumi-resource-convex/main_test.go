package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource/plugin"
	pulumirpc "github.com/pulumi/pulumi/sdk/v3/proto/go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Run the real plugin server in a subprocess so flag parsing and stdout's port
// handshake are tested without changing the parent test process.
func TestPluginProcess(t *testing.T) {
	if os.Getenv("PULUMI_CONVEX_TEST_PLUGIN") != "1" {
		return
	}

	os.Args = []string{os.Args[0]}
	if err := run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	os.Exit(0)
}

func TestPluginInfo(t *testing.T) {
	t.Parallel()

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestPluginProcess$")
	cmd.Env = append(os.Environ(), "PULUMI_CONVEX_TEST_PLUGIN=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		_ = cmd.Wait()
	}()

	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() {
		// Wait before reading stderr; the command's copy goroutine owns it.
		cancel()
		_ = cmd.Wait()
		t.Fatalf("plugin did not announce a port: %v; %s", scanner.Err(), stderr.String())
	}
	port := strings.TrimSpace(scanner.Text())
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		t.Fatalf("invalid plugin handshake port %q", port)
	}
	connection, err := grpc.NewClient(
		net.JoinHostPort("127.0.0.1", port),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = connection.Close() }()

	client := pulumirpc.NewResourceProviderClient(connection)
	info, err := client.GetPluginInfo(ctx, &emptypb.Empty{})
	if err != nil {
		t.Fatalf("GetPluginInfo: %v", err)
	}
	if info.GetVersion() != version.Version {
		t.Fatalf("plugin version = %q, want %q", info.GetVersion(), version.Version)
	}
	schema, err := client.GetSchema(ctx, &pulumirpc.GetSchemaRequest{})
	if err != nil {
		t.Fatalf("GetSchema: %v", err)
	}
	var publicSchema struct {
		Resources map[string]json.RawMessage `json:"resources"`
		Provider  struct {
			InputProperties map[string]struct {
				Secret bool `json:"secret"`
			} `json:"inputProperties"`
		} `json:"provider"`
	}
	if err := json.Unmarshal([]byte(schema.GetSchema()), &publicSchema); err != nil ||
		publicSchema.Resources["convex:index:Project"] == nil ||
		!publicSchema.Provider.InputProperties["accessToken"].Secret {
		t.Fatalf("GetSchema lost public tokens or secret annotations: %v", err)
	}

	const token = "grpc-config-secret-sentinel"
	marshal := plugin.MarshalOptions{KeepSecrets: true, KeepUnknowns: true}
	inputs, err := plugin.MarshalProperties(resource.PropertyMap{
		"accessToken": resource.NewStringProperty(token),
		"endpoint":    resource.NewStringProperty("https://fixture.invalid/v1"),
	}, marshal)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := client.CheckConfig(ctx, &pulumirpc.CheckRequest{News: inputs})
	if err != nil || len(checked.GetFailures()) != 0 {
		t.Fatalf("CheckConfig failed: %v", err)
	}
	properties, err := plugin.UnmarshalProperties(checked.GetInputs(), marshal)
	if err != nil || !properties["accessToken"].IsSecret() {
		t.Fatalf("CheckConfig lost token secrecy: %v", err)
	}
	diff, err := client.DiffConfig(ctx, &pulumirpc.DiffRequest{Olds: checked.GetInputs(), News: checked.GetInputs()})
	if err != nil || diff.GetChanges() != pulumirpc.DiffResponse_DIFF_NONE {
		t.Fatalf("DiffConfig did not converge: %v", err)
	}
	if _, err := client.Configure(ctx, &pulumirpc.ConfigureRequest{Args: checked.GetInputs(), AcceptSecrets: true}); err != nil {
		t.Fatalf("Configure attempted discovery or rejected valid inputs: %v", err)
	}
	unknown, err := plugin.MarshalProperties(resource.PropertyMap{
		"accessToken": resource.NewComputedProperty(resource.Computed{Element: resource.NewStringProperty("")}),
		"endpoint":    resource.NewStringProperty("https://fixture.invalid/v1"),
	}, marshal)
	if err != nil {
		t.Fatal(err)
	}
	checked, err = client.CheckConfig(ctx, &pulumirpc.CheckRequest{News: unknown})
	if err != nil || len(checked.GetFailures()) != 0 {
		t.Fatalf("unknown CheckConfig failed: %v", err)
	}
	properties, err = plugin.UnmarshalProperties(checked.GetInputs(), marshal)
	if err != nil || !properties["accessToken"].IsSecret() || !properties["accessToken"].SecretValue().Element.IsComputed() {
		t.Fatalf("CheckConfig did not preserve a secret unknown: %v", err)
	}
	cancel()
	_ = cmd.Wait()
	if strings.Contains(stderr.String(), token) {
		t.Fatal("provider subprocess exposed a configured secret")
	}
}
