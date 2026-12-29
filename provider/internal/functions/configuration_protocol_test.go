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

const deployKeyJSON = `{"id":9223372036854775807,"name":"existing-key","creationTime":100,"lastUsedTime":200,"expiresAt":300,"creator":0,"managedBy":{"oauthApp":"reviewed-app"},"allowedActions":["deployment:deploy","deployment:data:view"]}`
const personalTokenJSON = `{"id":9007199254740993,"name":"personal-metadata","creationTime":100,"lastUsedTime":null,"expiresAt":200,"ssoTeamId":0}`
const teamTokenJSON = `{"id":9223372036854775807,"name":"team-metadata","creationTime":100,"lastUsedTime":200,"expiresAt":null,"creator":9007199254740993}`
const teamDetailsJSON = `{"id":9007199254740993,"teamId":0,"name":"active-team","createTime":100,"type":"teamToken"}`
const projectDetailsJSON = `{"id":9223372036854775807,"projectId":9007199254740993,"name":"active-project","createTime":200,"type":"projectToken"}`
const roleJSON = `{"id":9007199254740993,"teamId":1,"name":"Reader","description":null,"creator":0,"createTime":100,"statements":[{"effect":"deny","actions":"*","resource":"project:*:deployment:type=prod"},{"effect":"allow","actions":["project:view"],"resource":"project:tag=ci"},{"effect":"allow","actions":[],"resource":"project:tag=none"}]}`
const defaultValuesJSON = `{"items":[{"name":"API_VALUE","value":"configuration-query-secret-sentinel","deploymentTypes":["prod","dev"]}],"pagination":{"hasMore":false,"nextCursor":null}}`
const domainsJSON = `{"domains":[{"deploymentName":"cloud","domain":"api.example.test","requestDestination":"convexCloud","creationTime":100,"verificationTime":null},{"deploymentName":"cloud","domain":"site.example.test","requestDestination":"convexSite","creationTime":100,"verificationTime":0}]}`

