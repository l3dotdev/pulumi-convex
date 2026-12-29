//go:build engine

package engine

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/pulumi/pulumi/sdk/v3/go/auto"
	"github.com/pulumi/pulumi/sdk/v3/go/common/apitype"
)

func TestConfigurationDiscoveryTypeScriptBothFormsProvidersVariantsAndSecrets(t *testing.T) {
	for _, variant := range []string{"teamToken", "projectToken"} {
		t.Run(variant, func(t *testing.T) {
			fixture, details := testutil.NewAPI(t), testutil.NewAPI(t)
			page := `"pagination":{"hasMore":false}`
			key := `{"id":9007199254740993,"name":"key","creationTime":100,"allowedActions":["deployment:deploy"],"managedBy":"agent"}`
			bodies := map[string]string{
				"/v1/teams/1/list_members":                                         `{"items":[{"id":9007199254740993,"email":"member-query-secret@example.test","role":"developer","directoryManaged":false}],"directorySynced":false}`,
				"/v1/teams/1/list_pending_invites":                                 `{"items":[{"email":"invite-query-secret@example.test","expired":false,"role":"developer"}]}`,
				"/v1/teams/1/list_audit_log_events":                                `{"items":[{"teamId":1,"actor":{"kind":"token","token_id":0},"action":"project:create","createTime":1,"metadata":{"id":9223372036854775807,"value":"audit-query-secret-sentinel"}}],` + page + `}`,
				"/v1/deployments/cloud/list_deploy_keys":                           `[` + key + `]`,
				"/v1/projects/9007199254740993/list_preview_deploy_keys":           `{"items":[` + key + `]}`,
				"/v1/list_personal_access_tokens":                                  `{"items":[{"id":9007199254740993,"name":"personal","creationTime":100,"ssoTeamId":0}],` + page + `}`,
				"/v1/teams/1/list_access_tokens":                                   `{"items":[{"id":9007199254740993,"name":"team","creationTime":100,"creator":0}],` + page + `}`,
				"/v1/deployments/cloud/custom_domains":                             `{"domains":[{"domain":"api.example.test","deploymentName":"cloud","creationTime":100,"requestDestination":"convexCloud","verificationTime":null}]}`,
				"/v1/projects/9007199254740993/list_default_environment_variables": `{"items":[{"name":"API_VALUE","value":"configuration-query-secret-sentinel","deploymentTypes":["dev","prod"]}],` + page + `}`,
				"/v1/teams/1/list_custom_roles":                                    `{"items":[{"id":9007199254740993,"teamId":1,"name":"role","createTime":100,"statements":[{"effect":"deny","actions":"*","resource":"project:tag=fixture"}]}],` + page + `}`,
			}
			for path, body := range bodies {
				fixture.Handle(http.MethodGet, path, func(w http.ResponseWriter, r *http.Request) {
					if r.Header.Get("Authorization") != "Bearer engine-fixture-token" {
						t.Error("ordinary/Output query used the wrong provider credential")
					}
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(body))
				})
			}
			details.Handle(http.MethodGet, "/v1/token_details", func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer details-query-fixture-token" {
					t.Error("token details used primary provider credentials")
				}
				field := "teamId"
				if variant == "projectToken" {
					field = "projectId"
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":9007199254740993,"` + field + `":0,"name":"active","createTime":100,"type":"` + variant + `"}`))
			})
			harness := typeScriptExampleHarness(t, fixture, "configuration-discovery", auto.ConfigMap{
				"projectId": {Value: "9007199254740993"}, "deploymentName": {Value: "cloud"},
				"detailsEndpoint": {Value: details.URL()}, "detailsAccessToken": {Value: "details-query-fixture-token", Secret: true},
				"auditFrom": {Value: "0"}, "auditTo": {Value: "100"},
			})
			planned, err := harness.stack.Preview(t.Context())
			if err != nil || fixture.WriteCount() != 0 || details.WriteCount() != 0 {
				t.Fatalf("configuration discovery preview failed/mutated: %v", err)
			}
			seen := map[string]bool{}
			for _, record := range fixture.Records() {
				seen[record.Path] = true
			}
			if len(seen) != 10 || len(details.Records()) == 0 {
				t.Fatal("configuration discovery did not evaluate every known-input query")
			}
			applied, err := harness.stack.Up(t.Context())
			if err != nil {
				t.Fatalf("configuration discovery apply failed: %v", err)
			}
			for _, name := range sensitiveQueryExports {
				if !applied.Outputs[name].Secret {
					t.Fatal("sensitive query results lost secret propagation in Promise-wrapped/Output SDK result")
				}
			}
			for _, name := range []string{"detailsPromise", "detailsOutput"} {
				value, ok := applied.Outputs[name].Value.(map[string]any)
				field, absent := "teamId", "projectId"
				if variant == "projectToken" {
					field, absent = "projectId", "teamId"
				}
				if !ok || value["type"] != variant || value["metadataId"] != "9007199254740993" || value[field] != "0" || value[absent] != nil {
					t.Fatal("SDK token-details variant or exact identity changed")
				}
			}
			assertConfigurationQueryCheckpoint(t, harness)
			if _, err := harness.stack.Up(t.Context()); err != nil {
				t.Fatal("unchanged configuration query apply failed")
			}
			if _, err := harness.stack.Destroy(t.Context()); err != nil {
				t.Fatal("configuration query destroy failed")
			}
			if fixture.WriteCount() != 0 || details.WriteCount() != 0 {
				t.Fatal("read-only query lifecycle wrote to Management API")
			}
			for _, text := range []string{planned.StdOut, planned.StdErr, applied.StdOut, applied.StdErr} {
				for _, secret := range querySecretSentinels {
					if strings.Contains(text, secret) {
						t.Fatal("configuration discovery diagnostics exposed secret material")
					}
				}
			}
		})
	}
}

