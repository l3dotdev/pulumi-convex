package functions_test

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	convex "github.com/l3dev/pulumi-convex/provider/internal/provider"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/integration"
	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

const projectJSON = `{"id":9007199254740993,"teamId":1,"teamSlug":"fixture-team","name":"Fixture","slug":"app","createTime":100,"tags":["prod","ci"],"prodDeploymentName":"cloud","devDeploymentName":"local","prodDeploymentReference":"production","devDeploymentReference":null}`
const cloudJSON = `{"id":9223372036854775807,"name":"cloud","projectId":9007199254740993,"creator":9007199254740993,"createTime":100,"lastDeployTime":200,"expiresAt":300,"deploymentType":"prod","reference":"production","region":"aws-eu-west-1","isDefault":true,"deploymentUrl":"https://cloud.eu-west-1.convex.cloud","class":"s16","kind":"cloud","dashboardEditConfirmation":false,"sendLogsToClient":null,"previewIdentifier":null}`
const localJSON = `{"name":"local","projectId":9007199254740993,"creator":0,"createTime":101,"deploymentType":"dev","port":3210,"deviceName":"fixture-device","isActive":false,"kind":"local","previewIdentifier":null}`
const deletedProjectJSON = `{"id":9007199254740993,"name":"Deleted","slug":"deleted-app","deletedAt":200,"recoverableUntil":604800200}`
const deletedDeploymentJSON = `{"id":9223372036854775807,"name":"deleted-cloud","deploymentType":"preview","reference":"old/preview","isDefault":false,"creator":0,"deletedAt":200,"recoverableUntil":604800200,"unrecoverableReason":"previewDeployment"}`
const paginationJSON = `"pagination":{"hasMore":true,"nextCursor":"next+/=&?"}`

func args(values map[string]any) property.Map {
	result := property.NewMap(nil)
	for key, value := range values {
		switch value := value.(type) {
		case string:
			result = result.Set(key, property.New(value))
		case bool:
			result = result.Set(key, property.New(value))
		case int:
			result = result.Set(key, property.New(float64(value)))
		case []string:
			items := make([]property.Value, len(value))
			for index, item := range value {
				items[index] = property.New(item)
			}
			result = result.Set(key, property.New(items))
		}
	}
	return result
}

func protocol(t *testing.T, fixture *testutil.API, token, team string) integration.Server {
	t.Helper()
	provider, err := convex.New()
	if err != nil {
		t.Fatal(err)
	}
	server := testutil.Protocol(t, provider)
	if err := server.Configure(p.ConfigureRequest{Args: args(map[string]any{
		"accessToken": token, "endpoint": fixture.URL(), "teamId": team, "maxRetries": 0, "insecureDevelopment": true,
	})}); err != nil {
		t.Fatal(err)
	}
	return server
}

type discoveryCase struct {
	name, path, body string
	input            property.Map
	query            url.Values
	assert           func(*testing.T, property.Map)
}

func assertProject(t *testing.T, result property.Map) {
	t.Helper()
	if result.Get("projectId").AsString() != "9007199254740993" || result.Get("teamId").AsString() != "1" ||
		result.Get("prodDeploymentReference").AsString() != "production" || !result.Get("devDeploymentReference").IsNull() ||
		result.Get("tags").AsArray().Len() != 2 {
		t.Fatal("project discovery lost identity precision or available metadata")
	}
}

func assertCloud(t *testing.T, result property.Map) {
	t.Helper()
	cloud := result.Get("cloud").AsMap()
	if result.Get("kind").AsString() != "cloud" || !result.Get("local").IsNull() ||
		cloud.Get("deploymentId").AsString() != "9223372036854775807" || result.Get("creatorId").AsString() != "9007199254740993" ||
		cloud.Get("deploymentUrl").AsString() != "https://cloud.eu-west-1.convex.cloud" ||
		cloud.Get("dashboardEditConfirmation").AsBool() || !cloud.Get("sendLogsToClient").IsNull() ||
		cloud.Get("lastDeployTime").AsNumber() != 200 || cloud.Get("expiresAt").AsNumber() != 300 {
		t.Fatal("cloud query lost variant metadata, precision, settings, or authoritative URL")
	}
}

