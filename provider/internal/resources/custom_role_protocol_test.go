package resources_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

const roleURN = resource.URN("urn:pulumi:test::fixtures::convex:index:CustomRole::role")
const roleID = "v1/custom-role/1/9007199254740993"

func roleStatementValue(effect string, actions []string, selector string) property.Value {
	values := make([]property.Value, len(actions))
	for index, value := range actions {
		values[index] = property.New(value)
	}
	return property.New(property.NewMap(map[string]property.Value{"effect": property.New(effect), "actions": property.New(values), "resource": property.New(selector)}))
}

func roleInputs() property.Map {
	return property.NewMap(map[string]property.Value{
		"name": property.New("Read metadata"), "statements": property.New([]property.Value{
			roleStatementValue("allow", []string{"deployment:view", "project:view", "project:view"}, "project:slug=my-app"),
			property.New(property.NewMap(map[string]property.Value{"effect": property.New("deny"), "allActions": property.New(true), "resource": property.New("project:*:deployment:type=prod")})),
		}),
	})
}

func emptyAPIRole(id int64) api.CustomRoleResponse {
	return api.CustomRoleResponse{ID: id, TeamID: 1, Name: "Unrelated", Statements: []api.RoleStatement{}, CreateTime: 100}
}

func TestCustomRoleProtocol201LaterPageImportUpdateAndStableIdentity(t *testing.T) {
	fixture := testutil.NewAPI(t)
	remote := testutil.AttachCustomRoles(t, fixture)
	remote.Items = []api.CustomRoleResponse{emptyAPIRole(0)}
	server := protocolServer(t, fixture)
	checked, err := server.Check(p.CheckRequest{Urn: roleURN, Inputs: roleInputs()})
	if err != nil || len(checked.Failures) != 0 || checked.Inputs.Get("teamId").AsString() != "1" {
		t.Fatal("role Check lost provider team default or rejected valid statements")
	}
	created, err := server.Create(p.CreateRequest{Urn: roleURN, Properties: checked.Inputs})
	if err != nil || created.ID != roleID || created.Properties.Get("roleId").AsString() != "9007199254740993" || !created.Properties.Get("metadataComplete").AsBool() {
		t.Fatalf("typed 201 role creation lost exact scoped identity: %v", err)
	}
	if len(fixture.Records()) != 1 || remote.Creates != 1 {
		t.Fatal("typed role creation added hidden writes or unnecessary reads")
	}
	wire := remote.CreateBodies[0].Statements
	all, err := wire[1].Actions.AsRoleStatementWildcardAction()
	if err != nil || all != "*" || wire[1].Effect != api.RoleStatementEffect("deny") || wire[1].Resource != "project:*:deployment:type=prod" {
		t.Fatal("role create changed allow/deny, wildcard, or resource meaning")
	}
	imported, err := server.Read(p.ReadRequest{Urn: roleURN, ID: created.ID})
	if err != nil || imported.ID != roleID || remote.Reads != 2 {
		t.Fatal("role import did not locate the later-page identity")
	}
	noop, err := server.Diff(p.DiffRequest{Urn: roleURN, ID: created.ID, State: imported.Properties, OldInputs: imported.Inputs, Inputs: checked.Inputs})
	if err != nil || noop.HasChanges {
		t.Fatal("normalized role import did not converge")
	}
	desired := checked.Inputs.Set("name", property.New("Renamed metadata role")).
		Set("description", property.New("")).
		Set("statements", property.New([]property.Value{roleStatementValue("deny", []string{"deployment:data:write"}, "project:tag=prod")}))
	planned, err := server.Update(p.UpdateRequest{Urn: roleURN, ID: created.ID, State: created.Properties, OldInputs: checked.Inputs, Inputs: desired, DryRun: true})
	if err != nil || fixture.WriteCount() != 1 || planned.Properties.Get("name").AsString() != "Renamed metadata role" {
		t.Fatal("role update preview mutated or lost planned metadata")
	}
	diff, err := server.Diff(p.DiffRequest{Urn: roleURN, ID: created.ID, State: created.Properties, OldInputs: checked.Inputs, Inputs: desired})
	if err != nil || diff.DetailedDiff["statements"].Kind != p.Update || diff.DetailedDiff["name"].Kind != p.Update {
		t.Fatal("role metadata/permission edits incorrectly require replacement")
	}
	updated, err := server.Update(p.UpdateRequest{Urn: roleURN, ID: created.ID, State: created.Properties, OldInputs: checked.Inputs, Inputs: desired})
	if err != nil || updated.Properties.Get("roleId").AsString() != "9007199254740993" || remote.Updates != 1 {
		t.Fatalf("role update changed stable ID or failed: %v", err)
	}
	noop, err = server.Diff(p.DiffRequest{Urn: roleURN, ID: created.ID, State: updated.Properties, OldInputs: desired, Inputs: desired})
	if err != nil || noop.HasChanges {
		t.Fatal("updated role does not converge")
	}
	if _, err := server.Update(p.UpdateRequest{Urn: roleURN, ID: created.ID, State: updated.Properties, OldInputs: desired, Inputs: desired}); err != nil || remote.Updates != 1 {
		t.Fatal("unchanged role update replayed a mutation")
	}
	if err := server.Delete(p.DeleteRequest{Urn: roleURN, ID: created.ID, Properties: updated.Properties}); err != nil {
		t.Fatal(err)
	}
	if remote.DeleteBodies[0].ID != 9007199254740993 || len(remote.Items) != 1 || remote.Items[0].ID != 0 {
		t.Fatal("role deletion lost exact integer identity or affected unrelated role")
	}
	if err := server.Delete(p.DeleteRequest{Urn: roleURN, ID: created.ID, Properties: updated.Properties}); err != nil {
		t.Fatal("already-absent role deletion was not idempotent")
	}
}

