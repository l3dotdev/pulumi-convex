//go:build engine

package engine

import (
	"net/http"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/pulumi/pulumi/sdk/v3/go/auto"
)

func TestOperationsTypeScriptExampleEveryFamilyPreviewNoOpRefreshAndDelete(t *testing.T) {
	for _, action := range []string{"recover-project", "recover-deployment", "invite", "cancel-invitation", "change-member-role", "validate-domains", "mint-local-ai-token", "restricted-team-creation"} {
		t.Run(action, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			remote := testutil.AttachRecoveries(t, fixture)
			remote.ExpectedToken = "engine-fixture-token"
			if action == "mint-local-ai-token" {
				remote.Local, remote.DeploymentActive = true, true
			}
			for _, path := range []string{"/v1/teams/1/invite_team_member", "/v1/teams/1/cancel_team_member_invite", "/v1/teams/1/update_team_member_role", "/v1/deployments/cloud/validate_custom_domains"} {
				fixture.Handle(http.MethodPost, path, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			}
			fixture.Handle(http.MethodPost, "/v1/deployments/cloud/mint_ai_gateway_jwt", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"token":"typescript-gateway-secret"}`))
			})
			config := auto.ConfigMap{
				"action": {Value: action}, "executionKey": {Value: "reviewed-once"},
				"projectId": {Value: "9007199254740993"}, "deploymentName": {Value: "cloud"}, "memberId": {Value: "9007199254740993"},
				"email": {Value: "typescript-membership-secret@example.test", Secret: true}, "role": {Value: "developer"},
				"teamName": {Value: "Fixture team"}, "defaultRegion": {Value: "aws-eu-west-1"}, "acknowledgeRestrictedAccess": {Value: "true"},
			}
			harness := typeScriptExampleHarness(t, fixture, "operations", config)
			preview, err := harness.stack.Preview(t.Context())
			if err != nil || len(fixture.Records()) != 0 {
				t.Fatalf("public SDK action preview failed or contacted API: %v", err)
			}
			created, err := harness.stack.Up(t.Context())
			if action == "restricted-team-creation" {
				if err == nil || !strings.Contains(err.Error(), "restricted/unverified") || len(fixture.Records()) != 0 {
					t.Fatal("public SDK bypassed integration guard")
				}
				return
			}
			if err != nil || fixture.WriteCount() != 1 {
				t.Fatalf("public SDK action failed exact one-submit contract: %v", err)
			}
			if action == "mint-local-ai-token" && !created.Outputs["shortLivedToken"].Secret {
				t.Fatal("public SDK ephemeral output not secret")
			}
			before := len(fixture.Records())
			if _, err := harness.stack.Up(t.Context()); err != nil || len(fixture.Records()) != before {
				t.Fatal("public SDK no-op replayed operation")
			}
			if _, err := harness.stack.Refresh(t.Context()); err != nil || len(fixture.Records()) != before {
				t.Fatal("public SDK refresh contacted API")
			}
			if _, err := harness.stack.Destroy(t.Context()); err != nil || len(fixture.Records()) != before {
				t.Fatal("public SDK deletion performed inverse operation")
			}
			for _, text := range []string{preview.StdOut, preview.StdErr, created.StdOut, created.StdErr} {
				for _, secret := range []string{"engine-fixture-token", "typescript-gateway-secret", "typescript-membership-secret"} {
					if strings.Contains(text, secret) {
						t.Fatal("public SDK operation diagnostics leaked secret")
					}
				}
			}
		})
	}
}
