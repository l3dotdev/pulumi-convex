//go:build engine

package engine

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/pulumi/pulumi/sdk/v3/go/common/apitype"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type membershipReceipt struct {
	pulumi.CustomResourceState
	Email   pulumi.StringOutput `pulumi:"email"`
	Outcome pulumi.StringOutput `pulumi:"outcome"`
}

func membershipProgram(endpoint, key string) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "membership-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint), "teamId": pulumi.String("0"),
			"insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(3), "credentialContext": pulumi.String("personalAccessToken"),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		for _, kind := range []string{"TeamInvitation", "TeamInvitationCancellation", "TeamMemberRoleChange"} {
			args := pulumi.Map{"executionKey": pulumi.String(key)}
			switch kind {
			case "TeamInvitation":
				args["email"], args["role"] = pulumi.String("engine-membership-secret@example.test"), pulumi.String("developer")
			case "TeamInvitationCancellation":
				args["email"] = pulumi.String("engine-membership-secret@example.test")
			default:
				args["memberId"], args["customRoles"] = pulumi.String("9007199254740993"), pulumi.StringArray{pulumi.String("0"), pulumi.String("9223372036854775807")}
			}
			var receipt membershipReceipt
			if err := ctx.RegisterResource("convex:operations:"+kind, kind, args, &receipt, pulumi.Provider(&provider), pulumi.Version(version.Version)); err != nil {
				return err
			}
			ctx.Export(kind+"Id", receipt.ID())
			ctx.Export(kind+"Outcome", receipt.Outcome)
			if kind != "TeamMemberRoleChange" {
				ctx.Export(kind+"Email", receipt.Email)
			}
		}
		return nil
	}
}

func TestMembershipEngineAcceptedInvitationNonReplayNoPermissionRollbackAndSecrets(t *testing.T) {
	fixture := testutil.NewAPI(t)
	var mu sync.Mutex
	counts := map[string]int{}
	accepted := false
	for kind, path := range map[string]string{
		"TeamInvitation": "invite_team_member", "TeamInvitationCancellation": "cancel_team_member_invite", "TeamMemberRoleChange": "update_team_member_role",
	} {
		fixture.Handle(http.MethodPost, "/v1/teams/{team}/"+path, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			counts[kind]++
			if accepted && counts[kind] == 2 {
				t.Error("same intent replayed after external invitation acceptance")
			}
			if r.PathValue("team") != "0" || r.Header.Get("Authorization") != "Bearer engine-fixture-token" {
				t.Error("membership used wrong scope/provider")
			}
			if kind == "TeamMemberRoleChange" {
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if string(body["customRoles"]) != "[0,9223372036854775807]" || string(body["memberId"]) != "9007199254740993" || body["role"] != nil {
					t.Error("custom role update lost exact selectors or exclusivity")
				}
			}
			w.WriteHeader(http.StatusOK)
		})
	}
	harness := newHarness(t, fixture, membershipProgram(fixture.URL(), "reviewed-one"))
	preview, err := harness.stack.Preview(t.Context())
	if err != nil || len(fixture.Records()) != 0 {
		t.Fatal("membership preview contacted API")
	}
	created, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 3 {
		t.Fatalf("membership create failed: %v", err)
	}
	for _, kind := range []string{"TeamInvitation", "TeamInvitationCancellation", "TeamMemberRoleChange"} {
		if created.Outputs[kind+"Outcome"].Value != "submitted" {
			t.Fatal("membership fabricated completion")
		}
	}
	for _, kind := range []string{"TeamInvitation", "TeamInvitationCancellation"} {
		if !created.Outputs[kind+"Email"].Secret {
			t.Fatal("membership email export not secret")
		}
	}
	assertMembershipEncryptedCheckpoint(t, harness)
	mu.Lock()
	accepted = true
	mu.Unlock()
	if _, err := harness.stack.Refresh(t.Context()); err != nil || len(fixture.Records()) != 3 {
		t.Fatal("refresh recreated accepted invitation or reapplied permissions")
	}
	if _, err := harness.stack.Up(t.Context()); err != nil || len(fixture.Records()) != 3 {
		t.Fatal("unchanged membership action resubmitted")
	}
	assertMembershipEncryptedCheckpoint(t, harness)
	mu.Lock()
	accepted = false // A deliberately changed key now authorizes the next action.
	mu.Unlock()
	harness.stack.Workspace().SetProgram(membershipProgram(fixture.URL(), "reviewed-two"))
	replaced, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 6 {
		t.Fatal("explicit membership intent did not create new receipts")
	}
	for _, kind := range []string{"TeamInvitation", "TeamInvitationCancellation", "TeamMemberRoleChange"} {
		if replaced.Outputs[kind+"Id"].Value == created.Outputs[kind+"Id"].Value {
			t.Fatal("replacement reused historical membership receipt")
		}
	}
	if _, err := harness.stack.Destroy(t.Context()); err != nil || len(fixture.Records()) != 6 {
		t.Fatal("receipt deletion rolled back permissions, removed member, reinvited or cancelled")
	}
	for _, text := range []string{preview.StdOut, preview.StdErr, created.StdOut, created.StdErr, replaced.StdOut, replaced.StdErr} {
		if strings.Contains(text, "engine-membership-secret") || strings.Contains(text, "engine-fixture-token") {
			t.Fatal("membership diagnostics leaked secret")
		}
	}
}

func assertMembershipEncryptedCheckpoint(t *testing.T, harness *harness) {
	t.Helper()
	ws := harness.stack.Workspace()
	env := []string{}
	for key, value := range ws.GetEnvVars() {
		env = append(env, key+"="+value)
	}
	output, _, _, err := installedPulumi(t).Run(t.Context(), ws.WorkDir(), nil, nil, nil, env, "stack", "export", "--stack", harness.stack.Name())
	if err != nil || strings.Contains(output, "engine-membership-secret") {
		t.Fatal("membership checkpoint exposed plaintext email")
	}
	var deployment apitype.UntypedDeployment
	if err := json.Unmarshal([]byte(output), &deployment); err != nil {
		t.Fatal(err)
	}
	var checkpoint apitype.DeploymentV3
	if err := json.Unmarshal(deployment.Deployment, &checkpoint); err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, resource := range checkpoint.Resources {
		if resource.Type != "convex:operations:TeamInvitation" && resource.Type != "convex:operations:TeamInvitationCancellation" {
			continue
		}
		found++
		for _, values := range []map[string]any{resource.Inputs, resource.Outputs} {
			envelope, ok := values["email"].(map[string]any)
			if !ok || envelope["ciphertext"] == nil {
				t.Fatal("receipt email lost encrypted input/output envelope")
			}
		}
	}
	if found != 2 {
		t.Fatal("membership secret checkpoint missing receipts")
	}
}