func assertConfigurationQueryCheckpoint(t *testing.T, harness *harness) {
	t.Helper()
	ws := harness.stack.Workspace()
	env := []string{}
	for key, value := range ws.GetEnvVars() {
		env = append(env, key+"="+value)
	}
	output, _, _, err := installedPulumi(t).Run(t.Context(), ws.WorkDir(), nil, nil, nil, env, "stack", "export", "--stack", harness.stack.Name())
	if err != nil {
		t.Fatal("could not export encrypted configuration-query checkpoint")
	}
	for _, secret := range querySecretSentinels {
		if strings.Contains(output, secret) {
			t.Fatal("configuration-query checkpoint contains plaintext secret material")
		}
	}
	var deployment apitype.UntypedDeployment
	if err := json.Unmarshal([]byte(output), &deployment); err != nil {
		t.Fatal(err)
	}
	var checkpoint apitype.DeploymentV3
	if err := json.Unmarshal(deployment.Deployment, &checkpoint); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, resource := range checkpoint.Resources {
		if resource.Type != "pulumi:pulumi:Stack" {
			continue
		}
		found = true
		for _, name := range sensitiveQueryExports {
			value, ok := resource.Outputs[name].(map[string]any)
			if !ok || value["ciphertext"] == nil {
				t.Fatal("configuration query exports lack encrypted secret envelopes")
			}
		}
	}
	if !found {
		t.Fatal("configuration-query stack checkpoint missing")
	}
}

var sensitiveQueryExports = []string{"defaultsPromise", "defaultsOutput", "membersPromise", "membersOutput", "invitationsPromise", "invitationsOutput", "auditPromise", "auditOutput"}
var querySecretSentinels = []string{"configuration-query-secret-sentinel", "engine-fixture-token", "details-query-fixture-token", "member-query-secret@example.test", "invite-query-secret@example.test", "audit-query-secret-sentinel"}