func assertLocal(t *testing.T, result property.Map) {
	t.Helper()
	local := result.Get("local").AsMap()
	if result.Get("kind").AsString() != "local" || !result.Get("cloud").IsNull() || result.Get("creatorId").AsString() != "0" ||
		local.Get("port").AsNumber() != 3210 || local.Get("deviceName").AsString() != "fixture-device" || local.Get("isActive").AsBool() {
		t.Fatal("local record was converted into cloud metadata or lost local-specific fields")
	}
}

func first(assert func(*testing.T, property.Map)) func(*testing.T, property.Map) {
	return func(t *testing.T, result property.Map) {
		t.Helper()
		assert(t, result.Get("items").AsArray().Get(0).AsMap())
	}
}

func discoveryCases() []discoveryCase {
	return []discoveryCase{
		{name: "getProject", path: "/v1/projects/9007199254740993", body: projectJSON, input: args(map[string]any{"projectId": "9007199254740993"}), assert: assertProject},
		{name: "getProjectBySlug", path: "/v1/teams/fixture-team/projects/app", body: projectJSON, input: args(map[string]any{"teamIdOrSlug": "fixture-team", "projectSlug": "app"}), assert: assertProject},
		{name: "listProjects", path: "/v1/teams/1/projects", body: `{"items":[` + projectJSON + `],` + paginationJSON + `}`,
			input: args(map[string]any{"query": "app & ci", "tags": []string{"prod", "ci"}, "cursor": "previous+/=&?", "limit": 2}),
			query: url.Values{"q": {"app & ci"}, "tag": {"prod", "ci"}, "cursor": {"previous+/=&?"}, "limit": {"2"}}, assert: first(assertProject)},
		{name: "listProjectTags", path: "/v1/teams/1/list_project_tags", body: `{"items":[{"name":"prod"}],` + paginationJSON + `}`,
			input: args(map[string]any{"cursor": "previous+/=&?", "limit": 1}), query: url.Values{"cursor": {"previous+/=&?"}, "limit": {"1"}},
			assert: func(t *testing.T, result property.Map) {
				if result.Get("items").AsArray().Get(0).AsMap().Get("name").AsString() != "prod" {
					t.Fatal("lost tag metadata")
				}
			}},
		{name: "listDeletedProjects", path: "/v1/teams/1/list_deleted_projects", body: `{"items":[` + deletedProjectJSON + `],` + paginationJSON + `}`,
			input: args(map[string]any{"cursor": "previous+/=&?", "limit": 100}), query: url.Values{"cursor": {"previous+/=&?"}, "limit": {"100"}},
			assert: func(t *testing.T, result property.Map) {
				item := result.Get("items").AsArray().Get(0).AsMap()
				if item.Get("projectId").AsString() != "9007199254740993" || item.Get("recoverableUntil").AsNumber() != 604800200 {
					t.Fatal("lost deleted project metadata")
				}
			}},
		{name: "getDeployment", path: "/v1/deployments/cloud", body: cloudJSON, input: args(map[string]any{"deploymentName": "cloud"}), assert: assertCloud},
		{name: "getProjectDeployment", path: "/v1/projects/9007199254740993/deployment", body: cloudJSON,
			input: args(map[string]any{"projectId": "9007199254740993", "reference": "feature/a & b", "defaultProd": false}),
			query: url.Values{"reference": {"feature/a & b"}, "defaultProd": {"false"}}, assert: assertCloud},
		{name: "getProjectDeploymentBySlug", path: "/v1/teams/fixture-team/projects/app/deployment", body: localJSON,
			input: args(map[string]any{"teamIdOrSlug": "fixture-team", "projectSlug": "app", "defaultDev": true}), query: url.Values{"defaultDev": {"true"}}, assert: assertLocal},
		{name: "listProjectDeployments", path: "/v1/projects/9007199254740993/list_deployments", body: `[` + cloudJSON + `,` + localJSON + `]`,
			input: args(map[string]any{"projectId": "9007199254740993", "includeLocal": true, "isDefault": false, "deploymentType": "dev"}),
			query: url.Values{"includeLocal": {"true"}, "isDefault": {"false"}, "deploymentType": {"dev"}},
			assert: func(t *testing.T, result property.Map) {
				items := result.Get("items").AsArray()
				assertCloud(t, items.Get(0).AsMap())
				assertLocal(t, items.Get(1).AsMap())
			}},
		{name: "listTeamDeployments", path: "/v1/teams/1/list_deployments", body: `{"items":[` + cloudJSON + `],` + paginationJSON + `}`,
			input: args(map[string]any{"cursor": "previous+/=&?", "limit": 3, "sortBy": "lastDeployTime", "sortOrder": "desc", "deploymentType": "prod", "query": "cloud & 1", "projectId": "9007199254740993", "creatorId": "0", "isDefault": false}),
			query: url.Values{"cursor": {"previous+/=&?"}, "limit": {"3"}, "sortBy": {"lastDeployTime"}, "sortOrder": {"desc"}, "deploymentType": {"prod"}, "q": {"cloud & 1"}, "projectId": {"9007199254740993"}, "creator": {"0"}, "isDefault": {"false"}}, assert: first(assertCloud)},
		{name: "listLocalDeployments", path: "/v1/teams/1/list_local_deployments", body: `{"items":[` + localJSON + `]}`, input: args(nil), assert: first(assertLocal)},
		{name: "listDeletedDeployments", path: "/v1/projects/9007199254740993/list_deleted_deployments", body: `{"items":[` + deletedDeploymentJSON + `],` + paginationJSON + `}`,
			input: args(map[string]any{"projectId": "9007199254740993", "limit": 99}), query: url.Values{"limit": {"99"}},
			assert: func(t *testing.T, result property.Map) {
				item := result.Get("items").AsArray().Get(0).AsMap()
				if item.Get("deploymentId").AsString() != "9223372036854775807" || item.Get("creatorId").AsString() != "0" || item.Get("unrecoverableReason").AsString() != "previewDeployment" {
					t.Fatal("lost deleted deployment variant/reason metadata")
				}
			}},
		{name: "listDeploymentClasses", path: "/v1/teams/1/list_deployment_classes", body: `{"items":[{"type":"s16","available":false}]}`, input: args(nil),
			assert: func(t *testing.T, result property.Map) {
				item := result.Get("items").AsArray().Get(0).AsMap()
				if item.Get("type").AsString() != "s16" || item.Get("available").AsBool() {
					t.Fatal("lost unavailable deployment class")
				}
			}},
		{name: "listDeploymentRegions", path: "/v1/teams/1/list_deployment_regions", body: `{"items":[{"name":"aws-eu-west-1","displayName":"Europe","available":false}]}`, input: args(nil),
			assert: func(t *testing.T, result property.Map) {
				item := result.Get("items").AsArray().Get(0).AsMap()
				if item.Get("name").AsString() != "aws-eu-west-1" || item.Get("displayName").AsString() != "Europe" || item.Get("available").AsBool() {
					t.Fatal("lost region availability/display name")
				}
			}},
	}
}

