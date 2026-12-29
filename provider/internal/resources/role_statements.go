package resources

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type RoleEffect string

const (
	AllowRoleEffect RoleEffect = "allow"
	DenyRoleEffect  RoleEffect = "deny"
)

func (RoleEffect) Values() []infer.EnumValue[RoleEffect] {
	return []infer.EnumValue[RoleEffect]{{Name: "Allow", Value: AllowRoleEffect}, {Name: "Deny", Value: DenyRoleEffect}}
}

type RoleStatement struct {
	Effect     RoleEffect `pulumi:"effect"`
	Actions    *[]string  `pulumi:"actions,optional"`
	AllActions bool       `pulumi:"allActions,optional"`
	Resource   string     `pulumi:"resource"`
}

func (statement *RoleStatement) Annotate(a infer.Annotator) {
	a.Describe(&statement.Effect, "Explicit allow or deny. No implicit grant or effect rewriting is performed.")
	a.Describe(&statement.Actions, "Exact pinned action names. Required unless allActions is true. Empty arrays grant no actions; '*' is not an array action. Order/duplicates normalize as a set without expanding permissions.")
	a.Describe(&statement.AllActions, "Explicitly use the API's wildcard action string '*'. Mutually exclusive with actions, even an empty array. Defaults to false; never inferred from an omitted or unknown list.")
	a.Describe(&statement.Resource, "Exact API resource selector, for example project:slug=my-app or project:*:deployment:type=prod. Preserved without trimming, wildcard expansion, or invented selector grammar.")
}

func normalizeRoleStatements(statements []RoleStatement) ([]RoleStatement, error) {
	result := make([]RoleStatement, len(statements))
	for index, statement := range statements {
		if !api.RoleStatementEffect(statement.Effect).Valid() {
			return nil, errors.New("role statement effect must be allow or deny")
		}
		if statement.Resource == "" || len(statement.Resource) > 4096 || !utf8.ValidString(statement.Resource) || strings.ContainsFunc(statement.Resource, unicode.IsControl) {
			return nil, errors.New("role statement resource must be nonempty UTF-8 selector metadata without control characters and at most 4096 bytes")
		}
		if statement.AllActions {
			if statement.Actions != nil {
				return nil, errors.New("allActions conflicts with an explicit actions array")
			}
		} else {
			if statement.Actions == nil {
				return nil, errors.New("role statement requires an explicit actions array or allActions true")
			}
			actions := make([]string, len(*statement.Actions))
			copy(actions, *statement.Actions)
			for _, action := range actions {
				if !api.RoleStatementAction(action).Valid() {
					return nil, errors.New("role statement contains an unsupported action; use exact pinned names or explicit allActions, not wildcard array entries")
				}
			}
			slices.Sort(actions)
			statement.Actions = new(slices.Compact(actions))
		}
		result[index] = statement
	}
	return result, nil
}

func wireRoleStatements(statements []RoleStatement) ([]api.RoleStatement, error) {
	normalized, err := normalizeRoleStatements(statements)
	if err != nil {
		return nil, err
	}
	result := make([]api.RoleStatement, len(normalized))
	for index, statement := range normalized {
		var actions api.RoleStatementActions
		if statement.AllActions {
			if err := actions.FromRoleStatementWildcardAction(api.RoleStatementWildcardAction("*")); err != nil {
				return nil, errors.New("cannot encode explicit role wildcard")
			}
		} else {
			list := make(api.RoleStatementActions1, len(*statement.Actions))
			for index, action := range *statement.Actions {
				list[index] = api.RoleStatementAction(action)
			}
			if err := actions.FromRoleStatementActions1(list); err != nil {
				return nil, errors.New("cannot encode role action list")
			}
		}
		result[index] = api.RoleStatement{Effect: api.RoleStatementEffect(statement.Effect), Actions: actions, Resource: statement.Resource}
	}
	return result, nil
}

// PublicRoleStatements preserves API permission meaning for resources and queries.
func PublicRoleStatements(statements []api.RoleStatement) ([]RoleStatement, error) {
	result := make([]RoleStatement, len(statements))
	for index, statement := range statements {
		value := RoleStatement{Effect: RoleEffect(statement.Effect), Resource: statement.Resource}
		if wildcard, err := statement.Actions.AsRoleStatementWildcardAction(); err == nil && wildcard.Valid() {
			value.AllActions = true
		} else {
			list, err := statement.Actions.AsRoleStatementActions1()
			if err != nil || list == nil {
				return nil, errors.New("unsupported role action response variant; refusing to infer wildcard permissions")
			}
			actions := make([]string, len(list))
			for index, action := range list {
				actions[index] = string(action)
			}
			value.Actions = &actions
		}
		result[index] = value
	}
	return normalizeRoleStatements(result)
}

func equalRoleStatements(a, b []RoleStatement) bool {
	left, leftErr := normalizeRoleStatements(a)
	right, rightErr := normalizeRoleStatements(b)
	return leftErr == nil && rightErr == nil && reflect.DeepEqual(left, right)
}
