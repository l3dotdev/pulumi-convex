//go:build engine

package engine

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/pulumi/pulumi/sdk/v3/go/common/apitype"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type fixtureReceipt struct {
	pulumi.CustomResourceState
	Outcome pulumi.StringOutput `pulumi:"outcome"`
}

func receiptProgram(endpoint, key, label string, options ...pulumi.ResourceOption) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "fixture-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint),
			"insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(3),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		var receipt fixtureReceipt
		opts := append([]pulumi.ResourceOption{pulumi.Provider(&provider), pulumi.Version(version.Version)}, options...)
		if err := ctx.RegisterResource("convex:operations:FixtureReceipt", "fixture-action", pulumi.Map{
			"executionKey": pulumi.String(key), "deploymentName": pulumi.String("cloud"), "auditLabel": pulumi.String(label),
		}, &receipt, opts...); err != nil {
			return err
		}
		ctx.Export("receiptId", receipt.ID())
		ctx.Export("outcome", receipt.Outcome)
		return nil
	}
}

const receiptTestPlugin = "./internal/testutil/cmd/receipt-plugin"

func TestOperationReceiptEnginePreviewNoOpRefreshIntentReplacementAndNoInverse(t *testing.T) {
	fixture := testutil.NewAPI(t)
	fixture.Handle(http.MethodPost, "/v1/deployments/cloud/validate_custom_domains", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer engine-fixture-token" {
			t.Error("operation did not use selected provider credential")
		}
		w.WriteHeader(http.StatusOK)
	})
	program := receiptProgram(fixture.URL(), "one", "confirmed")
	harness := newHarnessWithPlugin(t, fixture, program, receiptTestPlugin)
	planned, err := harness.stack.Preview(t.Context())
	if err != nil || fixture.WriteCount() != 0 {
		t.Fatalf("receipt preview failed or submitted an action: %v", err)
	}
	created, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 1 || created.Outputs["outcome"].Value != "succeeded" {
		t.Fatalf("receipt apply failed: %v", err)
	}
	id, ok := created.Outputs["receiptId"].Value.(string)
	if !ok || !strings.HasPrefix(id, "v1/operation/fixture-validation/") {
		t.Fatal("receipt ID is not provider-local random metadata")
	}
	if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != 1 {
		t.Fatal("unchanged receipt resubmitted action")
	}
	if _, err := harness.stack.Refresh(t.Context()); err != nil || len(fixture.Records()) != 1 {
		t.Fatal("historical receipt refresh performed a request or action")
	}
	harness.stack.Workspace().SetProgram(receiptProgram(fixture.URL(), "two", "confirmed"))
	replacementPreview, err := harness.stack.Preview(t.Context())
	if err != nil || fixture.WriteCount() != 1 {
		t.Fatal("execution-key replacement preview submitted action")
	}
	replaced, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 2 || replaced.Outputs["receiptId"].Value == id {
		t.Fatalf("explicit execution key failed to replace and execute once: %v", err)
	}
	harness.stack.Workspace().SetProgram(receiptProgram(fixture.URL(), "two", "acknowledged"))
	changed, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 3 || changed.Outputs["outcome"].Value != "submitted" {
		t.Fatal("changed action arguments did not intentionally replace receipt")
	}
	if _, err := harness.stack.Destroy(t.Context()); err != nil || fixture.WriteCount() != 3 {
		t.Fatal("deleting receipt issued an inverse or another mutation")
	}
	harness.stack.Workspace().SetProgram(receiptProgram(fixture.URL(), "two", "acknowledged", pulumi.Import(pulumi.ID(id)), pulumi.Protect(false)))
	imported, importErr := harness.stack.Up(t.Context())
	if importErr == nil || !strings.Contains(importErr.Error(), "import is unsupported") || fixture.WriteCount() != 3 {
		t.Fatal("receipt import fabricated execution history or submitted an action")
	}
	for _, text := range []string{planned.StdOut, planned.StdErr, created.StdOut, created.StdErr, replacementPreview.StdOut, replacementPreview.StdErr, replaced.StdOut, replaced.StdErr, changed.StdOut, changed.StdErr, imported.StdOut, imported.StdErr, importErr.Error()} {
		if strings.Contains(text, "engine-fixture-token") {
			t.Fatal("receipt lifecycle diagnostics exposed bootstrap credentials")
		}
	}
}