func TestDiscoveryProtocolEveryMappedGETContract(t *testing.T) {
	for _, test := range discoveryCases() {
		t.Run(test.name, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			fixture.Handle(http.MethodGet, test.path, func(w http.ResponseWriter, r *http.Request) {
				want := test.query
				if want == nil {
					want = url.Values{}
				}
				if !reflect.DeepEqual(r.URL.Query(), want) || r.Header.Get("Authorization") != "Bearer query-fixture-token" {
					t.Error("query serialization or provider credential routing changed")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(test.body))
			})
			server := protocol(t, fixture, "query-fixture-token", "1")
			response, err := server.Invoke(p.InvokeRequest{Token: tokens.Type("convex:index:" + test.name), Args: test.input})
			if err != nil || len(response.Failures) != 0 || fixture.WriteCount() != 0 || len(fixture.Records()) != 1 {
				t.Fatalf("read-only contract failed: %v failures=%v", err, response.Failures)
			}
			test.assert(t, response.Return)
			if page := response.Return.Get("pagination"); !page.IsNull() {
				if !page.AsMap().Get("hasMore").AsBool() || page.AsMap().Get("nextCursor").AsString() != "next+/=&?" {
					t.Fatal("page metadata was dropped or rewritten")
				}
			}
		})
	}
}

