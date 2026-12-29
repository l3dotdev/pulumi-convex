//go:build acceptance

package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/acceptance"
	"github.com/l3dev/pulumi-convex/provider/internal/code"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestCodeDeploymentAcceptance(t *testing.T) {
	if os.Getenv("CONVEX_ACCEPTANCE_CODE") != "1" {
		t.Skip("NOT RUN: code acceptance is not separately authorized with CONVEX_ACCEPTANCE_CODE=1")
	}
	// This case creates/revokes a run-owned deployment key as well as backend
	// infrastructure, so it requires the stronger credential gates/account.
	run := acceptance.Require(t, acceptance.Credentials)
	server := configurationAcceptanceServer(t, run)
	backend := createConfigurationAcceptanceDeployment(t, run, server)
	name, err := run.Name("code-key")
	if err != nil {
		t.Fatal(err)
	}
	keyURN := resource.URN("urn:pulumi:acceptance::run-owned::convex:index:DeployKey::" + name)
	keyInputs, err := server.Check(p.CheckRequest{Urn: keyURN, Inputs: property.NewMap(map[string]property.Value{
		"deploymentName": property.New(backend), "name": property.New(name),
		"allowedActions": property.New([]property.Value{property.New("deployment:deploy"), property.New("deployment:env:view")}),
	})})
	if err != nil || len(keyInputs.Failures) != 0 {
		t.Fatal("code acceptance key inputs rejected")
	}
	key, createErr := server.Create(p.CreateRequest{Urn: keyURN, Properties: keyInputs.Inputs})
	var secret *string
	if value := key.Properties.Get("deployKey"); value.IsString() {
		text := value.AsString()
		secret = &text
	}
	if key.ID != "" {
		if err := run.TrackCredential(acceptance.Object{Kind: acceptance.DeployKeyKind, ID: key.ID, Name: name, TeamID: run.TeamID()}, secret); err != nil {
			t.Fatal(err)
		}
	}
	if createErr != nil {
		t.Fatal(createErr)
	}
	if secret == nil {
		t.Fatal("run-owned code deployment key has no usable secret")
	}
	app, err := filepath.Abs(filepath.Join("..", "..", "..", "examples", "code-workspace"))
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := code.ResolveWorkspace(app, "")
	if err != nil {
		t.Fatal(err)
	}
	settings := code.ReleaseSettings{DeploymentName: backend, Typecheck: "enable", Codegen: true}
	original, err := code.Capture(workspace, code.Sources{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	source, err := code.StageContext(run.Context(), workspace, code.Sources{}, settings, original.ReleaseFingerprint, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := source.Close(); err != nil {
			t.Error(err)
		}
	}()
	// Only this owned source copy is edited. AuthKit configuration is a canary;
	// the deployed function never needs provisioned integration credentials.
	if err := os.WriteFile(filepath.Join(source.Application, "convex.json"), []byte(`{"functions":"convex/","authKit":{"dev":{},"preview":{},"prod":{"environmentType":"production"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(source.Application, "convex", "functions.ts")
	writeVersion := func(value string) {
		t.Helper()
		program := "import { queryGeneric } from 'convex/server';\nimport { v } from 'convex/values';\nexport const version = queryGeneric({args:{},returns:v.string(),handler:async()=>" + `"` + value + `"` + "});\n"
		if err := os.WriteFile(file, []byte(program), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeVersion("acceptance-one")
	urn := resource.URN("urn:pulumi:acceptance::run-owned::convex:index:CodeDeployment::release")
	raw := property.NewMap(map[string]property.Value{
		"deploymentName": property.New(backend), "deployKey": property.New(*secret).WithSecret(true),
		"workingDirectory": property.New(source.Application), "workspaceRoot": property.New(source.Root),
	})
	checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: raw})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatal("code acceptance source rejected")
	}
	created, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs})
	if err != nil {
		t.Fatal(err)
	} // Never replay an ambiguous push automatically.
	target := created.Properties.Get("deploymentUrl").AsString()
	if value, err := acceptanceBackendQuery(run.Context(), target, "functions:version", ""); err != nil || string(value) != `"acceptance-one"` {
		t.Fatal("initial code acceptance function behavior not confirmed")
	}
	before, err := code.Capture(code.Workspace{Root: source.Root, Application: source.Application, CLIVersion: "1.52.0"}, code.Sources{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	writeVersion("acceptance-two")
	changed, err := server.Check(p.CheckRequest{Urn: urn, Inputs: raw})
	if err != nil || len(changed.Failures) != 0 {
		t.Fatal("changed code acceptance inputs rejected")
	}
	if os.Getenv("CONVEX_ACCEPTANCE_CODE_DRY_RUN") == "1" {
		environmentBefore, err := acceptanceBackendEnvironment(run.Context(), target, *secret)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now().Add(-time.Second).UnixMilli()
		preview := changed.Inputs.Set("dryRunOnPreview", property.New(true))
		if _, err := server.Update(p.UpdateRequest{Urn: urn, ID: created.ID, State: created.Properties, Inputs: preview, DryRun: true}); err != nil {
			t.Fatal(err)
		}
		if value, err := acceptanceBackendQuery(run.Context(), target, "functions:version", ""); err != nil || string(value) != `"acceptance-one"` {
			t.Fatal("dry-run activated changed function behavior")
		}
		environmentAfter, err := acceptanceBackendEnvironment(run.Context(), target, *secret)
		if err != nil || !bytes.Equal(environmentBefore, environmentAfter) {
			t.Fatal("dry-run changed observable deployment environment metadata/values")
		}
		audit, err := server.Invoke(p.InvokeRequest{Token: "convex:index:listAuditLogEvents", Args: property.NewMap(map[string]property.Value{
			"from": property.New(float64(start)), "to": property.New(float64(time.Now().Add(time.Second).UnixMilli())), "limit": property.New(float64(100)),
		})})
		if err != nil || len(audit.Failures) != 0 {
			t.Fatal("dry-run integration audit observation unavailable")
		}
		if audit.Return.Get("pagination").AsMap().Get("hasMore").AsBool() {
			t.Fatal("audit page incomplete; cannot claim integration observation")
		}
		for _, event := range audit.Return.Get("items").AsArray().All() {
			if strings.HasPrefix(event.AsMap().Get("action").AsString(), "integration:workos:") {
				t.Fatal("dry-run window contains a WorkOS integration action")
			}
		}
	}
	updated, err := server.Update(p.UpdateRequest{Urn: urn, ID: created.ID, State: created.Properties, Inputs: changed.Inputs, OldInputs: checked.Inputs})
	if err != nil {
		t.Fatal(err)
	}
	if value, err := acceptanceBackendQuery(run.Context(), target, "functions:version", ""); err != nil || string(value) != `"acceptance-two"` {
		t.Fatal("changed code acceptance function behavior not confirmed")
	}
	if updated.Properties.Get("lastAppliedFingerprint").AsString() == created.Properties.Get("lastAppliedFingerprint").AsString() {
		t.Fatal("confirmed source update lost new release evidence")
	}
	read, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID, Properties: updated.Properties, Inputs: changed.Inputs})
	if err != nil || !read.Properties.Get("lastAppliedFingerprint").Equals(updated.Properties.Get("lastAppliedFingerprint")) {
		t.Fatal("code acceptance Read lost successful evidence")
	}
	if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: read.Properties}); err != nil {
		t.Fatal(err)
	}
	if value, err := acceptanceBackendQuery(run.Context(), target, "functions:version", ""); err != nil || string(value) != `"acceptance-two"` {
		t.Fatal("code receipt deletion removed deployed behavior")
	}
	afterOriginal, err := code.Capture(workspace, code.Sources{}, settings)
	if err != nil || afterOriginal.ReleaseFingerprint != original.ReleaseFingerprint {
		t.Fatal("live code case modified caller checkout")
	}
	after, err := code.Capture(code.Workspace{Root: source.Root, Application: source.Application, CLIVersion: "1.52.0"}, code.Sources{}, settings)
	if err != nil || after.SourceFingerprint == before.SourceFingerprint {
		t.Fatal("intentional source change not captured")
	}
}

// This is acceptance-only observation of the version-pinned CLI's existing
// read protocol, not a public arbitrary HTTP/function execution surface.
func acceptanceBackendQuery(ctx context.Context, target, function, key string) (json.RawMessage, error) {
	body, _ := json.Marshal(map[string]any{"path": function, "format": "convex_encoded_json", "args": []any{map[string]any{}}})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(target, "/")+"/api/query", bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("cannot construct acceptance observation")
	}
	request.Header.Set("Content-Type", "application/json")
	if key != "" {
		request.Header.Set("Authorization", "Convex "+key)
	}
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("acceptance observation redirects are unsupported")
	}}
	response, err := client.Do(request)
	if err != nil {
		return nil, errors.New("acceptance backend observation failed")
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("acceptance backend observation was rejected")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, errors.New("acceptance observation response unreadable")
	}
	var result struct {
		Status string          `json:"status"`
		Value  json.RawMessage `json:"value"`
	}
	if json.Unmarshal(data, &result) != nil || result.Status != "success" {
		return nil, errors.New("acceptance observation did not confirm a successful query")
	}
	return result.Value, nil
}

func acceptanceBackendEnvironment(ctx context.Context, target, key string) ([]byte, error) {
	value, err := acceptanceBackendQuery(ctx, target, "_system/cli/queryEnvironmentVariables", key)
	if err != nil {
		return nil, err
	}
	var items []map[string]json.RawMessage
	if json.Unmarshal(value, &items) != nil {
		return nil, errors.New("deployment environment observation is not a list")
	}
	sort.Slice(items, func(i, j int) bool { return string(items[i]["name"]) < string(items[j]["name"]) })
	return json.Marshal(items) // Secret values remain in memory, never diagnostics/journals.
}