func TestOperationReceiptEngineUncertainCreateAndReplacementNeverReplay(t *testing.T) {
	for _, replacement := range []bool{false, true} {
		name := "create"
		if replacement {
			name = "replacement"
		}
		t.Run(name, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			var failing atomic.Bool
			fixture.Handle(http.MethodPost, "/v1/deployments/cloud/validate_custom_domains", func(w http.ResponseWriter, _ *http.Request) {
				if failing.Load() {
					w.WriteHeader(http.StatusServiceUnavailable)
					_, _ = w.Write([]byte(`{"message":"operation-secret-sentinel"}`))
					return
				}
				w.WriteHeader(http.StatusOK)
			})
			harness := newHarnessWithPlugin(t, fixture, receiptProgram(fixture.URL(), "one", "submitted"), receiptTestPlugin)
			if replacement {
				if _, err := harness.stack.Up(t.Context()); err != nil {
					t.Fatal(err)
				}
				harness.stack.Workspace().SetProgram(receiptProgram(fixture.URL(), "two", "submitted"))
			}
			failing.Store(true)
			before := fixture.WriteCount()
			failed, createErr := harness.stack.Up(t.Context())
			if createErr == nil || fixture.WriteCount() != before+1 {
				t.Fatal("ambiguous action succeeded or was replayed automatically")
			}
			assertUncertainReceiptCheckpoint(t, harness)
			for range 2 {
				_, err := harness.stack.Up(t.Context())
				if err == nil || fixture.WriteCount() != before+1 {
					t.Fatal("retry of retained uncertain receipt resubmitted the same intent")
				}
			}
			if _, err := harness.stack.Refresh(t.Context()); err != nil || fixture.WriteCount() != before+1 {
				t.Fatal("uncertain receipt refresh submitted an action")
			}
			_, retryErr := harness.stack.Up(t.Context())
			if retryErr == nil || fixture.WriteCount() != before+1 {
				t.Fatal("refresh erased uncertainty and enabled implicit replay/success")
			}
			failing.Store(false)
			harness.stack.Workspace().SetProgram(receiptProgram(fixture.URL(), "explicit-after-inspection", "submitted"))
			recovered, err := harness.stack.Up(t.Context())
			if err != nil || fixture.WriteCount() != before+2 || recovered.Outputs["outcome"].Value != "submitted" {
				t.Fatalf("explicit post-inspection new intent failed: %v", err)
			}
			if _, err := harness.stack.Destroy(t.Context()); err != nil || fixture.WriteCount() != before+2 {
				t.Fatal("receipt destroy executed remote cleanup/inverse action")
			}
			for _, text := range []string{failed.StdOut, failed.StdErr, createErr.Error(), retryErr.Error(), recovered.StdOut, recovered.StdErr} {
				if strings.Contains(text, "operation-secret-sentinel") || strings.Contains(text, "engine-fixture-token") {
					t.Fatal("uncertain operation diagnostics leaked raw errors or credentials")
				}
			}
		})
	}
}

func assertUncertainReceiptCheckpoint(t *testing.T, harness *harness) {
	t.Helper()
	exported, err := harness.stack.Export(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var checkpoint apitype.DeploymentV3
	if err := json.Unmarshal(exported.Deployment, &checkpoint); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, resource := range checkpoint.Resources {
		if resource.Type != "convex:operations:FixtureReceipt" || resource.Outputs["outcome"] != "uncertain" {
			continue
		}
		found = true
		if string(resource.ID) == "" || resource.Outputs["receiptId"] != string(resource.ID) || len(resource.InitErrors) == 0 {
			t.Fatal("uncertain action lost known receipt identity or initialization failure evidence")
		}
	}
	if !found {
		t.Fatal("uncertain receipt is missing from engine checkpoint")
	}
}