func TestDiscoveryProtocolFailuresAreNeverEmptySuccess(t *testing.T) {
	for _, test := range discoveryCases() {
		t.Run(test.name, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			status := http.StatusForbidden
			body := `{"code":"Forbidden","message":"query-secret-sentinel"}`
			fixture.Handle(http.MethodGet, test.path, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(body))
			})
			server := protocol(t, fixture, "query-fixture-token", "1")
			for _, code := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusServiceUnavailable, http.StatusOK, http.StatusCreated} {
				status = code
				response, err := server.Invoke(p.InvokeRequest{Token: tokens.Type("convex:index:" + test.name), Args: test.input})
				if err == nil || response.Return.Len() != 0 || strings.Contains(err.Error(), "query-secret-sentinel") || strings.Contains(err.Error(), "query-fixture-token") {
					t.Fatal("failed/malformed query returned empty success or exposed raw diagnostics")
				}
			}
			if fixture.WriteCount() != 0 || len(fixture.Records()) != 5 {
				t.Fatal("query failure made hidden calls or writes")
			}
		})
	}
}

func TestDiscoveryProtocolSelectorValidationAndUnknowns(t *testing.T) {
	fixture := testutil.NewAPI(t)
	server := protocol(t, fixture, "query-fixture-token", "1")
	for _, test := range []struct {
		name  string
		input property.Map
	}{
		{"getProject", args(map[string]any{"projectId": "01"})},
		{"getProject", args(map[string]any{"projectId": "9223372036854775808"})},
		{"getProjectBySlug", args(map[string]any{"teamIdOrSlug": "team", "projectSlug": "../app"})},
		{"getDeployment", args(map[string]any{"deploymentName": "bad?name"})},
		{"getProjectDeployment", args(map[string]any{"projectId": "0"})},
		{"getProjectDeployment", args(map[string]any{"projectId": "0", "defaultProd": false, "defaultDev": false})},
		{"getProjectDeployment", args(map[string]any{"projectId": "0", "defaultProd": true, "defaultDev": true})},
		{"getProjectDeployment", args(map[string]any{"projectId": "0", "reference": "prod", "defaultProd": true})},
		{"getProjectDeploymentBySlug", args(map[string]any{"teamIdOrSlug": "team", "projectSlug": "app", "reference": "dev", "defaultDev": true})},
		{"listProjects", args(map[string]any{"teamId": "-1"})},
		{"listProjects", args(map[string]any{"limit": 0})},
		{"listProjects", args(nil).Set("limit", property.New(1.5))},
		{"listProjectTags", args(map[string]any{"limit": 101})},
		{"listDeletedProjects", args(map[string]any{"cursor": ""})},
		{"listProjects", args(map[string]any{"tags": []string{""}})},
		{"listTeamDeployments", args(map[string]any{"sortBy": "invented"})},
		{"listTeamDeployments", args(map[string]any{"sortOrder": "invented"})},
		{"listTeamDeployments", args(map[string]any{"creatorId": "01"})},
		{"listTeamDeployments", args(map[string]any{"projectId": "-1"})},
		{"listTeamDeployments", args(map[string]any{"deploymentType": "invented"})},
		{"listProjectDeployments", args(map[string]any{"projectId": "0", "deploymentType": "invented"})},
		{"listDeletedDeployments", args(map[string]any{"projectId": "0", "limit": -1})},
		{"listProjects", args(nil).Set("teamId", property.New(property.Computed))},
		{"getProjectDeployment", args(map[string]any{"projectId": "0", "defaultProd": true}).Set("reference", property.New(property.Computed))},
	} {
		response, err := server.Invoke(p.InvokeRequest{Token: tokens.Type("convex:index:" + test.name), Args: test.input})
		if err == nil && len(response.Failures) == 0 {
			t.Fatalf("%s accepted invalid/unknown selectors", test.name)
		}
	}
	if len(fixture.Records()) != 0 {
		t.Fatal("invalid/unknown query selectors reached the API")
	}
}

