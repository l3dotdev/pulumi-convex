//go:build engine

package engine

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/oapi-codegen/nullable"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type fixtureRole struct {
	pulumi.CustomResourceState
	RoleID pulumi.StringOutput `pulumi:"roleId"`
}

func roleProgram(endpoint string, args pulumi.Map, options ...pulumi.ResourceOption) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "fixture-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint), "teamId": pulumi.String("1"),
			"insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(0),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		var role fixtureRole
		opts := append([]pulumi.ResourceOption{pulumi.Provider(&provider), pulumi.Version(version.Version)}, options...)
		if err := ctx.RegisterResource("convex:index:CustomRole", "fixture-role", args, &role, opts...); err != nil {
			return err
		}
		ctx.Export("roleId", role.ID())
		ctx.Export("metadataId", role.RoleID)
		return nil
	}
}

func TestCustomRoleEngineLifecycleDriftImportAndSafeFailure(t *testing.T) {
	fixture := testutil.NewAPI(t)
	remote := testutil.AttachCustomRoles(t, fixture)
	remote.Items = []api.CustomRoleResponse{{ID: 0, TeamID: 1, Name: "unrelated", CreateTime: 100, Statements: []api.RoleStatement{}}}
	args := pulumi.Map{"name": pulumi.String("Metadata reader"), "statements": pulumi.Array{
		pulumi.Map{"effect": pulumi.String("allow"), "actions": pulumi.Array{pulumi.String("project:view")}, "resource": pulumi.String("project:tag=fixture")},
	}}
	harness := newHarness(t, fixture, roleProgram(fixture.URL(), args))
	planned, err := harness.stack.Preview(t.Context())
	if err != nil || fixture.WriteCount() != 0 {
		t.Fatalf("role engine preview failed or mutated API: %v", err)
	}
	created, err := harness.stack.Up(t.Context())
	id := "v1/custom-role/1/9007199254740993"
	if err != nil || created.Outputs["roleId"].Value != id || created.Outputs["metadataId"].Value != "9007199254740993" {
		t.Fatalf("role engine creation lost scoped/int64 identity: %v", err)
	}
	before := fixture.WriteCount()
	if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("unchanged role apply mutated permissions")
	}
	args["name"] = pulumi.String("Updated metadata reader")
	args["statements"] = pulumi.Array{
		pulumi.Map{"effect": pulumi.String("deny"), "actions": pulumi.Array{pulumi.String("deployment:data:write")}, "resource": pulumi.String("project:tag=fixture")},
		pulumi.Map{"effect": pulumi.String("allow"), "actions": pulumi.Array{pulumi.String("project:view")}, "resource": pulumi.String("project:tag=fixture")},
	}
	harness.stack.Workspace().SetProgram(roleProgram(fixture.URL(), args))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("role permission-update preview mutated API")
	}
	updated, err := harness.stack.Up(t.Context())
	if err != nil || updated.Outputs["roleId"].Value != id || fixture.WriteCount() != before+1 {
		t.Fatalf("role permission update replaced its identity: %v", err)
	}
	remote.Mu.Lock()
	index := slices.IndexFunc(remote.Items, func(role api.CustomRoleResponse) bool { return role.ID == 9007199254740993 })
	remote.Items[index].Name = "external drift"
	remote.Items[index].Description = nullable.NewNullableWithValue("unmanaged external description")
	remote.Mu.Unlock()
	before = fixture.WriteCount()
	if _, err := harness.stack.Refresh(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("role refresh mutated API")
	}
	if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before+1 {
		t.Fatal("role drift did not reconcile in place")
	}
	remote.Mu.Lock()
	if remote.UpdateBodies[len(remote.UpdateBodies)-1].Description.GetOrEmpty() != "unmanaged external description" {
		t.Error("role drift repair cleared unmanaged description")
	}
	remote.UpdateAfterWriteStatus = http.StatusServiceUnavailable
	remote.Mu.Unlock()
	args["name"] = pulumi.String("accepted-update")
	harness.stack.Workspace().SetProgram(roleProgram(fixture.URL(), args))
	before = fixture.WriteCount()
	failed, updateErr := harness.stack.Up(t.Context())
	if updateErr == nil || fixture.WriteCount() != before+1 {
		t.Fatal("uncertain role update succeeded or replayed")
	}
	remote.Mu.Lock()
	remote.UpdateAfterWriteStatus = 0
	remote.Mu.Unlock()
	// Repair from partial state reads the accepted update rather than resending.
	repaired, err := harness.stack.Up(t.Context())
	if err != nil || repaired.Outputs["roleId"].Value != id || fixture.WriteCount() != before+1 {
		t.Fatalf("role partial-state repair replayed accepted mutation: %v", err)
	}
	remote.Mu.Lock()
	remote.DeleteStatus, remote.DeleteCode = http.StatusConflict, "CustomRoleInUse"
	remote.Mu.Unlock()
	before = fixture.WriteCount()
	rejected, deleteErr := harness.stack.Destroy(t.Context())
	if deleteErr == nil || !strings.Contains(deleteErr.Error(), "assignments explicitly") || fixture.WriteCount() != before+1 {
		t.Fatal("in-use role deletion was hidden, retried, or escalated")
	}
	remote.Mu.Lock()
	remote.DeleteStatus, remote.DeleteCode = 0, ""
	remote.Mu.Unlock()
	if _, err := harness.stack.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	remote.Mu.Lock()
	if len(remote.Items) != 1 || remote.Items[0].ID != 0 {
		t.Error("role destroy affected unrelated metadata")
	}
	remote.Items = append(remote.Items, api.CustomRoleResponse{ID: 9, TeamID: 1, Name: "Existing role", CreateTime: 100, Statements: []api.RoleStatement{}})
	remote.Mu.Unlock()
	importArgs := pulumi.Map{"name": pulumi.String("Existing role"), "statements": pulumi.Array{}}
	before = fixture.WriteCount()
	harness.stack.Workspace().SetProgram(roleProgram(fixture.URL(), importArgs, pulumi.Import(pulumi.ID("v1/custom-role/1/9")), pulumi.Protect(false)))
	imported, err := harness.stack.Up(t.Context())
	if err != nil || imported.Outputs["roleId"].Value != "v1/custom-role/1/9" || fixture.WriteCount() != before {
		t.Fatalf("later-page role engine import mutated API: %v", err)
	}
	harness.stack.Workspace().SetProgram(roleProgram(fixture.URL(), importArgs))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("imported role preview did not converge")
	}
	if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("imported role apply did not converge")
	}
	if _, err := harness.stack.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, record := range fixture.Records() {
		if strings.Contains(record.Path, "member") || strings.Contains(record.Path, "invite") {
			t.Fatal("role engine lifecycle changed membership")
		}
	}
	for _, text := range []string{planned.StdOut, planned.StdErr, created.StdOut, created.StdErr, updated.StdOut, updated.StdErr, failed.StdOut, failed.StdErr,
		updateErr.Error(), repaired.StdOut, repaired.StdErr, rejected.StdOut, rejected.StdErr, deleteErr.Error(), imported.StdOut, imported.StdErr} {
		if strings.Contains(text, "role-secret-sentinel") || strings.Contains(text, "engine-fixture-token") {
			t.Fatal("role engine diagnostics exposed fixture secrets")
		}
	}
}
