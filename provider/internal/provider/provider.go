// Package provider registers the Convex resources and read functions.
package provider

import (
	_ "embed"
	"errors"
	"os"

	"github.com/l3dev/pulumi-convex/provider/internal/code"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/functions"
	"github.com/l3dev/pulumi-convex/provider/internal/operations"
	"github.com/l3dev/pulumi-convex/provider/internal/releaseconfig"
	"github.com/l3dev/pulumi-convex/provider/internal/resources"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi-go-provider/middleware/schema"
	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"
)

//go:embed nodejs-readme.md
var nodejsReadme string

// New constructs the native plugin without contacting Convex. The lower-level
// inference API supports configuration/schema without registering dummy objects.
func New() (p.Provider, error) {
	distribution, err := releaseconfig.Load()
	if err != nil {
		return p.Provider{}, err
	}
	if distribution.CandidateVersion != version.Version {
		return p.Provider{}, errors.New("provider version differs from reviewed candidate release metadata")
	}
	projectRecovery, err := operations.NewProjectRecovery()
	if err != nil {
		return p.Provider{}, err
	}
	deploymentRecovery, err := operations.NewDeploymentRecovery()
	if err != nil {
		return p.Provider{}, err
	}
	invitation, err := operations.NewTeamInvitation()
	if err != nil {
		return p.Provider{}, err
	}
	cancellation, err := operations.NewTeamInvitationCancellation()
	if err != nil {
		return p.Provider{}, err
	}
	roleChange, err := operations.NewTeamMemberRoleChange()
	if err != nil {
		return p.Provider{}, err
	}
	validation, err := operations.NewCustomDomainValidation()
	if err != nil {
		return p.Provider{}, err
	}
	gatewayToken, err := operations.NewLocalAiGatewayToken()
	if err != nil {
		return p.Provider{}, err
	}
	teamCreation, err := operations.NewTeamCreation()
	if err != nil {
		return p.Provider{}, err
	}
	runtime := configuration.New(os.Getenv)
	return runtime.Wrap(code.WithCodeReadInputs(withSecretReadInputs(operations.WithReceiptReadInputs(functions.WithKnownInvokeInputs(infer.Provider(infer.Options{
		Config: infer.Config(&configuration.Config{}),
		Resources: []infer.InferredResource{
			infer.Resource(&resources.Project{}),
			infer.Resource(&resources.Deployment{}),
			infer.Resource(&resources.CustomDomain{}),
			infer.Resource(&resources.DefaultEnvironmentVariable{}),
			infer.Resource(&resources.DeployKey{}),
			infer.Resource(&resources.PreviewDeployKey{}),
			infer.Resource(&resources.PersonalAccessToken{}),
			infer.Resource(&resources.TeamAccessToken{}),
			infer.Resource(&resources.CustomRole{}),
			infer.Resource(projectRecovery),
			infer.Resource(deploymentRecovery),
			infer.Resource(invitation),
			infer.Resource(cancellation),
			infer.Resource(roleChange),
			infer.Resource(validation),
			infer.Resource(gatewayToken),
			infer.Resource(teamCreation),
			infer.Resource(code.NewCodeDeployment()),
		},
		Functions: []infer.InferredFunction{
			infer.Function(&functions.GetProject{}),
			infer.Function(&functions.GetProjectBySlug{}),
			infer.Function(&functions.ListProjects{}),
			infer.Function(&functions.ListProjectTags{}),
			infer.Function(&functions.ListDeletedProjects{}),
			infer.Function(&functions.GetDeployment{}),
			infer.Function(&functions.GetProjectDeployment{}),
			infer.Function(&functions.GetProjectDeploymentBySlug{}),
			infer.Function(&functions.ListProjectDeployments{}),
			infer.Function(&functions.ListTeamDeployments{}),
			infer.Function(&functions.ListLocalDeployments{}),
			infer.Function(&functions.ListDeletedDeployments{}),
			infer.Function(&functions.ListDeploymentClasses{}),
			infer.Function(&functions.ListDeploymentRegions{}),
			infer.Function(&functions.ListDeployKeys{}),
			infer.Function(&functions.ListPreviewDeployKeys{}),
			infer.Function(&functions.ListPersonalAccessTokens{}),
			infer.Function(&functions.ListTeamAccessTokens{}),
			infer.Function(&functions.GetTokenDetails{}),
			infer.Function(&functions.ListCustomDomains{}),
			infer.Function(&functions.ListDefaultEnvironmentVariables{}),
			infer.Function(&functions.ListCustomRoles{}),
			infer.Function(&functions.ListTeamMembers{}),
			infer.Function(&functions.ListPendingTeamInvites{}),
			infer.Function(&functions.ListAuditLogEvents{}),
		},
		ModuleMap: map[tokens.ModuleName]tokens.ModuleName{
			"configuration": "index", "resources": "index", "functions": "index",
			"operations": "operations", "code": "index",
		},
		Metadata: schema.Metadata{
			Homepage:          distribution.Repository,
			Repository:        distribution.Repository,
			PluginDownloadURL: distribution.PluginDownloadURL,
			DisplayName:       "Convex",
			Description:       "Native Convex Management API resources and explicit workspace code deployment.",
			License:           "MIT", Publisher: "l3dotdev",
			Keywords: []string{"pulumi", "convex", "database", "native"},
			LanguageMap: map[string]any{
				"nodejs": map[string]any{
					"packageName": "@l3dev/pulumi-convex", "respectSchemaVersion": true,
					"packageDescription": "Native Convex infrastructure resources and explicit workspace code deployment.",
					"typescriptVersion":  "5.9.3",
					"devDependencies":    map[string]string{"@types/node": "24.10.1"},
					"readme":             nodejsReadme,
					"dependencies":       map[string]string{"@pulumi/pulumi": "^3.278.0"},
				},
			},
		},
	})))))), nil
}
