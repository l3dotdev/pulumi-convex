package provider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/releaseconfig"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	p "github.com/pulumi/pulumi-go-provider"
)

func TestNew(t *testing.T) {
	t.Parallel()

	if _, err := New(); err != nil {
		t.Fatalf("construct provider without credentials: %v", err)
	}
}

func TestProviderRejectsMismatchedCandidateVersion(t *testing.T) {
	prior := version.Version
	version.Version = "0.0.0"
	defer func() { version.Version = prior }()
	if _, err := New(); err == nil {
		t.Fatal("provider constructed with mismatched distribution version")
	}
}

func TestSchemaRegistrationAndMetadata(t *testing.T) {
	t.Parallel()
	provider, err := New()
	if err != nil {
		t.Fatal(err)
	}
	spec, err := p.GetSchema(context.Background(), version.Name, version.Version, provider)
	if err != nil {
		t.Fatal(err)
	}
	distribution, err := releaseconfig.Load()
	if err != nil || spec.Repository != distribution.Repository || spec.Homepage != distribution.Repository || spec.PluginDownloadURL != distribution.PluginDownloadURL {
		t.Fatal("schema lost the authorized repository or native plugin archive host")
	}
	project, exists := spec.Resources["convex:index:Project"]
	if !exists || project.Description == "" || project.InputProperties["name"].Type != "string" {
		t.Fatal("project registration/token/documentation is missing")
	}
	if _, exists := spec.Resources["convex:operations:FixtureReceipt"]; exists {
		t.Fatal("test-only operation fixture leaked into the production schema")
	}
	if _, exists := spec.Resources["convex:testing:CodeFixtureKey"]; exists {
		t.Fatal("test-only code prerequisite leaked into production schema")
	}
	code, exists := spec.Resources["convex:index:CodeDeployment"]
	if !exists || !code.InputProperties["deployKey"].Secret || !code.Properties["deployKey"].Secret || code.Properties["lastAppliedFingerprint"].Type != "string" || code.InputProperties["dryRunOnPreview"].Default != false {
		t.Fatal("code deployment registration, explicit secret credential, release evidence or preview policy schema missing")
	}
	for _, name := range []string{"ProjectRecovery", "DeploymentRecovery", "TeamInvitation", "TeamInvitationCancellation", "TeamMemberRoleChange", "CustomDomainValidation", "LocalAiGatewayToken", "TeamCreation"} {
		operation, exists := spec.Resources["convex:operations:"+name]
		if !exists || operation.Description == "" || operation.InputProperties["executionKey"].Type != "string" || operation.Properties["receiptId"].Type != "string" {
			t.Fatal("concrete recovery receipt registration or execution intent schema missing")
		}
	}
	for _, name := range []string{"TeamInvitation", "TeamInvitationCancellation"} {
		spec := spec.Resources["convex:operations:"+name]
		if !spec.InputProperties["email"].Secret || !spec.Properties["email"].Secret {
			t.Fatal("membership receipt email schema is not secret")
		}
	}
	if !spec.Resources["convex:operations:LocalAiGatewayToken"].Properties["token"].Secret {
		t.Fatal("local gateway receipt token schema is not secret")
	}
	deployment, exists := spec.Resources["convex:index:Deployment"]
	if !exists || deployment.Description == "" || deployment.InputProperties["projectId"].Type != "string" ||
		deployment.Properties["deploymentUrl"].Type != "string" || deployment.Properties["deploymentId"].Type != "string" {
		t.Fatal("cloud deployment registration, string IDs, or authoritative URL schema is missing")
	}
	if _, exists := spec.Types["convex:index:DeploymentType"]; !exists {
		t.Fatal("deployment type enum has an unstable internal module token")
	}
	domain, exists := spec.Resources["convex:index:CustomDomain"]
	if !exists || domain.Description == "" || domain.InputProperties["domain"].Type != "string" ||
		domain.Properties["verificationTime"].Type != "number" {
		t.Fatal("custom domain registration, identity, or asynchronous metadata schema missing")
	}
	if !spec.Provider.InputProperties["accessToken"].Secret || !spec.Config.Variables["accessToken"].Secret {
		t.Fatal("provider token is not secret in configuration and resource schemas")
	}
	variable, exists := spec.Resources["convex:index:DefaultEnvironmentVariable"]
	if !exists || !variable.InputProperties["value"].Secret || !variable.Properties["value"].Secret ||
		variable.InputProperties["projectId"].Type != "string" || variable.Description == "" {
		t.Fatal("default-variable schema registration, string identity, or secret classification is missing")
	}
	if _, exists := spec.Types["convex:index:CredentialContext"]; !exists {
		t.Fatal("credential context type has an unstable internal module token")
	}
	role, exists := spec.Resources["convex:index:CustomRole"]
	if !exists || role.Description == "" || role.Properties["roleId"].Type != "string" || role.InputProperties["statements"].Type != "array" {
		t.Fatal("custom-role registration, string identity, or statements schema is missing")
	}
	statement, exists := spec.Types["convex:index:RoleStatement"]
	if !exists || statement.Properties["allActions"].Type != "boolean" || statement.Properties["actions"].Type != "array" {
		t.Fatal("explicit role wildcard/list input schema is missing")
	}
	for token, secret := range map[string]string{"DeployKey": "deployKey", "PreviewDeployKey": "previewDeployKey", "PersonalAccessToken": "accessToken", "TeamAccessToken": "accessToken"} {
		key, exists := spec.Resources["convex:index:"+token]
		if !exists || key.Description == "" || !key.Properties[secret].Secret || key.Properties["metadataId"].Type != "string" {
			t.Fatal("managed-key registration, secret schema, or string metadata identity is missing")
		}
		for _, required := range key.Required {
			if required == secret {
				t.Fatal("metadata-only imports incorrectly require an unavailable one-time secret")
			}
		}
	}
	for _, name := range []string{"getProject", "getProjectBySlug", "listProjects", "listProjectTags", "listDeletedProjects",
		"getDeployment", "getProjectDeployment", "getProjectDeploymentBySlug", "listProjectDeployments", "listTeamDeployments",
		"listLocalDeployments", "listDeletedDeployments", "listDeploymentClasses", "listDeploymentRegions",
		"listDeployKeys", "listPreviewDeployKeys", "listPersonalAccessTokens", "listTeamAccessTokens", "getTokenDetails",
		"listCustomDomains", "listDefaultEnvironmentVariables", "listCustomRoles",
		"listTeamMembers", "listPendingTeamInvites", "listAuditLogEvents"} {
		fn, exists := spec.Functions["convex:index:"+name]
		if !exists || fn.Description == "" || fn.Inputs == nil || fn.ReturnType == nil || fn.ReturnType.ObjectTypeSpec == nil {
			t.Fatal("discovery function registration/documentation missing: " + name)
		}
	}
	if !spec.Types["convex:index:DefaultVariableInfo"].Properties["value"].Secret ||
		spec.Types["convex:index:AccessTokenInfo"].Properties["metadataId"].Type != "string" ||
		spec.Types["convex:index:TokenDetailsType"].Type != "string" {
		t.Fatal("configuration query schema lost secret classification, exact metadata IDs, or detail variants")
	}
	for _, name := range []string{"DeployKeyInfo", "AccessTokenInfo", "TokenDetailsInfo"} {
		for _, field := range []string{"accessToken", "deployKey", "previewDeployKey"} {
			if _, exists := spec.Types["convex:index:"+name].Properties[field]; exists {
				t.Fatal("metadata query exposes an invented usable credential")
			}
		}
	}
	for _, name := range []string{"listDeployKeys", "listPreviewDeployKeys", "listCustomDomains", "listDefaultEnvironmentVariables", "listTeamMembers", "listPendingTeamInvites"} {
		for _, field := range []string{"limit", "cursor"} {
			if _, exists := spec.Functions["convex:index:"+name].Inputs.Properties[field]; exists {
				t.Fatal("query schema invented unsupported continuation controls")
			}
		}
	}
	if !spec.Types["convex:index:TeamMemberInfo"].Properties["email"].Secret ||
		!spec.Types["convex:index:InvitationInfo"].Properties["email"].Secret ||
		!spec.Types["convex:index:AuditEventInfo"].Properties["metadataJson"].Secret {
		t.Fatal("team/audit discovery lost sensitive output classification")
	}
	if spec.Types["convex:index:ProjectInfo"].Properties["projectId"].Type != "string" ||
		spec.Types["convex:index:CloudDeploymentInfo"].Properties["deploymentId"].Type != "string" ||
		spec.Types["convex:index:DeploymentInfo"].Properties["kind"].Ref == "" ||
		spec.Functions["convex:index:getProject"].ReturnType.ObjectTypeSpec.Properties["projectId"].Type != "string" {
		t.Fatal("discovery schema lost exact IDs or the deployment discriminator")
	}
	var node struct {
		PackageName string `json:"packageName"`
	}
	if err := json.Unmarshal(spec.Language["nodejs"], &node); err != nil || node.PackageName != "@l3dev/pulumi-convex" {
		t.Fatalf("incorrect Node.js package metadata: %v", err)
	}
	if len(spec.Language) != 1 || spec.Name != version.Name || spec.Version != version.Version {
		t.Fatal("schema adds unintended consumer languages or mismatched version metadata")
	}
}
