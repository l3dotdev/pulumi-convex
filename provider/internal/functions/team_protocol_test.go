package functions_test

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

const membersJSON = `{"items":[{"id":9007199254740993,"name":null,"email":"member-query-secret@example.test","role":"custom","customRoles":[{"id":0,"name":"Reader"}],"directoryManaged":false}],"directorySynced":false}`
const invitationsJSON = `{"items":[{"email":"invite-query-secret@example.test","expired":false,"role":"custom","customRoles":[{"id":9223372036854775807,"name":"Reader"}]}]}`
const auditEventsJSON = `{"items":[
{"teamId":1,"actor":{"kind":"system"},"action":"team:create","createTime":1,"metadata":null},
{"teamId":1,"actor":{"kind":"member","member_id":9007199254740993},"action":"member:updateRole","createTime":2,"metadata":{"id":9223372036854775807,"text":"audit-query-secret-sentinel"}},
{"teamId":1,"actor":{"kind":"token","token_id":0,"member_id":null,"client_id":"oauth-app"},"action":"project:create","createTime":3,"metadata":[1,true,"text"],"clientIp":"192.0.2.1","clientUserAgent":"fixture-agent"},
{"teamId":1,"actor":{"kind":"integration","client_id":"oauth-app"},"action":"team:update","createTime":4,"metadata":"metadata string"}
],"pagination":{"hasMore":true,"nextCursor":"next+/=&?"}}`

func teamCases() []discoveryCase {
	return []discoveryCase{
		{name: "listTeamMembers", path: "/v1/teams/1/list_members", body: membersJSON, input: args(nil),
			assert: func(t *testing.T, result property.Map) {
				item := result.Get("items").AsArray().Get(0).AsMap()
				if item.Get("memberId").AsString() != "9007199254740993" || !item.Get("email").IsSecret() || !item.Get("name").IsNull() ||
					item.Get("role").AsString() != "custom" || item.Get("customRoles").AsArray().Get(0).AsMap().Get("roleId").AsString() != "0" ||
					!item.Get("directoryManaged").IsBool() || item.Get("directoryManaged").AsBool() ||
					!result.Get("directorySynced").IsBool() || result.Get("directorySynced").AsBool() {
					t.Fatal("member identities, directory false values, attached roles, or email secrecy changed")
				}
			}},
		{name: "listPendingTeamInvites", path: "/v1/teams/1/list_pending_invites", body: invitationsJSON, input: args(nil),
			assert: func(t *testing.T, result property.Map) {
				item := result.Get("items").AsArray().Get(0).AsMap()
				if !item.Get("email").IsSecret() || item.Get("expired").AsBool() || item.Get("customRoles").AsArray().Get(0).AsMap().Get("roleId").AsString() != "9223372036854775807" {
					t.Fatal("invitation visibility, expired false, email secrecy, or attached role identity changed")
				}
			}},
		{name: "listAuditLogEvents", path: "/v1/teams/1/list_audit_log_events", body: auditEventsJSON,
			input: args(map[string]any{"from": 0, "to": 100, "memberId": "0", "action": "member:updateRole", "limit": 3, "cursor": "previous+/=&?"}),
			query: url.Values{"from": {"0"}, "to": {"100"}, "memberId": {"0"}, "action": {"member:updateRole"}, "limit": {"3"}, "cursor": {"previous+/=&?"}},
			assert: func(t *testing.T, result property.Map) {
				items := result.Get("items").AsArray()
				if items.Len() != 4 || items.Get(0).AsMap().Get("metadataJson").AsString() != "null" ||
					items.Get(0).AsMap().Get("actor").AsMap().Get("kind").AsString() != "system" ||
					items.Get(1).AsMap().Get("actor").AsMap().Get("memberId").AsString() != "9007199254740993" ||
					!strings.Contains(items.Get(1).AsMap().Get("metadataJson").AsString(), `9223372036854775807`) ||
					items.Get(2).AsMap().Get("actor").AsMap().Get("tokenId").AsString() != "0" ||
					!items.Get(2).AsMap().Get("actor").AsMap().Get("memberId").IsNull() ||
					items.Get(3).AsMap().Get("actor").AsMap().Get("clientId").AsString() != "oauth-app" {
					t.Fatal("audit actor variants or lossless metadata changed")
				}
				for index := range items.Len() {
					if !items.Get(index).AsMap().Get("metadataJson").IsSecret() {
						t.Fatal("audit metadata lost nested secret classification")
					}
				}
				if !items.Get(2).AsMap().Get("clientIp").IsSecret() || !items.Get(2).AsMap().Get("clientUserAgent").IsSecret() {
					t.Fatal("audit client metadata is not secret")
				}
			}},
	}
}