func configurationCases() []discoveryCase {
	return []discoveryCase{
		{name: "listDeployKeys", path: "/v1/deployments/cloud/list_deploy_keys", body: `[` + deployKeyJSON + `]`, input: args(map[string]any{"deploymentName": "cloud"}),
			assert: func(t *testing.T, result property.Map) {
				info := result.Get("items").AsArray().Get(0).AsMap()
				if info.Get("metadataId").AsString() != "9223372036854775807" || info.Get("creatorId").AsString() != "0" ||
					info.Get("managedBy").AsMap().Get("kind").AsString() != "oauthApp" || info.Get("managedBy").AsMap().Get("oauthApp").AsString() != "reviewed-app" ||
					info.Get("allowedActions").AsArray().Len() != 2 || !info.Get("deployKey").IsNull() {
					t.Fatal("key query lost exact metadata/manager variant or fabricated a secret")
				}
			}},
		{name: "listPreviewDeployKeys", path: "/v1/projects/9007199254740993/list_preview_deploy_keys", body: `{"items":[` + strings.Replace(deployKeyJSON, `{"oauthApp":"reviewed-app"}`, `"vercel"`, 1) + `]}`,
			input: args(map[string]any{"projectId": "9007199254740993", "includeManaged": false}), query: url.Values{"includeManaged": {"false"}},
			assert: func(t *testing.T, result property.Map) {
				info := result.Get("items").AsArray().Get(0).AsMap()
				if info.Get("managedBy").AsMap().Get("kind").AsString() != "vercel" || !info.Get("managedBy").AsMap().Get("oauthApp").IsNull() {
					t.Fatal("Vercel manager variant changed")
				}
			}},
		{name: "listPersonalAccessTokens", path: "/v1/list_personal_access_tokens", body: `{"items":[` + personalTokenJSON + `],` + paginationJSON + `}`,
			input: args(map[string]any{"cursor": "previous+/=&?", "limit": 2}), query: url.Values{"cursor": {"previous+/=&?"}, "limit": {"2"}},
			assert: func(t *testing.T, result property.Map) {
				info := result.Get("items").AsArray().Get(0).AsMap()
				if info.Get("metadataId").AsString() != "9007199254740993" || info.Get("ssoTeamId").AsString() != "0" || !info.Get("creatorId").IsNull() || !info.Get("lastUsedTime").IsNull() || !info.Get("accessToken").IsNull() {
					t.Fatal("personal token metadata visibility/precision changed")
				}
			}},
		{name: "listTeamAccessTokens", path: "/v1/teams/1/list_access_tokens", body: `{"items":[` + teamTokenJSON + `],` + paginationJSON + `}`,
			input: args(map[string]any{"limit": 100}), query: url.Values{"limit": {"100"}},
			assert: func(t *testing.T, result property.Map) {
				info := result.Get("items").AsArray().Get(0).AsMap()
				if info.Get("metadataId").AsString() != "9223372036854775807" || info.Get("creatorId").AsString() != "9007199254740993" || !info.Get("ssoTeamId").IsNull() || !info.Get("expiresAt").IsNull() {
					t.Fatal("team token metadata variant changed")
				}
			}},
		{name: "getTokenDetails", path: "/v1/token_details", body: teamDetailsJSON, input: args(nil),
			assert: func(t *testing.T, result property.Map) {
				if result.Get("type").AsString() != "teamToken" || result.Get("metadataId").AsString() != "9007199254740993" || result.Get("teamId").AsString() != "0" || !result.Get("projectId").IsNull() {
					t.Fatal("team-token details lost declared variant")
				}
			}},
		{name: "listCustomDomains", path: "/v1/deployments/cloud/custom_domains", body: domainsJSON, input: args(map[string]any{"deploymentName": "cloud"}),
			assert: func(t *testing.T, result property.Map) {
				values := result.Get("domains").AsArray()
				pending, verified := values.Get(0).AsMap(), values.Get(1).AsMap()
				if pending.Get("verified").AsBool() || !pending.Get("verificationTime").IsNull() || !verified.Get("verified").AsBool() ||
					verified.Get("verificationTime").AsNumber() != 0 || verified.Get("requestDestination").AsString() != "convexSite" {
					t.Fatal("domain query invented verification or lost destination/zero timestamp")
				}
			}},
		{name: "listDefaultEnvironmentVariables", path: "/v1/projects/9007199254740993/list_default_environment_variables", body: defaultValuesJSON,
			input: args(map[string]any{"projectId": "9007199254740993", "name": "API_VALUE", "deploymentType": "prod"}), query: url.Values{"name": {"API_VALUE"}, "deploymentType": {"prod"}},
			assert: func(t *testing.T, result property.Map) {
				info := result.Get("items").AsArray().Get(0).AsMap()
				if !info.Get("value").IsSecret() || info.Get("value").AsString() != "configuration-query-secret-sentinel" || info.Get("deploymentTypes").AsArray().Len() != 2 {
					t.Fatal("default values lost nested runtime secrecy or coalesced type associations")
				}
			}},
		{name: "listCustomRoles", path: "/v1/teams/1/list_custom_roles", body: `{"items":[` + roleJSON + `],` + paginationJSON + `}`,
			input: args(map[string]any{"cursor": "previous+/=&?", "limit": 1}), query: url.Values{"cursor": {"previous+/=&?"}, "limit": {"1"}},
			assert: func(t *testing.T, result property.Map) {
				info := result.Get("items").AsArray().Get(0).AsMap()
				statements := info.Get("statements").AsArray()
				if info.Get("roleId").AsString() != "9007199254740993" || info.Get("creatorId").AsString() != "0" ||
					statements.Get(0).AsMap().Get("effect").AsString() != "deny" || !statements.Get(0).AsMap().Get("allActions").AsBool() ||
					statements.Get(1).AsMap().Get("resource").AsString() != "project:tag=ci" || statements.Get(2).AsMap().Get("actions").AsArray().Len() != 0 ||
					statements.Get(2).AsMap().Get("allActions").Equals(property.New(true)) {
					t.Fatal("role query changed ID, effect/order, resources, or wildcard/list permissions")
				}
			}},
	}
}

func TestConfigurationDiscoveryProtocolEveryGETAndSecretValues(t *testing.T) {
	for _, test := range configurationCases() {
		t.Run(test.name, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			fixture.Handle(http.MethodGet, test.path, func(w http.ResponseWriter, r *http.Request) {
				want := test.query
				if want == nil {
					want = url.Values{}
				}
				if !reflect.DeepEqual(want, r.URL.Query()) || r.Header.Get("Authorization") != "Bearer query-fixture-token" {
					t.Error("query scope/filter serialization or provider credential changed")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(test.body))
			})
			server := protocol(t, fixture, "query-fixture-token", "1")
			result, err := server.Invoke(p.InvokeRequest{Token: tokens.Type("convex:index:" + test.name), Args: test.input})
			if err != nil || len(result.Failures) != 0 || len(fixture.Records()) != 1 || fixture.WriteCount() != 0 {
				t.Fatalf("configuration discovery failed contract or performed hidden call/write: %v", err)
			}
			test.assert(t, result.Return)
		})
	}
}

func TestConfigurationDiscoveryFailuresNeverReturnPartialSecretsOrEmptySuccess(t *testing.T) {
	for _, test := range configurationCases() {
		t.Run(test.name, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			status := http.StatusForbidden
			body := `{"code":"Forbidden","message":"configuration-query-secret-sentinel"}`
			fixture.Handle(http.MethodGet, test.path, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(body))
			})
			server := protocol(t, fixture, "query-fixture-token", "1")
			for _, code := range []int{http.StatusForbidden, http.StatusUnauthorized, http.StatusNotFound, http.StatusServiceUnavailable, http.StatusCreated, http.StatusOK} {
				status = code
				result, err := server.Invoke(p.InvokeRequest{Token: tokens.Type("convex:index:" + test.name), Args: test.input})
				if err == nil || result.Return.Len() != 0 || strings.Contains(err.Error(), "configuration-query-secret-sentinel") || strings.Contains(err.Error(), "query-fixture-token") {
					t.Fatal("failed query leaked response data or fabricated success")
				}
			}
			if fixture.WriteCount() != 0 || len(fixture.Records()) != 6 {
				t.Fatal("query failure changed identity, minted credentials, or hid extra requests")
			}
		})
	}
}

