//go:build acceptance

package acceptance_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/acceptance"
	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	convex "github.com/l3dev/pulumi-convex/provider/internal/provider"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/integration"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func createDeploymentAcceptanceProject(t *testing.T, run *acceptance.Run, server integration.Server, label string) string {
	t.Helper()
	name, err := run.Name(label)
	if err != nil {
		t.Fatal(err)
	}
	urn := resource.URN("urn:pulumi:acceptance::run-owned::convex:index:Project::" + name)
	inputs, err := server.Check(p.CheckRequest{Urn: urn, Inputs: property.NewMap(map[string]property.Value{"name": property.New(name)})})
	if err != nil || len(inputs.Failures) != 0 {
		t.Fatalf("project inputs rejected: %v", err)
	}
	created, createErr := server.Create(p.CreateRequest{Urn: urn, Properties: inputs.Inputs})
	if created.ID != "" {
		if err := run.Track(acceptance.Object{Kind: acceptance.ProjectKind, ID: created.ID, Name: name, TeamID: run.TeamID()},
			func(ctx context.Context, text string) error {
				id, err := identity.ParseInteger(text)
				if err != nil {
					return err
				}
				_, err = management.Call[struct{}](ctx, run.Client(), "POST /projects/{project_id}/delete",
					func(ctx context.Context, wire *api.Client) (*http.Response, error) {
						return wire.DeleteProject(ctx, id)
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
		t.Fatal("run-owned project creation returned no identity")
	}
	return created.ID
}

func acceptanceDeleteError(err error) error {
	var failure *management.Failure
	if errors.As(err, &failure) && failure.Kind == management.Missing {
		return nil
	}
	return err
}

func TestDeploymentAcceptance(t *testing.T) {
	if _, skipped, err := acceptance.Load(acceptance.Ordinary, os.Getenv); skipped != "" {
		t.Skip(skipped)
	} else if err != nil {
		t.Fatal(err)
	}
	for _, deploymentType := range []string{"dev", "prod", "preview", "custom"} {
		t.Run(deploymentType, func(t *testing.T) {
			run := acceptance.Require(t, acceptance.Ordinary)
			provider, err := convex.New()
			if err != nil {
				t.Fatal(err)
			}
			server := testutil.ProtocolWithContext(t, run.Context(), provider)
			if err := server.Configure(p.ConfigureRequest{Args: run.ProviderArgs()}); err != nil {
				t.Fatal(err)
			}
			projectID := createDeploymentAcceptanceProject(t, run, server, "source")
			destination := ""
			if deploymentType == "dev" {
				destination = createDeploymentAcceptanceProject(t, run, server, "destination")
			}
			name, err := run.Name("deployment")
			if err != nil {
				t.Fatal(err)
			}
			urn := resource.URN("urn:pulumi:acceptance::run-owned::convex:index:Deployment::" + name)
			inputs := property.NewMap(map[string]property.Value{
				"projectId": property.New(projectID), "deploymentType": property.New(deploymentType), "reference": property.New(name),
			})
			if deploymentType == "dev" || deploymentType == "prod" {
				inputs = inputs.Set("isDefault", property.New(false))
			}
			checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: inputs})
			if err != nil || len(checked.Failures) != 0 {
				t.Fatalf("deployment inputs rejected: %v", err)
			}
			if _, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs, DryRun: true}); err != nil {
				t.Fatal(err)
			}
			created, createErr := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs})
			if created.ID != "" {
				if err := run.Track(acceptance.Object{Kind: acceptance.DeploymentKind, ID: created.ID, Name: name, TeamID: run.TeamID()},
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
			if created.ID == "" || created.Properties.Get("kind").AsString() != "cloud" {
				t.Fatal("cloud creation returned no verified identity")
			}
			remote, err := management.Call[api.PlatformDeploymentResponse](run.Context(), run.Client(), "GET /deployments/{deployment_name}",
				func(ctx context.Context, wire *api.Client) (*http.Response, error) {
					return wire.PlatformGetDeployment(ctx, created.ID)
				})
			if err != nil {
				t.Fatal(err)
			}
			cloud, err := remote.AsPlatformDeploymentResponse0()
			if err != nil || cloud.DeploymentURL != created.Properties.Get("deploymentUrl").AsString() ||
				string(cloud.DeploymentType) != deploymentType {
				t.Fatalf("authoritative cloud metadata mismatch: %v", err)
			}
			imported, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID})
			if err != nil || imported.ID != created.ID || !imported.Inputs.Get("sendLogsToClient").IsNull() {
				t.Fatalf("cloud import contract failed: %v", err)
			}
			desired := checked.Inputs.Set("sendLogsToClient", property.New("disabled"))
			updated, err := server.Update(p.UpdateRequest{Urn: urn, ID: created.ID, State: created.Properties, OldInputs: checked.Inputs, Inputs: desired})
			if err != nil {
				t.Fatal(err)
			}
			previous := desired
			desired = desired.Set("sendLogsToClient", property.New("default")).Set("expiration",
				property.New(property.NewMap(map[string]property.Value{"mode": property.New("never")})))
			updated, err = server.Update(p.UpdateRequest{Urn: urn, ID: created.ID, State: updated.Properties, OldInputs: previous, Inputs: desired})
			if err != nil {
				t.Fatal(err)
			}
			if updated.Properties.Get("sendLogsToClient").AsString() != "default" || !updated.Properties.Get("expiresAt").IsNull() {
				t.Fatal("explicit reset/clear did not converge")
			}
			if deploymentType == "dev" {
				// Both projects belong to this run; the deployment receipt is
				// still cleaned first, before either project can cascade.
				previous, desired = desired, desired.Set("projectId", property.New(destination)).Set("allowProjectTransfer", property.New(true))
				updated, err = server.Update(p.UpdateRequest{Urn: urn, ID: created.ID, State: updated.Properties, OldInputs: previous, Inputs: desired})
				if err != nil || updated.Properties.Get("projectId").AsString() != destination ||
					updated.Properties.Get("name").AsString() != created.ID {
					t.Fatalf("same-team transfer contract failed: %v", err)
				}
			}
			read, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID, Properties: updated.Properties, Inputs: desired})
			if err != nil {
				t.Fatal(err)
			}
			noop, err := server.Diff(p.DiffRequest{Urn: urn, ID: created.ID, State: read.Properties, OldInputs: read.Inputs, Inputs: desired})
			if err != nil || noop.HasChanges {
				t.Fatalf("cloud settings/transfer did not converge after refresh: %v", err)
			}
			if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: read.Properties}); err != nil {
				t.Fatal(err)
			}
			if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: read.Properties}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
