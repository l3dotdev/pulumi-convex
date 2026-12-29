//go:build acceptance

package acceptance_test

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/acceptance"
	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/integration"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

// Only run-owned infrastructure is deleted/recovered. No external tombstone,
// member, domain attachment or user-supplied deployment is a cleanup target.
func TestOperationRecoveryAcceptance(t *testing.T) {
	if os.Getenv("CONVEX_ACCEPTANCE_OPERATIONS") != "1" {
		t.Skip("NOT RUN: operation acceptance requires separate CONVEX_ACCEPTANCE_OPERATIONS=1 authorization")
	}
	run := acceptance.Require(t, acceptance.Privileged)
	server := configurationAcceptanceServer(t, run)
	project := createDeploymentAcceptanceProject(t, run, server, "recover")
	name, err := run.Name("recover-dev")
	if err != nil {
		t.Fatal(err)
	}
	deploymentURN := resource.URN("urn:pulumi:acceptance::run-owned::convex:index:Deployment::" + name)
	checked, err := server.Check(p.CheckRequest{Urn: deploymentURN, Inputs: property.NewMap(map[string]property.Value{
		"projectId": property.New(project), "deploymentType": property.New("dev"), "reference": property.New(name), "isDefault": property.New(false),
	})})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatal("run-owned recovery deployment inputs rejected")
	}
	created, createErr := server.Create(p.CreateRequest{Urn: deploymentURN, Properties: checked.Inputs})
	if created.ID != "" {
		if err := run.Track(acceptance.Object{Kind: acceptance.DeploymentKind, ID: created.ID, Name: name, TeamID: run.TeamID()}, func(ctx context.Context, target string) error {
			_, err := management.Call[struct{}](ctx, run.Client(), "POST /deployments/{deployment_name}/delete",
				func(ctx context.Context, wire *api.Client) (*http.Response, error) {
					return wire.DeleteDeployment(ctx, target)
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
		t.Fatal("recovery deployment identity missing")
	}
	if err := server.Delete(p.DeleteRequest{Urn: deploymentURN, ID: created.ID, Properties: created.Properties}); err != nil {
		t.Fatal(err)
	}
	exerciseAcceptanceOperation(t, server, "DeploymentRecovery", property.NewMap(map[string]property.Value{"deploymentName": property.New(created.ID)}), "succeeded")
	// Re-read proves receipt deletion did not undo recovery.
	if read, err := server.Read(p.ReadRequest{Urn: deploymentURN, ID: created.ID, Properties: created.Properties, Inputs: checked.Inputs}); err != nil || read.ID != created.ID {
		t.Fatal("recovered deployment was not retained")
	}
	projectID, err := identity.ParseInteger(project)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := management.Call[struct{}](run.Context(), run.Client(), "POST /projects/{project_id}/delete",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.DeleteProject(ctx, projectID)
		}); err != nil {
		t.Fatal(err)
	}
	exerciseAcceptanceOperation(t, server, "ProjectRecovery", property.NewMap(map[string]property.Value{"projectId": property.New(project)}), "succeeded")
}

func TestOperationDomainValidationAcceptance(t *testing.T) {
	if os.Getenv("CONVEX_ACCEPTANCE_OPERATIONS") != "1" {
		t.Skip("NOT RUN: operation acceptance requires separate CONVEX_ACCEPTANCE_OPERATIONS=1 authorization")
	}
	run := acceptance.Require(t, acceptance.Privileged)
	server := configurationAcceptanceServer(t, run)
	// This case validates the submission contract on a run-owned target without
	// DNS writes. Pending/verified DNS transitions stay offline unless a separate
	// controlled-domain suite is explicitly authorized.
	deployment := createConfigurationAcceptanceDeployment(t, run, server)
	exerciseAcceptanceOperation(t, server, "CustomDomainValidation", property.NewMap(map[string]property.Value{"deploymentName": property.New(deployment)}), "submitted")
}

func exerciseAcceptanceOperation(t *testing.T, server integration.Server, kind string, inputs property.Map, expected string) {
	t.Helper()
	urn := resource.URN("urn:pulumi:acceptance::run-owned::convex:operations:" + kind + "::action")
	inputs = inputs.Set("executionKey", property.New("explicit-run-owned-acceptance"))
	checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: inputs})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatal("operation acceptance inputs rejected")
	}
	if _, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs, DryRun: true}); err != nil {
		t.Fatal(err)
	}
	created, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs})
	// Never retry Create after ambiguous submission; infrastructure identities
	// were journaled before deletion/recovery and remain available for cleanup.
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Properties.Get("outcome").AsString() != expected {
		t.Fatal("operation acceptance did not establish expected historical outcome")
	}
	read, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID, Properties: created.Properties, Inputs: checked.Inputs})
	if err != nil || !read.Properties.Equals(created.Properties) {
		t.Fatal("operation refresh rewrote historical receipt")
	}
	diff, err := server.Diff(p.DiffRequest{Urn: urn, ID: created.ID, State: read.Properties, Inputs: checked.Inputs, OldInputs: checked.Inputs})
	if err != nil || diff.HasChanges {
		t.Fatal("operation acceptance same intent failed to converge")
	}
	if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: read.Properties}); err != nil {
		t.Fatal(err)
	}
}