func TestConfigurationDiscoveryRejectsInvalidUnknownAndUnsupportedControls(t *testing.T) {
	fixture := testutil.NewAPI(t)
	server := protocol(t, fixture, "query-fixture-token", "1")
	for _, test := range []struct {
		name  string
		input property.Map
	}{
		{"listDeployKeys", args(map[string]any{"deploymentName": "../cloud"})},
		{"listCustomDomains", args(map[string]any{"deploymentName": "cloud%2fsecret"})},
		{"listPreviewDeployKeys", args(map[string]any{"projectId": "01"})},
		{"listPersonalAccessTokens", args(nil).Set("limit", property.New(1.5))},
		{"listTeamAccessTokens", args(map[string]any{"teamId": "-1"})},
		{"listTeamAccessTokens", args(map[string]any{"limit": 101})},
		{"listCustomRoles", args(map[string]any{"limit": 0})},
		{"listDefaultEnvironmentVariables", args(map[string]any{"projectId": "0", "deploymentType": "other"})},
		{"listDefaultEnvironmentVariables", args(map[string]any{"projectId": "0", "name": "bad\nname"})},
		{"listDefaultEnvironmentVariables", args(map[string]any{"projectId": "-1"})},
	} {
		result, err := server.Invoke(p.InvokeRequest{Token: tokens.Type("convex:index:" + test.name), Args: test.input})
		if err == nil && len(result.Failures) == 0 {
			t.Fatalf("%s accepted invalid query inputs", test.name)
		}
	}
	for _, test := range configurationCases() {
		input := test.input.Set("unknownPrerequisite", property.New(property.Computed))
		result, err := server.Invoke(p.InvokeRequest{Token: tokens.Type("convex:index:" + test.name), Args: input})
		if err == nil && len(result.Failures) == 0 {
			t.Fatal("unknown direct invoke executed")
		}
	}
	if len(fixture.Records()) != 0 {
		t.Fatal("invalid/unknown query reached API")
	}
}

func TestConfigurationDiscoveryVariantPaginationAndAssociationFailures(t *testing.T) {
	for _, test := range []struct {
		name, body string
		input      property.Map
	}{
		{"getTokenDetails", projectDetailsJSON, args(nil)},
		{"getTokenDetails", strings.Replace(teamDetailsJSON, `"teamToken"`, `"other"`, 1), args(nil)},
		{"listCustomDomains", strings.Replace(domainsJSON, `"deploymentName":"cloud"`, `"deploymentName":"other"`, 1), args(map[string]any{"deploymentName": "cloud"})},
		{"listDefaultEnvironmentVariables", strings.Replace(defaultValuesJSON, `"hasMore":false`, `"hasMore":true`, 1), args(map[string]any{"projectId": "0"})},
		{"listCustomRoles", `{"items":[` + strings.Replace(roleJSON, `"teamId":1`, `"teamId":2`, 1) + `],"pagination":{"hasMore":false}}`, args(nil)},
		{"listCustomRoles", `{"items":[],"pagination":{"hasMore":true}}`, args(nil)},
		{"listPersonalAccessTokens", `{"items":[],"pagination":{"hasMore":true,"nextCursor":"same"}}`, args(map[string]any{"cursor": "same"})},
		{"listTeamAccessTokens", `{"items":[],"pagination":{"hasMore":true}}`, args(nil)},
		{"listDeployKeys", `[` + strings.Replace(deployKeyJSON, `"creationTime":100`, `"creationTime":9007199254740992`, 1) + `]`, args(map[string]any{"deploymentName": "cloud"})},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			fixture.Handle(http.MethodGet, "/v1/{rest...}", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(test.body))
			})
			server := protocol(t, fixture, "query-fixture-token", "1")
			result, err := server.Invoke(p.InvokeRequest{Token: tokens.Type("convex:index:" + test.name), Args: test.input})
			if test.body == projectDetailsJSON {
				if err != nil || result.Return.Get("type").AsString() != "projectToken" || result.Return.Get("projectId").AsString() != "9007199254740993" || !result.Return.Get("teamId").IsNull() {
					t.Fatal("project-token detail variant changed")
				}
			} else if err == nil || result.Return.Len() != 0 || strings.Contains(err.Error(), "configuration-query-secret-sentinel") {
				t.Fatal("ambiguous/incomplete configuration read succeeded or leaked secrets")
			}
			if len(fixture.Records()) != 1 || fixture.WriteCount() != 0 {
				t.Fatal("configuration read added a hidden request/mutation")
			}
		})
	}
}