func TestCustomRoleProtocolValidationUnknownsAndScopeReplacement(t *testing.T) {
	fixture := testutil.NewAPI(t)
	server := protocolServer(t, fixture)
	unknown := roleInputs().Set("teamId", property.New(property.Computed)).Set("statements", property.New(property.Computed))
	checked, err := server.Check(p.CheckRequest{Urn: roleURN, Inputs: unknown})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("statements").IsComputed() {
		t.Fatalf("role Check lost statement/scope unknowns: err=%v failures=%v computed=%v", err, checked.Failures, checked.Inputs.Get("statements").IsComputed())
	}
	planned, err := server.Create(p.CreateRequest{Urn: roleURN, Properties: checked.Inputs, DryRun: true})
	if err != nil || !planned.Properties.Get("roleId").IsComputed() || !planned.Properties.Get("statements").IsComputed() || len(fixture.Records()) != 0 {
		t.Fatal("unknown role preview invented an identity or contacted API")
	}
	nested := roleInputs().Set("statements", property.New([]property.Value{
		property.New(property.NewMap(map[string]property.Value{"effect": property.New("allow"), "actions": property.New(property.Computed), "resource": property.New("project:tag=prod")})),
	}))
	nestedCheck, err := server.Check(p.CheckRequest{Urn: roleURN, Inputs: nested})
	if err != nil || len(nestedCheck.Failures) != 0 || !nestedCheck.Inputs.Get("statements").AsArray().Get(0).AsMap().Get("actions").IsComputed() {
		t.Fatal("nested unknown role actions were replaced by a known list or wildcard")
	}
	nestedPreview, err := server.Create(p.CreateRequest{Urn: roleURN, Properties: nestedCheck.Inputs, DryRun: true})
	if err != nil || !nestedPreview.Properties.Get("statements").HasComputed() || len(fixture.Records()) != 0 {
		t.Fatal("role create preview substituted nested unknown action permissions")
	}
	updatedPreview, err := server.Update(p.UpdateRequest{Urn: roleURN, ID: "v1/custom-role/1/0", State: property.NewMap(map[string]property.Value{
		"teamId": property.New("1"), "name": property.New("Old"), "statements": property.New([]property.Value{}), "roleId": property.New("0"), "metadataComplete": property.New(true),
	}), Inputs: nestedCheck.Inputs, DryRun: true})
	if err != nil || !updatedPreview.Properties.Get("statements").HasComputed() || len(fixture.Records()) != 0 {
		t.Fatal("role update preview substituted nested unknown action permissions")
	}
	for _, input := range []property.Map{
		roleInputs().Set("teamId", property.New("01")),
		roleInputs().Set("name", property.New("")),
		roleInputs().Delete("statements"),
		roleInputs().Set("statements", property.New([]property.Value{roleStatementValue("allow", []string{"*"}, "project:*")})),
		roleInputs().Set("statements", property.New([]property.Value{roleStatementValue("invented", []string{"project:view"}, "project:*")})),
	} {
		checked, err := server.Check(p.CheckRequest{Urn: roleURN, Inputs: input})
		if err != nil || len(checked.Failures) == 0 || len(fixture.Records()) != 0 {
			t.Fatal("invalid role input was accepted or contacted API")
		}
	}
}

