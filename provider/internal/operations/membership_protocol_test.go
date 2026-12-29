package operations_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	convex "github.com/l3dev/pulumi-convex/provider/internal/provider"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/integration"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func membershipServer(t *testing.T, fixture *testutil.API, context string) integration.Server {
	t.Helper()
	provider, err := convex.New()
	if err != nil {
		t.Fatal(err)
	}
	server := testutil.Protocol(t, provider)
	if err := server.Configure(p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New("membership-fixture-token"), "endpoint": property.New(fixture.URL()), "insecureDevelopment": property.New(true),
		"teamId": property.New("0"), "credentialContext": property.New(context), "maxRetries": property.New(float64(3)),
	})}); err != nil {
		t.Fatal(err)
	}
	return server
}

func membershipURN(kind string) resource.URN {
	return resource.URN("urn:pulumi:test::membership::convex:operations:" + kind + "::action")
}

func membershipInputs(kind string) property.Map {
	args := property.NewMap(map[string]property.Value{"executionKey": property.New("reviewed-one")})
	switch kind {
	case "TeamInvitation":
		args = args.Set("role", property.New("custom")).Set("customRoles", property.New([]property.Value{property.New("0"), property.New("9223372036854775807")}))
		fallthrough
	case "TeamInvitationCancellation":
		return args.Set("email", property.New("membership-secret@example.test"))
	default:
		return args.Set("memberId", property.New("9007199254740993")).Set("role", property.New("developer"))
	}
}

var membershipPaths = map[string]string{
	"TeamInvitation": "invite_team_member", "TeamInvitationCancellation": "cancel_team_member_invite", "TeamMemberRoleChange": "update_team_member_role",
}

func TestMembershipProtocolExactContractsSecretsAndHistoricalNonReplay(t *testing.T) {
	for kind, path := range membershipPaths {
		t.Run(kind, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			calls := 0
			fixture.Handle(http.MethodPost, "/v1/teams/{team}/"+path, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.PathValue("team") != "0" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer membership-fixture-token" {
					t.Error("membership lost exact scope/provider routing")
				}
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				var decoded map[string]json.RawMessage
				if err := json.Unmarshal(body, &decoded); err != nil {
					t.Error(err)
				}
				if kind == "TeamInvitation" {
					if len(decoded) != 3 || string(decoded["customRoles"]) != "[0,9223372036854775807]" || string(decoded["role"]) != `"custom"` {
						t.Error("invitation expanded/rounded role assignment")
					}
				} else if kind == "TeamInvitationCancellation" {
					if len(decoded) != 1 {
						t.Error("cancellation fabricated selectors")
					}
				} else if len(decoded) != 2 || string(decoded["memberId"]) != "9007199254740993" || string(decoded["role"]) != `"developer"` {
					t.Error("member change lost exact ID or sent conflicting role fields")
				}
				w.WriteHeader(http.StatusOK)
			})
			server, urn := membershipServer(t, fixture, "personalAccessToken"), membershipURN(kind)
			checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: membershipInputs(kind)})
			if err != nil || len(checked.Failures) != 0 {
				t.Fatalf("Check: %v %v", err, checked.Failures)
			}
			if _, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs, DryRun: true}); err != nil || calls != 0 {
				t.Fatal("preview submitted membership mutation")
			}
			created, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs})
			if err != nil || calls != 1 || created.Properties.Get("outcome").AsString() != "submitted" {
				t.Fatalf("membership receipt did not record API acceptance: %v", err)
			}
			if kind != "TeamMemberRoleChange" && !created.Properties.Get("email").IsSecret() {
				t.Fatal("plain protocol input exposed secret email in state")
			}
			// Simulates an invitation disappearing after acceptance, or permissions
			// changing externally: receipt refresh must not inspect or undo either.
			read, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID, Properties: created.Properties, Inputs: checked.Inputs})
			if err != nil || calls != 1 || len(fixture.Records()) != 1 {
				t.Fatal("historical membership refresh contacted API")
			}
			if kind != "TeamMemberRoleChange" && (!read.Inputs.Get("email").IsSecret() || !read.Properties.Get("email").IsSecret()) {
				t.Fatal("refresh lost email secrecy")
			}
			diff, err := server.Diff(p.DiffRequest{Urn: urn, ID: created.ID, State: read.Properties, Inputs: checked.Inputs, OldInputs: checked.Inputs})
			if err != nil || diff.HasChanges {
				t.Fatal("same membership intent planned another action")
			}
			for _, field := range []string{"executionKey", "teamId"} {
				changed := checked.Inputs.Set(field, property.New("1"))
				diff, err := server.Diff(p.DiffRequest{Urn: urn, ID: created.ID, State: read.Properties, Inputs: changed, OldInputs: checked.Inputs})
				if err != nil || diff.DetailedDiff[field].Kind != p.UpdateReplace {
					t.Fatal("membership intent change did not replace receipt")
				}
			}
			if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: created.Properties}); err != nil || len(fixture.Records()) != 1 {
				t.Fatal("receipt deletion performed inverse permission/invitation mutation")
			}
		})
	}
}

