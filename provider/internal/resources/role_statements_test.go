package resources

import (
	"encoding/json"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
)

func TestRoleStatementsPreserveMeaningAndExplicitWildcard(t *testing.T) {
	actions := []string{"deployment:view", "project:view", "project:view"}
	none := []string{}
	input := []RoleStatement{
		{Effect: AllowRoleEffect, Actions: &actions, Resource: "project:slug=my-app"},
		{Effect: DenyRoleEffect, AllActions: true, Resource: "project:*:deployment:type=prod"},
		{Effect: AllowRoleEffect, Actions: &none, Resource: "project:tag=none"},
	}
	wire, err := wireRoleStatements(input)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := PublicRoleStatements(wire)
	if err != nil || !equalRoleStatements(input, roundTrip) || roundTrip[1].Effect != DenyRoleEffect ||
		roundTrip[0].Resource != "project:slug=my-app" || roundTrip[2].AllActions || roundTrip[2].Actions == nil || len(*roundTrip[2].Actions) != 0 {
		t.Fatal("role statement round trip changed permission meaning")
	}
	variant, err := wire[1].Actions.AsRoleStatementWildcardAction()
	if err != nil || variant != "*" {
		t.Fatal("explicit wildcard did not use the API string variant")
	}
	list, err := wire[2].Actions.AsRoleStatementActions1()
	if err != nil || list == nil || len(list) != 0 {
		t.Fatal("empty action list was broadened or encoded null")
	}
	if len(actions) != 3 || actions[0] != "deployment:view" {
		t.Fatal("role normalization mutated caller input")
	}
	reordered := []RoleStatement{input[1], input[0], input[2]}
	if equalRoleStatements(input, reordered) {
		t.Fatal("statement ordering was silently discarded")
	}
	empty, err := wireRoleStatements(nil)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatal("empty role statement set must remain an explicit array")
	}
}

func TestRoleStatementsFailClosed(t *testing.T) {
	for _, value := range []RoleStatement{
		{Effect: RoleEffect("other"), AllActions: true, Resource: "project:*"},
		{Effect: AllowRoleEffect, AllActions: true, Resource: ""},
		{Effect: AllowRoleEffect, AllActions: true, Resource: "bad\nselector"},
		{Effect: AllowRoleEffect, Resource: "project:*"},
		{Effect: AllowRoleEffect, AllActions: true, Actions: new([]string{}), Resource: "project:*"},
		{Effect: AllowRoleEffect, Actions: new([]string{"*"}), Resource: "project:*"},
		{Effect: AllowRoleEffect, Actions: new([]string{"invented:action"}), Resource: "project:*"},
	} {
		if _, err := wireRoleStatements([]RoleStatement{value}); err == nil {
			t.Fatal("invalid role statement accepted")
		}
	}
	for _, raw := range []string{`null`, `"project:*"`, `["*"]`, `["invented:action"]`} {
		var actions api.RoleStatementActions
		if err := json.Unmarshal([]byte(raw), &actions); err != nil {
			t.Fatal(err)
		}
		if _, err := PublicRoleStatements([]api.RoleStatement{{Effect: api.RoleStatementEffect("allow"), Actions: actions, Resource: "project:*"}}); err == nil {
			t.Fatal("unrecognized response actions became a usable grant")
		}
	}
}