func TestCustomRoleProtocolDescriptionPreservationAndEmptyStatements(t *testing.T) {
	fixture := testutil.NewAPI(t)
	remote := testutil.AttachCustomRoles(t, fixture)
	role := emptyAPIRole(0)
	role.Description = nullable.NewNullableWithValue("External description")
	remote.Items = []api.CustomRoleResponse{role}
	server := protocolServer(t, fixture)
	imported, err := server.Read(p.ReadRequest{Urn: roleURN, ID: "v1/custom-role/1/0"})
	if err != nil {
		t.Fatal(err)
	}
	desired := imported.Inputs.Delete("description").Set("name", property.New("Updated"))
	updated, err := server.Update(p.UpdateRequest{Urn: roleURN, ID: imported.ID, State: imported.Properties, OldInputs: imported.Inputs, Inputs: desired})
	if err != nil || remote.UpdateBodies[0].Description.GetOrEmpty() != "External description" || len(remote.UpdateBodies[0].Statements) != 0 {
		t.Fatal("unmanaged role description or empty policy meaning was changed")
	}
	refreshed, err := server.Read(p.ReadRequest{Urn: roleURN, ID: imported.ID, Properties: updated.Properties, Inputs: desired})
	if err != nil || !refreshed.Inputs.Get("description").IsNull() {
		t.Fatal("refresh adopted unmanaged role description")
	}
	diff, err := server.Diff(p.DiffRequest{Urn: roleURN, ID: imported.ID, State: updated.Properties, OldInputs: desired, Inputs: desired.Set("teamId", property.New("2"))})
	if err != nil || diff.DetailedDiff["teamId"].Kind != p.UpdateReplace {
		t.Fatal("role team change was not a scoped replacement")
	}
	before := fixture.WriteCount()
	if _, err := server.Update(p.UpdateRequest{Urn: roleURN, ID: imported.ID, State: updated.Properties, Inputs: desired.Set("teamId", property.New("2"))}); err == nil || fixture.WriteCount() != before {
		t.Fatal("direct Update bypassed team replacement safety")
	}
}

func TestCustomRoleProtocolReadsFailClosed(t *testing.T) {
	for _, failure := range []string{"forbidden", "transient", "incomplete", "repeated", "duplicate", "wrong-team"} {
		t.Run(failure, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			remote := testutil.AttachCustomRoles(t, fixture)
			remote.Items = []api.CustomRoleResponse{emptyAPIRole(0), emptyAPIRole(1)}
			switch failure {
			case "forbidden":
				remote.ListStatus = http.StatusForbidden
			case "transient":
				remote.ListStatus = http.StatusServiceUnavailable
			case "incomplete":
				remote.Pagination = &api.PaginationMetadata{HasMore: true}
			case "repeated":
				remote.Pagination = &api.PaginationMetadata{HasMore: true, NextCursor: nullable.NewNullableWithValue("role-page-1")}
			case "duplicate":
				remote.Items[1].ID = 0
			case "wrong-team":
				remote.WrongResponseTeam = true
			}
			server := protocolServer(t, fixture)
			_, err := server.Read(p.ReadRequest{Urn: roleURN, ID: "v1/custom-role/1/0"})
			if err == nil || strings.Contains(err.Error(), "role-secret-sentinel") || fixture.WriteCount() != 0 {
				t.Fatal("failed/incomplete role lookup reported authoritative state or leaked metadata")
			}
		})
	}
}

func TestCustomRoleProtocolPartialCreationAndUncertainUpdateRepair(t *testing.T) {
	fixture := testutil.NewAPI(t)
	remote := testutil.AttachCustomRoles(t, fixture)
	remote.CreateTime = 1 << 53
	server := protocolServer(t, fixture)
	checked, err := server.Check(p.CheckRequest{Urn: roleURN, Inputs: roleInputs()})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatal(err)
	}
	created, err := server.Create(p.CreateRequest{Urn: roleURN, Properties: checked.Inputs})
	if err == nil || created.PartialState == nil || created.ID != roleID || created.Properties.Get("metadataComplete").AsBool() {
		t.Fatal("accepted role creation lost known identity on unusable metadata")
	}
	remote.Items[0].CreateTime = 100
	repaired, err := server.Update(p.UpdateRequest{Urn: roleURN, ID: created.ID, State: created.Properties, OldInputs: checked.Inputs, Inputs: checked.Inputs})
	if err != nil || !repaired.Properties.Get("metadataComplete").AsBool() || remote.Creates != 1 || remote.Updates != 0 {
		t.Fatal("role metadata repair replayed accepted creation")
	}
	for _, failure := range []string{"lost-response", "wrong-ID"} {
		desired := checked.Inputs.Set("name", property.New(failure))
		if failure == "lost-response" {
			remote.UpdateAfterWriteStatus = http.StatusServiceUnavailable
		} else {
			remote.WrongResponseID = true
		}
		partial, err := server.Update(p.UpdateRequest{Urn: roleURN, ID: created.ID, State: repaired.Properties, OldInputs: checked.Inputs, Inputs: desired})
		if err == nil || partial.PartialState == nil || partial.Properties.Get("roleId").AsString() != "9007199254740993" || strings.Contains(err.Error(), "role-secret-sentinel") {
			t.Fatal("uncertain role update lost prior stable identity or leaked data")
		}
		before := remote.Updates
		remote.UpdateAfterWriteStatus, remote.WrongResponseID = 0, false
		repaired, err = server.Update(p.UpdateRequest{Urn: roleURN, ID: created.ID, State: partial.Properties, OldInputs: checked.Inputs, Inputs: desired})
		if err != nil || remote.Updates != before || !repaired.Properties.Get("metadataComplete").AsBool() {
			t.Fatal("repair of accepted role update replayed mutation")
		}
	}
}

