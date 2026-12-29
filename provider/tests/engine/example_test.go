//go:build engine

package engine

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/oapi-codegen/nullable"
	"github.com/pulumi/pulumi/sdk/v3/go/auto"
	"github.com/pulumi/pulumi/sdk/v3/go/common/workspace"
)

func TestCustomRolesTypeScriptExampleCreateAndImportPreviews(t *testing.T) {
	for _, mode := range []string{"create", "import"} {
		t.Run(mode, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			remote := testutil.AttachCustomRoles(t, fixture)
			config := auto.ConfigMap{"resource": {Value: "project:slug=example"}}
			if mode == "import" {
				var statements []api.RoleStatement
				if err := json.Unmarshal([]byte(`[
					{"effect":"allow","actions":["project:view","deployment:view"],"resource":"project:slug=example"},
					{"effect":"deny","actions":["deployment:data:write"],"resource":"project:slug=example"}
				]`), &statements); err != nil {
					t.Fatal(err)
				}
				remote.Items = []api.CustomRoleResponse{
					{ID: 0, TeamID: 1, Name: "unrelated", CreateTime: 100, Statements: []api.RoleStatement{}},
					{ID: 9, TeamID: 1, Name: "Metadata reader", CreateTime: 100, Statements: statements},
				}
				config["roleImportId"] = auto.ConfigValue{Value: "v1/custom-role/1/9"}
			}
			harness := typeScriptExampleHarness(t, fixture, "custom-roles", config)
			planned, err := harness.stack.Preview(t.Context())
			if err != nil || fixture.WriteCount() != 0 {
				t.Fatalf("role example %s preview failed or mutated API: %v", mode, err)
			}
			assertNoSecret(t, planned.StdOut, planned.StdErr)
		})
	}
}

func typeScriptExampleHarness(t *testing.T, fixture *testutil.API, directory string, config auto.ConfigMap) *harness {
	return typeScriptExampleHarnessWithPlugin(t, fixture, directory, config, "./cmd/pulumi-resource-convex")
}

func typeScriptExampleHarnessWithPlugin(t *testing.T, fixture *testutil.API, directory string, config auto.ConfigMap, pluginPackage string) *harness {
	t.Helper()
	harness := newHarnessWithPlugin(t, fixture, nil, pluginPackage)
	settings, err := harness.stack.Workspace().ProjectSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings.Runtime = workspace.NewProjectRuntimeInfo("nodejs", nil)
	settings.Main, err = filepath.Abs(filepath.Join("..", "..", "..", "examples", directory))
	if err != nil {
		t.Fatal(err)
	}
	if err := harness.stack.Workspace().SaveProjectSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	values := auto.ConfigMap{
		string(settings.Name) + ":accessToken":         {Value: "engine-fixture-token", Secret: true},
		string(settings.Name) + ":teamId":              {Value: "1"},
		string(settings.Name) + ":endpoint":            {Value: fixture.URL()},
		string(settings.Name) + ":insecureDevelopment": {Value: "true"},
		string(settings.Name) + ":protect":             {Value: "false"},
	}
	for key, value := range config {
		values[string(settings.Name)+":"+key] = value
	}
	if err := harness.stack.SetAllConfig(t.Context(), values); err != nil {
		t.Fatal(err)
	}
	return harness
}