func TestMembershipProtocolPATOnlyAndMutationFailuresNoReplay(t *testing.T) {
	for kind, path := range membershipPaths {
		for _, context := range []string{"unknown", "oauth", "teamAccessToken", "projectAccessToken"} {
			fixture := testutil.NewAPI(t)
			server := membershipServer(t, fixture, context)
			_, err := server.Create(p.CreateRequest{Urn: membershipURN(kind), Properties: membershipInputs(kind).Set("teamId", property.New("0"))})
			if err == nil || len(fixture.Records()) != 0 {
				t.Fatal("non-PAT membership action contacted API or succeeded")
			}
		}
		for _, status := range []int{http.StatusForbidden, http.StatusBadRequest, http.StatusServiceUnavailable} {
			fixture := testutil.NewAPI(t)
			fixture.Handle(http.MethodPost, "/v1/teams/{team}/"+path, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"code":"BadRequest","message":"membership-secret@example.test"}`))
			})
			server, urn := membershipServer(t, fixture, "personalAccessToken"), membershipURN(kind)
			inputs := membershipInputs(kind).Set("teamId", property.New("0"))
			created, err := server.Create(p.CreateRequest{Urn: urn, Properties: inputs})
			if err == nil || fixture.WriteCount() != 1 || strings.Contains(err.Error(), "membership-secret") {
				t.Fatal("membership failure retried or exposed email")
			}
			if status == http.StatusServiceUnavailable {
				if created.PartialState == nil || created.Properties.Get("outcome").AsString() != "uncertain" {
					t.Fatal("ambiguous membership action lost receipt")
				}
				if _, err := server.Update(p.UpdateRequest{Urn: urn, ID: created.ID, State: created.Properties, Inputs: inputs}); err == nil || fixture.WriteCount() != 1 {
					t.Fatal("uncertain membership action replayed")
				}
			} else if created.ID != "" {
				t.Fatal("rejected membership action fabricated accepted receipt")
			}
		}
	}
}

func TestMembershipProtocolRoleExclusivityAndUnknownPreviews(t *testing.T) {
	fixture := testutil.NewAPI(t)
	server := membershipServer(t, fixture, "personalAccessToken")
	arr := func(values ...string) property.Value {
		items := make([]property.Value, len(values))
		for i, value := range values {
			items[i] = property.New(value)
		}
		return property.New(items)
	}
	invite, member := membershipInputs("TeamInvitation"), membershipInputs("TeamMemberRoleChange")
	for _, test := range []struct {
		kind   string
		inputs property.Map
	}{
		{"TeamInvitation", invite.Set("role", property.New("admin"))},
		{"TeamInvitation", invite.Set("customRoles", arr())},
		{"TeamInvitation", invite.Delete("customRoles")},
		{"TeamInvitation", invite.Set("customRoles", arr("01"))},
		{"TeamInvitation", invite.Set("customRoles", arr("0", "0"))},
		{"TeamInvitation", invite.Set("email", property.New("Name <a@example.test>"))},
		{"TeamInvitationCancellation", membershipInputs("TeamInvitationCancellation").Set("email", property.New(" a@example.test"))},
		{"TeamMemberRoleChange", member.Set("role", property.New("custom"))},
		{"TeamMemberRoleChange", member.Set("customRoles", arr("0"))},
		{"TeamMemberRoleChange", member.Delete("role")},
		{"TeamMemberRoleChange", member.Delete("role").Set("customRoles", arr())},
		{"TeamMemberRoleChange", member.Set("memberId", property.New("9223372036854775808"))},
	} {
		checked, err := server.Check(p.CheckRequest{Urn: membershipURN(test.kind), Inputs: test.inputs})
		if err != nil || len(checked.Failures) == 0 {
			t.Fatal("invalid role/email selection accepted")
		}
	}
	for kind := range membershipPaths {
		for _, field := range []string{"teamId", "executionKey"} {
			checked, err := server.Check(p.CheckRequest{Urn: membershipURN(kind), Inputs: membershipInputs(kind).Set(field, property.New(property.Computed))})
			if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get(field).IsComputed() {
				t.Fatal("unknown membership prerequisite substituted")
			}
			if _, err := server.Create(p.CreateRequest{Urn: membershipURN(kind), Properties: checked.Inputs, DryRun: true}); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Both built-in invitations omit customRoles; custom member updates omit role.
	for _, role := range []string{"admin", "developer"} {
		checked, err := server.Check(p.CheckRequest{Urn: membershipURN("TeamInvitation"), Inputs: invite.Delete("customRoles").Set("role", property.New(role))})
		if err != nil || len(checked.Failures) != 0 {
			t.Fatal("valid built-in invitation rejected")
		}
	}
	checked, err := server.Check(p.CheckRequest{Urn: membershipURN("TeamMemberRoleChange"), Inputs: member.Delete("role").Set("customRoles", arr("0", "9007199254740993"))})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatal("valid custom member selection rejected")
	}
	if len(fixture.Records()) != 0 {
		t.Fatal("Check/unknown previews contacted API")
	}
}