func TestCustomRoleProtocolInUseAndRejectedMutationsNeverReassign(t *testing.T) {
	fixture := testutil.NewAPI(t)
	remote := testutil.AttachCustomRoles(t, fixture)
	server := protocolServer(t, fixture)
	checked, err := server.Check(p.CheckRequest{Urn: roleURN, Inputs: roleInputs()})
	if err != nil {
		t.Fatal(err)
	}
	created, err := server.Create(p.CreateRequest{Urn: roleURN, Properties: checked.Inputs})
	if err != nil {
		t.Fatal(err)
	}
	remote.DeleteStatus, remote.DeleteCode = http.StatusConflict, "CustomRoleInUse"
	before := len(fixture.Records())
	err = server.Delete(p.DeleteRequest{Urn: roleURN, ID: created.ID, Properties: created.Properties})
	var failure *management.Failure
	if err == nil || !errors.As(err, &failure) || failure.Code != "CustomRoleInUse" || !strings.Contains(err.Error(), "assignments explicitly") ||
		strings.Contains(err.Error(), "role-secret-sentinel") || remote.Deletes != 1 || len(remote.Items) != 1 || len(fixture.Records()) != before+1 {
		t.Fatal("role-in-use error was hidden, escalated, replayed, or leaked")
	}
	remote.UpdateStatus = http.StatusForbidden
	_, err = server.Update(p.UpdateRequest{Urn: roleURN, ID: created.ID, State: created.Properties, Inputs: checked.Inputs.Set("name", property.New("Denied edit"))})
	if err == nil || remote.Creates != 1 || remote.Deletes != 1 || remote.Updates != 1 || remote.Items[0].Name != "Read metadata" {
		t.Fatal("denied role update recreated/deleted role or silently escalated")
	}
	for _, record := range fixture.Records() {
		if strings.Contains(record.Path, "member") || strings.Contains(record.Path, "invite") {
			t.Fatal("role operation changed membership")
		}
	}
	remote.DeleteStatus = http.StatusNotFound
	err = server.Delete(p.DeleteRequest{Urn: roleURN, ID: created.ID, Properties: created.Properties})
	if err == nil || !errors.As(err, &failure) || failure.Code != "CustomRoleInUse" || remote.Deletes != 2 {
		t.Fatal("explicit role-in-use code was mistaken for absence because of its HTTP status")
	}
}

func TestCustomRoleProtocolUnexpectedCreateStatusDoesNotReplay(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNoContent, http.StatusForbidden, http.StatusServiceUnavailable} {
		fixture := testutil.NewAPI(t)
		remote := testutil.AttachCustomRoles(t, fixture)
		remote.CreateStatus = status
		server := protocolServer(t, fixture)
		checked, err := server.Check(p.CheckRequest{Urn: roleURN, Inputs: roleInputs()})
		if err != nil {
			t.Fatal(err)
		}
		_, err = server.Create(p.CreateRequest{Urn: roleURN, Properties: checked.Inputs})
		if err == nil || remote.Creates != 1 || fixture.WriteCount() != 1 || strings.Contains(err.Error(), "role-secret-sentinel") {
			t.Fatal("unexpected custom-role creation response was accepted or replayed")
		}
	}
}

func TestRoleWireJSONDoesNotPromoteEmptyActions(t *testing.T) {
	fixture := testutil.NewAPI(t)
	testutil.AttachCustomRoles(t, fixture)
	server := protocolServer(t, fixture)
	args := roleInputs().Set("statements", property.New([]property.Value{roleStatementValue("allow", []string{}, "project:tag=none")}))
	checked, err := server.Check(p.CheckRequest{Urn: roleURN, Inputs: args})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatal("empty exact action set rejected")
	}
	if _, err := server.Create(p.CreateRequest{Urn: roleURN, Properties: checked.Inputs}); err != nil {
		t.Fatal(err)
	}
	var body struct {
		Statements []struct {
			Actions json.RawMessage `json:"actions"`
		} `json:"statements"`
	}
	if err := json.Unmarshal(fixture.Records()[0].Body, &body); err != nil || string(body.Statements[0].Actions) != "[]" {
		t.Fatal("empty actions were expanded or changed to null")
	}
}
