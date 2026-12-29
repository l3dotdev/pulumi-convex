//go:build acceptance

package acceptance_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/acceptance"
	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	convex "github.com/l3dev/pulumi-convex/provider/internal/provider"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/integration"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func configurationAcceptanceServer(t *testing.T, run *acceptance.Run) integration.Server {
	t.Helper()
	provider, err := convex.New()
	if err != nil {
		t.Fatal(err)
	}
	server := testutil.ProtocolWithContext(t, run.Context(), provider)
	if err := server.Configure(p.ConfigureRequest{Args: run.ProviderArgs()}); err != nil {
		t.Fatal(err)
	}
	return server
}

func TestDefaultEnvironmentVariableAcceptance(t *testing.T) {
	run := acceptance.Require(t, acceptance.Ordinary)
	server := configurationAcceptanceServer(t, run)
	projectID := createDeploymentAcceptanceProject(t, run, server, "defaults")
	var sharedName string
	var devID, prodID string
	var devURN, prodURN resource.URN
	var prodState, prodInputs property.Map
	for _, kind := range []string{"dev", "prod"} {
		issued, err := run.Name("var-" + kind)
		if err != nil {
			t.Fatal(err)
		}
		if sharedName == "" {
			sharedName = strings.ToUpper(strings.ReplaceAll(issued, "-", "_"))
		}
		urn := resource.URN("urn:pulumi:acceptance::run-owned::convex:index:DefaultEnvironmentVariable::" + issued)
		checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: property.NewMap(map[string]property.Value{
			"projectId": property.New(projectID), "deploymentType": property.New(kind), "name": property.New(sharedName),
			"value": property.New("acceptance-synthetic-one").WithSecret(true),
		})})
		if err != nil || len(checked.Failures) != 0 {
			t.Fatalf("default-variable inputs rejected: %v", err)
		}
		created, createErr := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs})
		if created.ID != "" {
			if err := run.Track(acceptance.Object{Kind: acceptance.DefaultVariableKind, ID: created.ID, Name: issued, TeamID: run.TeamID()},
				func(ctx context.Context, id string) error {
					parts, err := identity.Decode(identity.DefaultEnvironmentVariable, id)
					if err != nil {
						return err
					}
					if parts[0] != projectID || parts[2] != sharedName {
						return errors.New("refusing changed acceptance cleanup scope")
					}
					project, err := identity.ParseInteger(parts[0])
					if err != nil {
						return err
					}
					_, err = management.Call[struct{}](ctx, run.Client(), "POST /projects/{project_id}/update_default_environment_variables",
						func(ctx context.Context, wire *api.Client) (*http.Response, error) {
							propagate := false
							return wire.UpdateDefaultEnvironmentVariables(ctx, project, api.UpdateDefaultEnvironmentVariablesArgs{Changes: []api.DefaultEnvironmentVariableChangeArgs{{
								Name: parts[2], DeploymentType: api.DeploymentType(parts[1]), Value: nullable.NewNullNullable[string](), ApplyToExistingDeployments: &propagate,
							}}})
						})
					return acceptanceDeleteError(err)
				}); err != nil {
				t.Fatal(err)
			}
		}
		if createErr != nil {
			t.Fatal(createErr)
		}
		if created.ID == "" || !created.Properties.Get("value").IsSecret() {
			t.Fatal("created default tuple lost identity or secrecy")
		}
		imported, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID})
		if err != nil || !imported.Inputs.Get("value").IsSecret() || imported.Inputs.Get("deploymentType").AsString() != kind {
			t.Fatalf("default-variable import lost secret or expanded ownership: %v", err)
		}
		if kind == "dev" {
			devID, devURN = created.ID, urn
		} else {
			prodID, prodURN, prodState, prodInputs = created.ID, urn, created.Properties, checked.Inputs
		}
	}
	desired := prodInputs.Set("value", property.New("acceptance-synthetic-two").WithSecret(true))
	updated, err := server.Update(p.UpdateRequest{Urn: prodURN, ID: prodID, State: prodState, OldInputs: prodInputs, Inputs: desired})
	if err != nil {
		t.Fatal(err)
	}
	noop, err := server.Diff(p.DiffRequest{Urn: prodURN, ID: prodID, State: updated.Properties, OldInputs: desired, Inputs: desired})
	if err != nil || noop.HasChanges {
		t.Fatalf("default-variable update did not converge: %v", err)
	}
	if err := server.Delete(p.DeleteRequest{Urn: prodURN, ID: prodID, Properties: updated.Properties}); err != nil {
		t.Fatal(err)
	}
	if err := server.Delete(p.DeleteRequest{Urn: prodURN, ID: prodID, Properties: updated.Properties}); err != nil {
		t.Fatal(err)
	}
	dev, err := server.Read(p.ReadRequest{Urn: devURN, ID: devID})
	if err != nil || dev.ID != devID || dev.Properties.Get("value").AsString() != "acceptance-synthetic-one" || !dev.Properties.Get("value").IsSecret() {
		t.Fatalf("production mutation affected development tuple: %v", err)
	}
}

