//go:build engine

package engine

import (
	"net/http"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type gatewayReceipt struct {
	pulumi.CustomResourceState
	Token   pulumi.StringPtrOutput `pulumi:"token"`
	Outcome pulumi.StringOutput    `pulumi:"outcome"`
}

func deploymentActionsProgram(endpoint, key string) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "actions-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint), "insecureDevelopment": pulumi.Bool(true),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		for _, kind := range []string{"CustomDomainValidation", "LocalAiGatewayToken"} {
			var receipt gatewayReceipt
			if err := ctx.RegisterResource("convex:operations:"+kind, kind, pulumi.Map{
				"executionKey": pulumi.String(key), "deploymentName": pulumi.String("cloud"),
			}, &receipt, pulumi.Provider(&provider), pulumi.Version(version.Version)); err != nil {
				return err
			}
			ctx.Export(kind+"Id", receipt.ID())
			ctx.Export(kind+"Outcome", receipt.Outcome)
			if kind == "LocalAiGatewayToken" {
				ctx.Export("gatewayToken", receipt.Token)
			}
		}
		return nil
	}
}

func TestDeploymentActionsEnginePendingValidationTokenExpiryAndExplicitRemint(t *testing.T) {
	fixture := testutil.NewAPI(t)
	remote := testutil.AttachRecoveries(t, fixture)
	remote.Local, remote.DeploymentActive = true, true
	fixture.Handle(http.MethodPost, "/v1/deployments/cloud/validate_custom_domains", func(w http.ResponseWriter, _ *http.Request) {
		// DNS remains pending indefinitely. Submission must not fabricate success.
		w.WriteHeader(http.StatusOK)
	})
	fixture.Handle(http.MethodPost, "/v1/deployments/cloud/mint_ai_gateway_jwt", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"engine-ephemeral-gateway-secret"}`))
	})
	harness := newHarness(t, fixture, deploymentActionsProgram(fixture.URL(), "one"))
	preview, err := harness.stack.Preview(t.Context())
	if err != nil || len(fixture.Records()) != 0 {
		t.Fatal("deployment action preview contacted API")
	}
	created, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 2 || len(fixture.Records()) != 3 {
		t.Fatalf("actions failed exact one-submit lifecycle: %v", err)
	}
	if created.Outputs["CustomDomainValidationOutcome"].Value != "submitted" || created.Outputs["LocalAiGatewayTokenOutcome"].Value != "succeeded" ||
		!created.Outputs["gatewayToken"].Secret || created.Outputs["gatewayToken"].Value != "engine-ephemeral-gateway-secret" {
		t.Fatal("pending DNS fabricated success or gateway token not secret")
	}
	assertGatewayEncryptedCheckpoint(t, harness)
	// An expired token (and even a missing deployment) is not receipt drift.
	remote.Mu.Lock()
	remote.DeploymentActive = false
	remote.Mu.Unlock()
	if _, err := harness.stack.Refresh(t.Context()); err != nil || len(fixture.Records()) != 3 {
		t.Fatal("refresh revalidated DNS or reminted expired token")
	}
	if _, err := harness.stack.Up(t.Context()); err != nil || len(fixture.Records()) != 3 {
		t.Fatal("unchanged apply revalidated or reminted")
	}
	assertGatewayEncryptedCheckpoint(t, harness)
	remote.Mu.Lock()
	remote.DeploymentActive = true
	remote.Mu.Unlock()
	harness.stack.Workspace().SetProgram(deploymentActionsProgram(fixture.URL(), "explicit-after-expiry"))
	if _, err := harness.stack.Preview(t.Context()); err != nil || len(fixture.Records()) != 3 {
		t.Fatal("new-key preview minted or requested validation")
	}
	replaced, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 4 || len(fixture.Records()) != 6 {
		t.Fatal("explicit new key did not execute once per action")
	}
	for _, kind := range []string{"CustomDomainValidation", "LocalAiGatewayToken"} {
		if replaced.Outputs[kind+"Id"].Value == created.Outputs[kind+"Id"].Value {
			t.Fatal("new intent reused old receipt")
		}
	}
	if _, err := harness.stack.Destroy(t.Context()); err != nil || len(fixture.Records()) != 6 {
		t.Fatal("receipt deletion deleted domains or revoked token")
	}
	for _, text := range []string{preview.StdOut, preview.StdErr, created.StdOut, created.StdErr, replaced.StdOut, replaced.StdErr} {
		if strings.Contains(text, "engine-ephemeral-gateway-secret") || strings.Contains(text, "engine-fixture-token") {
			t.Fatal("deployment action logs exposed secrets")
		}
	}
}

func assertGatewayEncryptedCheckpoint(t *testing.T, harness *harness) {
	t.Helper()
	ws := harness.stack.Workspace()
	env := []string{}
	for key, value := range ws.GetEnvVars() {
		env = append(env, key+"="+value)
	}
	output, _, _, err := installedPulumi(t).Run(t.Context(), ws.WorkDir(), nil, nil, nil, env, "stack", "export", "--stack", harness.stack.Name())
	if err != nil || strings.Contains(output, "engine-ephemeral-gateway-secret") || !strings.Contains(output, `"ciphertext"`) {
		t.Fatal("gateway secret not encrypted in checkpoint")
	}
}
