//go:build acceptance

package acceptance_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/acceptance"
	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	convex "github.com/l3dev/pulumi-convex/provider/internal/provider"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestProjectAcceptance(t *testing.T) {
	run := acceptance.Require(t, acceptance.Ordinary)
	provider, err := convex.New()
	if err != nil {
		t.Fatal(err)
	}
	server := testutil.ProtocolWithContext(t, run.Context(), provider)
	if err := server.Configure(p.ConfigureRequest{Args: run.ProviderArgs()}); err != nil {
		t.Fatal(err)
	}
	name, err := run.Name("project")
	if err != nil {
		t.Fatal(err)
	}
	urn := resource.URN("urn:pulumi:acceptance::run-owned::convex:index:Project::" + name)
	checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: property.NewMap(map[string]property.Value{
		"name": property.New(name), "tags": property.New([]property.Value{}),
	})})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatalf("project inputs rejected: %v", err)
	}
	if _, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs, DryRun: true}); err != nil {
		t.Fatal(err)
	}
	created, createErr := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs})
	if created.ID != "" {
		// Register before handling partial errors or making another request.
		err := run.Track(acceptance.Object{Kind: acceptance.ProjectKind, ID: created.ID, Name: name, TeamID: run.TeamID()},
			func(ctx context.Context, text string) error {
				id, err := identity.ParseInteger(text)
				if err != nil {
					return err
				}
				_, err = management.Call[struct{}](ctx, run.Client(), "POST /projects/{project_id}/delete",
					func(ctx context.Context, wire *api.Client) (*http.Response, error) {
						return wire.DeleteProject(ctx, id)
					})
				var failure *management.Failure
				if errors.As(err, &failure) && failure.Kind == management.Missing {
					return nil
				}
				return err
			})
		if err != nil {
			t.Fatal(err)
		}
	}
	if createErr != nil {
		t.Fatal(createErr)
	}
	if created.ID == "" {
		t.Fatal("project acceptance did not receive a remote identity")
	}
	imported, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID})
	if err != nil || imported.ID != created.ID || imported.Inputs.Get("teamId").AsString() != run.TeamID() {
		t.Fatalf("project import/read contract: %v", err)
	}
	newInputs := checked.Inputs.Set("name", property.New(name+"-edit")).
		Set("tags", property.New([]property.Value{property.New("acceptance")}))
	updated, err := server.Update(p.UpdateRequest{
		Urn: urn, ID: created.ID, State: created.Properties, Inputs: newInputs, OldInputs: checked.Inputs,
	})
	if err != nil {
		t.Fatal(err)
	}
	id, err := identity.ParseInteger(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := acceptance.Poll(run.Context(), 30*time.Second, 500*time.Millisecond, func(ctx context.Context) (bool, error) {
		project, err := management.Call[api.ProjectResponse](ctx, run.Client(), "GET /projects/{project_id}",
			func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.GetProjectByID(ctx, id)
			})
		return err == nil && project.ID == id && project.Name == name+"-edit", err
	}); err != nil {
		t.Fatal(err)
	}
	noop, err := server.Diff(p.DiffRequest{Urn: urn, ID: created.ID, State: updated.Properties, Inputs: newInputs, OldInputs: newInputs})
	if err != nil || noop.HasChanges {
		t.Fatalf("project acceptance did not converge: %v", err)
	}
	if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: updated.Properties}); err != nil {
		t.Fatal(err)
	}
}