func TestTeamDiscoveryEveryGETFiltersSecretsAndAccessFailures(t *testing.T) {
	for _, test := range teamCases() {
		t.Run(test.name, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			status := http.StatusOK
			fixture.Handle(http.MethodGet, test.path, func(w http.ResponseWriter, r *http.Request) {
				want := test.query
				if want == nil {
					want = url.Values{}
				}
				if !reflect.DeepEqual(r.URL.Query(), want) || r.Header.Get("Authorization") != "Bearer query-fixture-token" {
					t.Error("team read changed filters or provider routing")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				if status == http.StatusOK {
					_, _ = w.Write([]byte(test.body))
				} else {
					_, _ = w.Write([]byte(`{"code":"Forbidden","message":"audit-query-secret-sentinel"}`))
				}
			})
			server := protocol(t, fixture, "query-fixture-token", "1")
			result, err := server.Invoke(p.InvokeRequest{Token: tokens.Type("convex:index:" + test.name), Args: test.input})
			if err != nil || len(result.Failures) != 0 {
				t.Fatalf("team read failed contract: %v", err)
			}
			test.assert(t, result.Return)
			for _, code := range []int{http.StatusForbidden, http.StatusUnauthorized, http.StatusNotFound, http.StatusServiceUnavailable} {
				status = code
				result, err := server.Invoke(p.InvokeRequest{Token: tokens.Type("convex:index:" + test.name), Args: test.input})
				if err == nil || result.Return.Len() != 0 || strings.Contains(err.Error(), "audit-query-secret-sentinel") {
					t.Fatal("forbidden/failed team read fabricated empty success or leaked response metadata")
				}
			}
			if len(fixture.Records()) != 5 || fixture.WriteCount() != 0 {
				t.Fatal("team read changed membership, sent/cancelled an invitation, or hid a fallback call")
			}
		})
	}
}

func TestAuditDiscoveryValidationNoNetworkAndFailedResponse(t *testing.T) {
	fixture := testutil.NewAPI(t)
	server := protocol(t, fixture, "query-fixture-token", "1")
	for _, input := range []property.Map{
		args(map[string]any{"from": 100, "to": 0}),
		args(map[string]any{"from": 0, "to": 100, "memberId": "01"}),
		args(map[string]any{"from": 0, "to": 100, "action": "*"}),
		args(map[string]any{"from": 0, "to": 100, "action": "invented"}),
		args(map[string]any{"from": 0, "to": 100, "limit": 0}),
		args(map[string]any{"from": 0, "to": 100}).Set("from", property.New(1.5)),
		args(map[string]any{"from": 0, "to": 100}).Set("to", property.New(float64(1<<53))),
		args(map[string]any{"from": 0, "to": 100}).Set("to", property.New(property.Computed)),
		args(map[string]any{"from": 0}),
	} {
		result, err := server.Invoke(p.InvokeRequest{Token: "convex:index:listAuditLogEvents", Args: input})
		if err == nil && len(result.Failures) == 0 {
			t.Fatal("invalid audit range/filter accepted")
		}
	}
	if len(fixture.Records()) != 0 {
		t.Fatal("invalid audit inputs reached API")
	}
	body := strings.Replace(auditEventsJSON, `"teamId":1`, `"teamId":2`, 1)
	fixture.Handle(http.MethodGet, "/v1/teams/1/list_audit_log_events", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	})
	for _, value := range []string{body, strings.Replace(auditEventsJSON, `"kind":"system"`, `"kind":"other"`, 1), `{"items":[],"pagination":{"hasMore":true}}`} {
		body = value
		result, err := server.Invoke(p.InvokeRequest{Token: "convex:index:listAuditLogEvents", Args: args(map[string]any{"from": 0, "to": 100})})
		if err == nil || result.Return.Len() != 0 || strings.Contains(err.Error(), "audit-query-secret-sentinel") {
			t.Fatal("wrong-scope/undeclared/incomplete audit results accepted or leaked")
		}
	}
}

func TestAuditRequestOnlyActionsKeepStrictResponseContract(t *testing.T) {
	fixture := testutil.NewAPI(t)
	body := `{"items":[],"pagination":{"hasMore":false}}`
	fixture.Handle(http.MethodGet, "/v1/teams/1/list_audit_log_events", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Query().Get("action"), "deployment:backups:") {
			t.Error("audit action filter was not serialized")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	})
	server := protocol(t, fixture, "query-fixture-token", "1")
	for _, action := range []string{"deployment:backups:configurePeriodic", "deployment:backups:disablePeriodic"} {
		input := args(map[string]any{"from": 0, "to": 100, "action": action})
		result, err := server.Invoke(p.InvokeRequest{Token: "convex:index:listAuditLogEvents", Args: input})
		if err != nil || len(result.Failures) != 0 {
			t.Fatal("declared request-only audit filter was rejected")
		}
		body = strings.Replace(auditEventsJSON, `"action":"team:create"`, `"action":"`+action+`"`, 1)
		result, err = server.Invoke(p.InvokeRequest{Token: "convex:index:listAuditLogEvents", Args: input})
		if err == nil || result.Return.Len() != 0 {
			t.Fatal("pinned audit response action enum was weakened")
		}
		body = `{"items":[],"pagination":{"hasMore":false}}`
	}
}