func TestCredentialRotationTypeScriptExampleCreateAndImportPreviews(t *testing.T) {
	for _, mode := range []string{"create", "import"} {
		t.Run(mode, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			config := auto.ConfigMap{
				"expiresAt": {Value: "4102444800000"}, "createPersonalToken": {Value: "true"}, "createTeamToken": {Value: "true"},
			}
			if mode == "import" {
				deploy := attachKeyEngineFixture(t, fixture, false)
				preview := attachKeyEngineFixture(t, fixture, true)
				personal := attachAccessTokenEngineFixture(t, fixture, false)
				team := attachAccessTokenEngineFixture(t, fixture, true)
				expiry := nullable.NewNullableWithValue(int64(4102444800000))
				deploy.records = []api.PlatformDeployKeyResponse{{ID: 9, Name: "existing-key", CreationTime: 100, ExpiresAt: expiry,
					AllowedActions: []api.PlatformDeployKeyResponseAllowedActions{api.PlatformDeployKeyResponseAllowedActionsDeploymentDeploy}}}
				preview.records = []api.PlatformDeployKeyResponse{{ID: 9, Name: "existing-preview", CreationTime: 100, ExpiresAt: expiry, AllowedActions: []api.PlatformDeployKeyResponseAllowedActions{}}}
				personal.items = []api.PersonalAccessTokenResponse{{ID: 9, Name: "existing-personal", CreationTime: 100, ExpiresAt: expiry}}
				team.items = []api.PersonalAccessTokenResponse{{ID: 9, Name: "existing-team", CreationTime: 100, ExpiresAt: expiry}}
				config["projectId"], config["deploymentName"] = auto.ConfigValue{Value: "1"}, auto.ConfigValue{Value: "cloud"}
				for key, value := range map[string]string{
					"deployKeyImportId": "v1/deploy-key/cloud/9", "deployKeyName": "existing-key",
					"previewKeyImportId": "v1/preview-key/1/9", "previewKeyName": "existing-preview",
					"personalTokenImportId": "9", "personalTokenName": "existing-personal",
					"teamTokenImportId": "v1/team-token/1/9", "teamTokenName": "existing-team",
				} {
					config[key] = auto.ConfigValue{Value: value}
				}
			}
			harness := typeScriptExampleHarness(t, fixture, "credential-rotation", config)
			planned, err := harness.stack.Preview(t.Context())
			if err != nil || fixture.WriteCount() != 0 {
				t.Fatalf("credential example %s preview failed or mutated API: %v", mode, err)
			}
			assertNoSecret(t, planned.StdOut, planned.StdErr)
		})
	}
}

func TestProjectDeploymentTypeScriptExamplePreview(t *testing.T) {
	fixture, _, _ := deploymentEngineFixture(t)
	harness := typeScriptExampleHarness(t, fixture, "project-deployment", nil)
	preview, err := harness.stack.Preview(t.Context())
	if err != nil || fixture.WriteCount() != 0 {
		t.Fatalf("generated-SDK TypeScript example preview mutated API or failed: %v", err)
	}
	assertNoSecret(t, preview.StdOut, preview.StdErr)
}

func TestConfigurationTypeScriptExampleCreateAndImportPreviews(t *testing.T) {
	for _, mode := range []string{"create", "import"} {
		t.Run(mode, func(t *testing.T) {
			fixture, deployments, projects := deploymentEngineFixture(t)
			variables := variableEngineFixture(t, fixture)
			domains := domainEngineFixture(t, fixture)
			config := auto.ConfigMap{
				"defaultValue": {Value: "configuration-example-secret", Secret: true},
				"domain":       {Value: "api.example.test"},
			}
			if mode == "create" {
				config["applyToExistingDeployments"] = auto.ConfigValue{Value: "true"}
			} else {
				projects.exists = true
				projects.project = api.ProjectResponse{ID: 123, TeamID: 1, TeamSlug: "team", Name: "Pulumi configuration example", Slug: "fixture", Tags: []string{}, CreateTime: 100}
				deployments.clouds["existing-cloud"] = api.PlatformDeploymentResponse0{
					ID: 1, ProjectID: 123, Name: "existing-cloud", Kind: api.PlatformDeploymentResponse0Kind("cloud"), DeploymentType: api.DeploymentTypeProd,
					Class: "standard", Region: api.RegionName("aws-eu-west-1"), Reference: "configuration", IsDefault: false, CreateTime: 100,
					DeploymentURL: "https://existing-cloud.eu-west-1.fixture.invalid",
				}
				variables.values[variableKey{123, api.DeploymentTypeProd, "EXAMPLE_API_TOKEN"}] = "configuration-example-secret"
				domains.domains = []api.PlatformCustomDomainResponse{{CreationTime: 100, DeploymentName: "existing-cloud", RequestDestination: api.ConvexCloud, Domain: "api.example.test"}}
				config["projectImportId"] = auto.ConfigValue{Value: "123"}
				config["defaultVariableImportId"] = auto.ConfigValue{Value: "v1/default-variable/123/prod/EXAMPLE_API_TOKEN"}
				config["deploymentImportName"] = auto.ConfigValue{Value: "existing-cloud"}
				config["domainImportId"] = auto.ConfigValue{Value: "v1/domain/existing-cloud/convexCloud/api.example.test"}
			}
			harness := typeScriptExampleHarness(t, fixture, "configuration", config)
			result, err := harness.stack.Preview(t.Context())
			if err != nil || fixture.WriteCount() != 0 {
				t.Fatalf("configuration example %s preview failed or mutated API: %v", mode, err)
			}
			assertNoSecret(t, result.StdOut, result.StdErr)
			for _, text := range []string{result.StdOut, result.StdErr} {
				if strings.Contains(text, "configuration-example-secret") {
					t.Fatal("configuration example preview exposed default value")
				}
			}
		})
	}
}
