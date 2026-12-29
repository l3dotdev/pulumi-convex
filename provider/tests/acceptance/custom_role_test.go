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
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestCustomRoleAcceptance(t *testing.T) {
	if os.Getenv("CONVEX_ACCEPTANCE_ROLES") != "1" {
		t.Skip("NOT RUN: custom-role acceptance is not separately authorized with CONVEX_ACCEPTANCE_ROLES=1")
	}
	run := acceptance.Require(t, acceptance.Privileged)
	server := configurationAcceptanceServer(t, run)
	name, err := run.Name("role")
	if err != nil {
		t.Fatal(err)
	}
	urn := resource.URN("urn:pulumi:acceptance::run-owned::convex:index:CustomRole::" + name)
	inputs := property.NewMap(map[string]property.Value{
		"name": property.New(name), "description": property.New("Unassigned acceptance role"),
		"statements": property.New([]property.Value{property.New(property.NewMap(map[string]property.Value{
			"effect": property.New("allow"), "actions": property.New([]property.Value{property.New("project:view")}), "resource": property.New("project:tag=" + name),
		}))}),
	})
	checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: inputs})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatalf("custom-role inputs rejected: %v", err)
	}
	created, createErr := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs})
	if created.ID != "" {
		if err := run.Track(acceptance.Object{Kind: acceptance.CustomRoleKind, ID: created.ID, Name: name, TeamID: run.TeamID()},
			func(ctx context.Context, id string) error {
				parts, err := identity.Decode(identity.CustomRole, id)
				if err != nil {
					return err
				}
				if parts[0] != run.TeamID() {
					return errors.New("refusing changed role cleanup scope")
				}
				team, err := identity.ParseInteger(parts[0])
				if err != nil {
					return err
				}
				role, err := identity.ParseInteger(parts[1])
				if err != nil {
					return err
				}
				_, err = management.Call[struct{}](ctx, run.Client(), "POST /teams/{team_id}/delete_custom_role",
					func(ctx context.Context, wire *api.Client) (*http.Response, error) {
						return wire.DeleteCustomRole(ctx, team, api.DeleteCustomRoleArgs{ID: role})
					})
				// In-use failures remain cleanup failures; no member assignment
				// is ever changed merely to make this test's cleanup pass.
				var failure *management.Failure
				if errors.As(err, &failure) && failure.Code == "CustomRoleInUse" {
					return err
				}
				return acceptanceDeleteError(err)
			}); err != nil {
			t.Fatal(err)
		}
	}
	if createErr != nil {
		t.Fatal(createErr)
	}
	if created.ID == "" {
		t.Fatal("custom-role creation returned no identity")
	}
	imported, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID})
	if err != nil || imported.ID != created.ID {
		t.Fatalf("role read/import failed: %v", err)
	}
	noop, err := server.Diff(p.DiffRequest{Urn: urn, ID: created.ID, State: imported.Properties, OldInputs: imported.Inputs, Inputs: checked.Inputs})
	if err != nil || noop.HasChanges {
		t.Fatal("imported custom role failed to converge")
	}
	desired := checked.Inputs.Set("name", property.New(name+" updated")).Set("statements", property.New([]property.Value{}))
	updated, err := server.Update(p.UpdateRequest{Urn: urn, ID: created.ID, State: imported.Properties, OldInputs: imported.Inputs, Inputs: desired})
	if err != nil || updated.Properties.Get("roleId").AsString() != created.Properties.Get("roleId").AsString() {
		t.Fatalf("custom-role update lost stable metadata identity: %v", err)
	}
	noop, err = server.Diff(p.DiffRequest{Urn: urn, ID: created.ID, State: updated.Properties, OldInputs: desired, Inputs: desired})
	if err != nil || noop.HasChanges {
		t.Fatal("custom-role update did not converge")
	}
	if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: updated.Properties}); err != nil {
		t.Fatal(err)
	}
	if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: updated.Properties}); err != nil {
		t.Fatal(err)
	}
}