func createConfigurationAcceptanceDeployment(t *testing.T, run *acceptance.Run, server integration.Server) string {
	t.Helper()
	project := createDeploymentAcceptanceProject(t, run, server, "domains")
	issued, err := run.Name("backend")
	if err != nil {
		t.Fatal(err)
	}
	urn := resource.URN("urn:pulumi:acceptance::run-owned::convex:index:Deployment::" + issued)
	checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: property.NewMap(map[string]property.Value{
		"projectId": property.New(project), "deploymentType": property.New("prod"), "reference": property.New(issued), "isDefault": property.New(false),
	})})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatalf("domain backend inputs rejected: %v", err)
	}
	created, createErr := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs})
	if created.ID != "" {
		if err := run.Track(acceptance.Object{Kind: acceptance.DeploymentKind, ID: created.ID, Name: issued, TeamID: run.TeamID()},
			func(ctx context.Context, id string) error {
				_, err := management.Call[struct{}](ctx, run.Client(), "POST /deployments/{deployment_name}/delete",
					func(ctx context.Context, wire *api.Client) (*http.Response, error) {
						return wire.DeleteDeployment(ctx, id)
					})
				return acceptanceDeleteError(err)
			}); err != nil {
			t.Fatal(err)
		}
	}
	if createErr != nil {
		t.Fatal(createErr)
	}
	if created.ID == "" {
		t.Fatal("domain backend creation returned no identity")
	}
	return created.ID
}

func TestCustomDomainAcceptance(t *testing.T) {
	if os.Getenv("CONVEX_ACCEPTANCE_DOMAINS") != "1" {
		t.Skip("NOT RUN: custom-domain acceptance requires CONVEX_ACCEPTANCE_DOMAINS=1 and an explicitly owned DNS suffix")
	}
	run := acceptance.Require(t, acceptance.Ordinary)
	suffix := os.Getenv("CONVEX_ACCEPTANCE_DOMAIN_SUFFIX")
	if suffix == "" {
		t.Fatal("custom-domain acceptance requires an explicitly owned DNS suffix")
	}
	server := configurationAcceptanceServer(t, run)
	issued, err := run.Name("domain")
	if err != nil {
		t.Fatal(err)
	}
	urn := resource.URN("urn:pulumi:acceptance::run-owned::convex:index:CustomDomain::" + issued)
	// Validate the hostname before creating billable infrastructure.
	inputs := property.NewMap(map[string]property.Value{"deploymentName": property.New("acceptance-placeholder"),
		"requestDestination": property.New("convexCloud"), "domain": property.New(issued + "." + suffix)})
	checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: inputs})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatalf("domain suffix/name rejected: %v", err)
	}
	deployment := createConfigurationAcceptanceDeployment(t, run, server)
	inputs = checked.Inputs.Set("deploymentName", property.New(deployment))
	created, createErr := server.Create(p.CreateRequest{Urn: urn, Properties: inputs})
	if created.ID != "" {
		if err := run.Track(acceptance.Object{Kind: acceptance.DomainKind, ID: created.ID, Name: issued, TeamID: run.TeamID()},
			func(ctx context.Context, id string) error {
				parts, err := identity.Decode(identity.CustomDomain, id)
				if err != nil {
					return err
				}
				if parts[0] != deployment || parts[2] != inputs.Get("domain").AsString() {
					return errors.New("refusing changed domain cleanup scope")
				}
				_, err = management.Call[struct{}](ctx, run.Client(), "POST /deployments/{deployment_name}/delete_custom_domain",
					func(ctx context.Context, wire *api.Client) (*http.Response, error) {
						return wire.DeleteCustomDomain(ctx, parts[0], api.PlatformDeleteCustomDomainArgs{Domain: parts[2], RequestDestination: api.RequestDestination(parts[1])})
					})
				return acceptanceDeleteError(err)
			}); err != nil {
			t.Fatal(err)
		}
	}
	if createErr != nil {
		t.Fatal(createErr)
	}
	if created.ID == "" {
		t.Fatal("custom-domain creation returned no identity")
	}
	imported, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID})
	if err != nil || imported.ID != created.ID {
		t.Fatalf("domain read/import failed: %v", err)
	}
	noop, err := server.Diff(p.DiffRequest{Urn: urn, ID: created.ID, State: imported.Properties, OldInputs: imported.Inputs, Inputs: inputs})
	if err != nil || noop.HasChanges {
		t.Fatalf("domain metadata did not converge without DNS mutation: %v", err)
	}
	if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: imported.Properties}); err != nil {
		t.Fatal(err)
	}
	if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: imported.Properties}); err != nil {
		t.Fatal(err)
	}
}
