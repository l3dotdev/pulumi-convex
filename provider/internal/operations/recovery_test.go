package operations

import (
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/oapi-codegen/nullable"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestRecoveryTargetsAndProviderPrerequisites(t *testing.T) {
	for _, scope := range []TeamScope{{}, {TeamID: new("01")}, {TeamID: new("-1")}} {
		if _, err := scopeTeamID(scope); err == nil {
			t.Fatal("invalid/unresolved operation team accepted")
		}
	}
	if value, err := scopeTeamID(TeamScope{TeamID: new("0")}); err != nil || value != 0 {
		t.Fatal("canonical zero team ID rejected")
	}
	for _, name := range []string{"", "..", "a/b", "http://example.test", "a%2fb", "a?b", "bad name"} {
		if validateDeploymentTarget(name) == nil {
			t.Fatal("unsafe deployment target accepted")
		}
	}
	if _, _, err := projectRecoveryTarget(ProjectRecoveryArgs{TeamScope: TeamScope{TeamID: new("0")}, ProjectID: "01"}); err == nil {
		t.Fatal("noncanonical project accepted")
	}
	if _, err := deploymentRecoveryTarget(DeploymentRecoveryArgs{TeamScope: TeamScope{TeamID: new("0")}, DeploymentName: "../bad"}); err == nil {
		t.Fatal("unsafe deployment recovery target accepted")
	}
	if _, err := operationClient(t.Context()); err == nil {
		t.Fatal("operation used ambient credentials without configured runtime")
	}
	runtime := configuration.New(func(string) string { return "" })
	if _, err := operationClient(runtime.Context(t.Context())); err == nil {
		t.Fatal("operation used an unconfigured runtime")
	}
	raw := property.NewMap(nil)
	if !teamDefaults(t.Context(), raw).Get("teamId").IsNull() {
		t.Fatal("missing team was invented")
	}
	runtime = configuration.New(func(key string) string {
		if key == "CONVEX_TEAM_ID" {
			return "0"
		}
		return ""
	})
	if teamDefaults(runtime.Context(t.Context()), raw).Get("teamId").AsString() != "0" {
		t.Fatal("team default lost zero ID")
	}
	if teamDefaults(runtime.Context(t.Context()), raw.Set("teamId", property.New("2"))).Get("teamId").AsString() != "2" {
		t.Fatal("provider default overwrote explicit team")
	}
	if _, err := NewProjectRecovery(); err != nil {
		t.Fatal(err)
	}
	if _, err := NewDeploymentRecovery(); err != nil {
		t.Fatal(err)
	}
	if err := executeProjectRecovery(t.Context(), ProjectRecoveryArgs{}, new(ProjectRecoveryState), new(Attempt)); err == nil {
		t.Fatal("direct project callback accepted unresolved scope")
	}
	if err := executeDeploymentRecovery(t.Context(), DeploymentRecoveryArgs{}, new(DeploymentRecoveryState), new(Attempt)); err == nil {
		t.Fatal("direct deployment callback accepted unresolved scope")
	}
	project := ProjectRecoveryArgs{TeamScope: TeamScope{TeamID: new("0")}, ProjectID: "0"}
	if err := executeProjectRecovery(t.Context(), project, new(ProjectRecoveryState), new(Attempt)); err == nil {
		t.Fatal("direct project callback used unconfigured provider")
	}
	deployment := DeploymentRecoveryArgs{TeamScope: TeamScope{TeamID: new("0")}, DeploymentName: "cloud"}
	if err := executeDeploymentRecovery(t.Context(), deployment, new(DeploymentRecoveryState), new(Attempt)); err == nil {
		t.Fatal("direct deployment callback used unconfigured provider")
	}
}

func TestRecoveryObservationRetainsOnlyAuthoritativeSafeMetadata(t *testing.T) {
	for _, remote := range []api.PlatformDeploymentResponse0{
		{ProjectID: -1}, {ID: -1},
		{DeploymentURL: "https://cloud.example.test", ExpiresAt: nullable.NewNullableWithValue(int64(1 << 53))},
		{DeploymentURL: "https://user:pass@cloud.example.test"}, {DeploymentURL: "https://cloud.example.test?secret=value"},
	} {
		if _, err := deploymentRecoveryObservation(remote); err == nil {
			t.Fatal("unsafe/unrelated recovery observation accepted")
		}
	}
	value, err := deploymentRecoveryObservation(api.PlatformDeploymentResponse0{
		ID: 0, ProjectID: 0, DeploymentType: "dev", IsDefault: false, DeploymentURL: "https://cloud.eu-west-1.convex.cloud",
		ExpiresAt: nullable.NewNullableWithValue(int64(0)),
	})
	if err != nil || *value.projectID != "0" || *value.deploymentID != "0" || *value.isDefault || value.expiresAt == nil || *value.expiresAt != 0 {
		t.Fatal("observation lost authoritative zero/false values")
	}
}