func TestDiscoveryProtocolProviderIsolationAndExplicitTeam(t *testing.T) {
	fixture := testutil.NewAPI(t)
	fixture.Handle(http.MethodGet, "/v1/teams/{team}/list_project_tags", func(w http.ResponseWriter, r *http.Request) {
		want := map[string]string{"1": "first-token", "2": "second-token", "0": "first-token"}[r.PathValue("team")]
		if want == "" || r.Header.Get("Authorization") != "Bearer "+want {
			t.Error("provider token/default leaked between instances")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[],"pagination":{"hasMore":false,"nextCursor":null}}`))
	})
	first := protocol(t, fixture, "first-token", "1")
	second := protocol(t, fixture, "second-token", "2")
	for _, call := range []struct {
		server integration.Server
		input  property.Map
	}{{first, args(nil)}, {second, args(nil)}, {first, args(map[string]any{"teamId": "0"})}} {
		result, err := call.server.Invoke(p.InvokeRequest{Token: "convex:index:listProjectTags", Args: call.input})
		if err != nil || len(result.Failures) != 0 || result.Return.Get("items").AsArray().Len() != 0 || result.Return.Get("pagination").AsMap().Get("hasMore").AsBool() {
			t.Fatal("provider-routed empty page failed")
		}
	}
}

func TestDiscoveryProtocolIncompletePagesAndWrongIdentitiesFailClosed(t *testing.T) {
	for _, test := range []struct {
		name, body string
		input      property.Map
	}{
		{"listProjects", `{"items":[],"pagination":{"hasMore":true}}`, args(nil)},
		{"listProjectTags", `{"items":[],"pagination":{"hasMore":true,"nextCursor":"same"}}`, args(map[string]any{"cursor": "same"})},
		{"getProject", strings.Replace(projectJSON, `"id":9007199254740993`, `"id":2`, 1), args(map[string]any{"projectId": "9007199254740993"})},
		{"getProjectBySlug", strings.Replace(projectJSON, `"slug":"app"`, `"slug":"other"`, 1), args(map[string]any{"teamIdOrSlug": "fixture-team", "projectSlug": "app"})},
		{"getProjectBySlug", projectJSON, args(map[string]any{"teamIdOrSlug": "other-team", "projectSlug": "app"})},
		{"listProjects", `{"items":[` + strings.Replace(projectJSON, `"teamId":1`, `"teamId":2`, 1) + `],"pagination":{"hasMore":false}}`, args(nil)},
		{"getDeployment", strings.Replace(cloudJSON, `"name":"cloud"`, `"name":"other"`, 1), args(map[string]any{"deploymentName": "cloud"})},
		{"getDeployment", strings.Replace(cloudJSON, `"kind":"cloud"`, `"kind":"unknown"`, 1), args(map[string]any{"deploymentName": "cloud"})},
		{"getProjectDeployment", cloudJSON, args(map[string]any{"projectId": "0", "defaultProd": true})},
		{"listProjectDeployments", `[` + cloudJSON + `]`, args(map[string]any{"projectId": "0"})},
		{"listLocalDeployments", `{"items":[` + cloudJSON + `]}`, args(nil)},
		{"getProject", strings.Replace(projectJSON, `"createTime":100`, `"createTime":9007199254740992`, 1), args(map[string]any{"projectId": "9007199254740993"})},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			// All valid GET paths are registered, but each invocation must
			// still make exactly one request and never recover/retry a read.
			fixture.Handle(http.MethodGet, "/v1/{rest...}", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(test.body))
			})
			server := protocol(t, fixture, "query-fixture-token", "1")
			result, err := server.Invoke(p.InvokeRequest{Token: tokens.Type("convex:index:" + test.name), Args: test.input})
			if err == nil || result.Return.Len() != 0 || len(fixture.Records()) != 1 || fixture.WriteCount() != 0 {
				t.Fatal("incomplete/ambiguous discovery response was accepted")
			}
		})
	}
}
