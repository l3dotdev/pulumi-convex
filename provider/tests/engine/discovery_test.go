//go:build engine

package engine

import (
	"net/http"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/pulumi/pulumi/sdk/v3/go/auto"
)

func TestDiscoveryTypeScriptExampleReadOnlyPreviewApplyAndRouting(t *testing.T) {
	fixture := testutil.NewAPI(t)
	project := `{"id":9007199254740993,"teamId":1,"teamSlug":"fixture-team","name":"Fixture","slug":"app","createTime":100,"tags":[]}`
	cloud := `{"id":9007199254740993,"name":"cloud","projectId":9007199254740993,"creator":0,"createTime":100,"deploymentType":"prod","reference":"production","region":"aws-eu-west-1","isDefault":true,"deploymentUrl":"https://cloud.eu-west-1.convex.cloud","class":"s16","kind":"cloud"}`
	local := `{"name":"local","projectId":9007199254740993,"creator":0,"createTime":100,"deploymentType":"dev","port":3210,"deviceName":"fixture-device","isActive":true,"kind":"local"}`
	pages := `"pagination":{"hasMore":false,"nextCursor":null}`
	bodies := map[string]string{
		"/v1/projects/9007199254740993":                          project,
		"/v1/teams/fixture-team/projects/app":                    project,
		"/v1/deployments/cloud":                                  cloud,
		"/v1/projects/9007199254740993/deployment":               cloud,
		"/v1/teams/fixture-team/projects/app/deployment":         local,
		"/v1/teams/1/projects":                                   `{"items":[` + project + `],` + pages + `}`,
		"/v1/teams/1/list_project_tags":                          `{"items":[] ,` + pages + `}`,
		"/v1/projects/9007199254740993/list_deployments":         `[` + cloud + `,` + local + `]`,
		"/v1/teams/1/list_deployments":                           `{"items":[` + cloud + `],` + pages + `}`,
		"/v1/teams/1/list_local_deployments":                     `{"items":[` + local + `]}`,
		"/v1/teams/1/list_deployment_classes":                    `{"items":[{"type":"s16","available":true}]}`,
		"/v1/teams/1/list_deployment_regions":                    `{"items":[{"name":"aws-eu-west-1","displayName":"Europe","available":true}]}`,
		"/v1/teams/1/list_deleted_projects":                      `{"items":[],` + pages + `}`,
		"/v1/projects/9007199254740993/list_deleted_deployments": `{"items":[],` + pages + `}`,
	}
	for path, body := range bodies {
		fixture.Handle(http.MethodGet, path, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer engine-fixture-token" {
				t.Error("SDK discovery did not route the explicitly selected provider credential")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		})
	}
	harness := typeScriptExampleHarness(t, fixture, "discovery", auto.ConfigMap{
		"teamIdOrSlug": {Value: "fixture-team"}, "projectSlug": {Value: "app"}, "deploymentName": {Value: "cloud"},
	})
	preview, err := harness.stack.Preview(t.Context())
	if err != nil || fixture.WriteCount() != 0 {
		t.Fatalf("SDK read-only discovery preview failed/mutated: %v", err)
	}
	seen := map[string]bool{}
	for _, record := range fixture.Records() {
		seen[record.Path] = true
	}
	if len(seen) != len(bodies) {
		t.Fatal("known-input SDK discovery preview did not evaluate every GET")
	}
	applied, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 0 {
		t.Fatalf("SDK read-only discovery apply failed/mutated: %v", err)
	}
	projectResult, ok := applied.Outputs["project"].Value.(map[string]any)
	if !ok || projectResult["projectId"] != "9007199254740993" || applied.Outputs["deploymentAddress"].Value != "https://cloud.eu-west-1.convex.cloud" {
		t.Fatal("SDK discovery outputs lost ID precision or authoritative URL")
	}
	localResult, ok := applied.Outputs["defaultDevelopment"].Value.(map[string]any)
	if !ok || localResult["kind"] != "local" || localResult["cloud"] != nil {
		t.Fatal("SDK discovery cloud/local variant changed")
	}
	before := fixture.WriteCount()
	if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("unchanged read-only discovery apply wrote remotely")
	}
	if _, err := harness.stack.Destroy(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("discovery destroy performed a remote mutation")
	}
	assertNoSecret(t, preview.StdOut, preview.StdErr, applied.StdOut, applied.StdErr)
}
