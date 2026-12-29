package resources

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/credentials"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

type CustomRole struct{}

type CustomRoleArgs struct {
	TeamID      *string         `pulumi:"teamId,optional"`
	Name        string          `pulumi:"name"`
	Description *string         `pulumi:"description,optional"`
	Statements  []RoleStatement `pulumi:"statements"`
}

type CustomRoleState struct {
	CustomRoleArgs
	RoleID           string   `pulumi:"roleId"`
	CreatorID        *string  `pulumi:"creatorId,optional"`
	CreateTime       *float64 `pulumi:"createTime,optional"`
	MetadataComplete bool     `pulumi:"metadataComplete"`
}

func (role *CustomRole) Annotate(a infer.Annotator) {
	a.SetToken("index", "CustomRole")
	a.Describe(&role, "A team custom role, not a membership assignment. Name, description, and statements update the same scoped metadata identity. Import v1/custom-role/<team-id>/<role-id>. In-use deletion fails without detaching members or escalating privileges. API authorization/entitlements remain authoritative.")
}

func (args *CustomRoleArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.TeamID, "Owning team ID or provider teamId convenience default. Team changes replace; no role transfer or member reassignment is attempted.")
	a.Describe(&args.Description, "Optional managed description. Omission preserves the current description; an explicit empty string clears its text. Import reconstructs available metadata.")
	a.Describe(&args.Statements, "Ordered allow/deny permission rules. Exact resources and effects are preserved. Explicit [] removes all statements; empty actions arrays are never broadened to wildcards.")
}

func (state *CustomRoleState) Annotate(a infer.Annotator) {
	a.Describe(&state.RoleID, "Canonical decimal role metadata ID. The Pulumi ID also includes the owning team.")
	a.Describe(&state.MetadataComplete, "Whether authoritative metadata was fully decoded. Known identities survive partial/uncertain outcomes; repair reads never automatically replay an accepted mutation.")
}

func (*CustomRole) WireDependencies(f infer.FieldSelector, _ *CustomRoleArgs, state *CustomRoleState) {
	f.OutputField(&state.RoleID).NeverSecret()
}

func (*CustomRole) Check(ctx context.Context, request infer.CheckRequest) (infer.CheckResponse[CustomRoleArgs], error) {
	inputs := request.NewInputs
	if inputs.Get("teamId").IsNull() {
		if runtime := configuration.FromContext(ctx); runtime != nil {
			if value := runtime.TeamIDValue(); !value.IsNull() {
				inputs = inputs.Set("teamId", value)
			}
		}
	}
	args, failures, err := infer.DefaultCheck[CustomRoleArgs](ctx, inputs)
	if err != nil || len(failures) != 0 {
		return infer.CheckResponse[CustomRoleArgs]{Inputs: args, Failures: failures}, err
	}
	args.Statements = roleStatementShape(args.Statements, inputs.Get("statements"))
	if !inputs.Get("teamId").IsComputed() {
		if _, err := roleTeamID(args.TeamID); err != nil {
			failures = append(failures, p.CheckFailure{Property: "teamId", Reason: err.Error()})
		}
	}
	if !inputs.Get("name").IsComputed() {
		if err := credentials.ValidateName(args.Name); err != nil {
			failures = append(failures, p.CheckFailure{Property: "name", Reason: err.Error()})
		}
	}
	if !inputs.Get("statements").HasComputed() {
		normalized, err := normalizeRoleStatements(args.Statements)
		if err != nil {
			failures = append(failures, p.CheckFailure{Property: "statements", Reason: err.Error()})
		} else {
			args.Statements = normalized
		}
	}
	return infer.CheckResponse[CustomRoleArgs]{Inputs: args, Failures: failures}, nil
}

func (*CustomRole) Diff(_ context.Context, request infer.DiffRequest[CustomRoleArgs, CustomRoleState]) (infer.DiffResponse, error) {
	diff := map[string]p.PropertyDiff{}
	if !equalOptional(request.Inputs.TeamID, request.State.TeamID) {
		diff["teamId"] = p.PropertyDiff{Kind: p.UpdateReplace, InputDiff: true}
	}
	for _, field := range []struct {
		name    string
		changed bool
	}{
		{"name", request.Inputs.Name != request.State.Name},
		{"description", request.Inputs.Description != nil && descriptionText(request.Inputs.Description) != descriptionText(request.State.Description)},
		{"statements", !equalRoleStatements(request.Inputs.Statements, request.State.Statements)},
	} {
		if field.changed {
			diff[field.name] = p.PropertyDiff{Kind: p.Update, InputDiff: true}
		}
	}
	if !request.State.MetadataComplete {
		diff["metadataComplete"] = p.PropertyDiff{Kind: p.Update, InputDiff: false}
	}
	return infer.DiffResponse{HasChanges: len(diff) != 0, DetailedDiff: diff}, nil
}

func (*CustomRole) Create(ctx context.Context, request infer.CreateRequest[CustomRoleArgs]) (infer.CreateResponse[CustomRoleState], error) {
	state := CustomRoleState{CustomRoleArgs: request.Inputs}
	if request.DryRun {
		if state.Statements == nil {
			state.Statements = []RoleStatement{}
		}
		if raw, ok := infer.GetRawRequest[p.CreateRequest](ctx); ok {
			state.Statements = roleStatementShape(state.Statements, raw.Properties.Get("statements"))
		}
		return infer.CreateResponse[CustomRoleState]{Output: state}, nil
	}
	team, err := roleTeamID(request.Inputs.TeamID)
	if err != nil {
		return infer.CreateResponse[CustomRoleState]{}, err
	}
	if err := credentials.ValidateName(request.Inputs.Name); err != nil {
		return infer.CreateResponse[CustomRoleState]{}, err
	}
	statements, err := wireRoleStatements(request.Inputs.Statements)
	if err != nil {
		return infer.CreateResponse[CustomRoleState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.CreateResponse[CustomRoleState]{}, err
	}
	body := api.CreateCustomRoleArgs{Name: request.Inputs.Name, Statements: statements}
	if request.Inputs.Description != nil {
		body.Description = nullable.NewNullableWithValue(*request.Inputs.Description)
	}
	remote, err := management.Call[api.CustomRoleResponse](ctx, client, "POST /teams/{team_id}/create_custom_role",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.CreateCustomRole(ctx, team, body)
		})
	if err != nil {
		return infer.CreateResponse[CustomRoleState]{}, err
	}
	roleID, err := identity.FormatInteger(remote.ID)
	if err != nil {
		return infer.CreateResponse[CustomRoleState]{}, errors.New("role creation returned no valid metadata identity; inspect remote state before explicitly retrying")
	}
	id, err := identity.Encode(identity.CustomRole, *request.Inputs.TeamID, roleID)
	if err != nil {
		return infer.CreateResponse[CustomRoleState]{}, err
	}
	state.RoleID = roleID
	response := infer.CreateResponse[CustomRoleState]{ID: id, Output: state}
	observed, err := customRoleState(remote, team, remote.ID)
	if err != nil {
		return response, partialCustomRole(err)
	}
	response.Output = observed
	return response, nil
}

func (*CustomRole) Read(ctx context.Context, request infer.ReadRequest[CustomRoleArgs, CustomRoleState]) (infer.ReadResponse[CustomRoleArgs, CustomRoleState], error) {
	team, role, err := decodeCustomRoleID(request.ID)
	if err != nil {
		return infer.ReadResponse[CustomRoleArgs, CustomRoleState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.ReadResponse[CustomRoleArgs, CustomRoleState]{}, err
	}
	remote, found, err := readCustomRole(ctx, client, team, role)
	if err != nil {
		return infer.ReadResponse[CustomRoleArgs, CustomRoleState]{}, err
	}
	if !found {
		return infer.ReadResponse[CustomRoleArgs, CustomRoleState]{}, nil
	}
	state, err := customRoleState(remote, team, role)
	if err != nil {
		return infer.ReadResponse[CustomRoleArgs, CustomRoleState]{}, err
	}
	inputs := state.CustomRoleArgs
	if request.State.RoleID != "" && request.Inputs.Description == nil {
		inputs.Description = nil
	}
	if request.Inputs.Description != nil && state.Description == nil {
		inputs.Description = new("")
	}
	return infer.ReadResponse[CustomRoleArgs, CustomRoleState]{ID: request.ID, Inputs: inputs, State: state}, nil
}

func (*CustomRole) Update(ctx context.Context, request infer.UpdateRequest[CustomRoleArgs, CustomRoleState]) (infer.UpdateResponse[CustomRoleState], error) {
	if request.DryRun {
		state := request.State
		state.CustomRoleArgs = request.Inputs
		if state.Statements == nil {
			state.Statements = []RoleStatement{}
		}
		if raw, ok := infer.GetRawRequest[p.UpdateRequest](ctx); ok {
			state.Statements = roleStatementShape(state.Statements, raw.Inputs.Get("statements"))
		}
		if request.Inputs.Description == nil {
			state.Description = request.State.Description
		}
		return infer.UpdateResponse[CustomRoleState]{Output: state}, nil
	}
	team, role, err := decodeCustomRoleID(request.ID)
	if err != nil {
		return infer.UpdateResponse[CustomRoleState]{}, err
	}
	desiredTeam, err := roleTeamID(request.Inputs.TeamID)
	if err != nil || team != desiredTeam {
		return infer.UpdateResponse[CustomRoleState]{}, errors.New("role team changes require replacement; no transfer or member reassignment is attempted")
	}
	if err := credentials.ValidateName(request.Inputs.Name); err != nil {
		return infer.UpdateResponse[CustomRoleState]{}, err
	}
	statements, err := wireRoleStatements(request.Inputs.Statements)
	if err != nil {
		return infer.UpdateResponse[CustomRoleState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.UpdateResponse[CustomRoleState]{}, err
	}
	remote, found, err := readCustomRole(ctx, client, team, role)
	if err != nil {
		return infer.UpdateResponse[CustomRoleState]{Output: request.State}, err
	}
	if !found {
		return infer.UpdateResponse[CustomRoleState]{Output: request.State}, errors.New("custom role is missing; refresh before explicitly planning its recreation")
	}
	prior, err := customRoleState(remote, team, role)
	if err != nil {
		return infer.UpdateResponse[CustomRoleState]{Output: request.State}, err
	}
	if roleMatches(request.Inputs, prior) {
		return infer.UpdateResponse[CustomRoleState]{Output: prior}, nil
	}
	body := api.UpdateCustomRoleArgs{ID: role, Name: request.Inputs.Name, Statements: statements, Description: remote.Description}
	if request.Inputs.Description != nil {
		body.Description = nullable.NewNullableWithValue(*request.Inputs.Description)
	}
	updated, err := management.Call[api.CustomRoleResponse](ctx, client, "POST /teams/{team_id}/update_custom_role",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.UpdateCustomRole(ctx, team, body)
		})
	if err != nil {
		var failure *management.Failure
		if errors.As(err, &failure) && failure.Uncertain {
			prior.MetadataComplete = false
			return infer.UpdateResponse[CustomRoleState]{Output: prior}, partialCustomRole(err)
		}
		return infer.UpdateResponse[CustomRoleState]{Output: prior}, err
	}
	state, err := customRoleState(updated, team, role)
	if err != nil {
		prior.MetadataComplete = false
		return infer.UpdateResponse[CustomRoleState]{Output: prior}, partialCustomRole(err)
	}
	return infer.UpdateResponse[CustomRoleState]{Output: state}, nil
}

func (*CustomRole) Delete(ctx context.Context, request infer.DeleteRequest[CustomRoleState]) (infer.DeleteResponse, error) {
	team, role, err := decodeCustomRoleID(request.ID)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	_, err = management.Call[struct{}](ctx, client, "POST /teams/{team_id}/delete_custom_role",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.DeleteCustomRole(ctx, team, api.DeleteCustomRoleArgs{ID: role})
		})
	var failure *management.Failure
	if errors.As(err, &failure) && failure.Code == "CustomRoleInUse" {
		return infer.DeleteResponse{}, fmt.Errorf("custom role is in use; change member assignments explicitly before retrying deletion; no members were reassigned: %w", err)
	}
	if isMissing(err) {
		return infer.DeleteResponse{}, nil
	}
	return infer.DeleteResponse{}, err
}

func roleTeamID(value *string) (int64, error) {
	if value == nil {
		return 0, errors.New("set an explicit teamId or provider teamId default")
	}
	return identity.ParseInteger(*value)
}

func decodeCustomRoleID(value string) (int64, int64, error) {
	parts, err := identity.Decode(identity.CustomRole, value)
	if err != nil {
		return 0, 0, err
	}
	team, err := identity.ParseInteger(parts[0])
	if err != nil {
		return 0, 0, err
	}
	role, err := identity.ParseInteger(parts[1])
	return team, role, err
}

func readCustomRole(ctx context.Context, client *management.Client, team, role int64) (api.CustomRoleResponse, bool, error) {
	var result api.CustomRoleResponse
	found := false
	seen := map[int64]bool{}
	err := management.WalkPages(ctx, 1000,
		func(ctx context.Context, cursor *string) (management.Page[api.CustomRoleResponse], error) {
			limit := int64(100)
			response, err := management.Call[api.ListCustomRolesResponse](ctx, client, "GET /teams/{team_id}/list_custom_roles",
				func(ctx context.Context, wire *api.Client) (*http.Response, error) {
					return wire.ListCustomRoles(ctx, team, &api.ListCustomRolesParams{Cursor: cursor, Limit: &limit})
				})
			return management.Page[api.CustomRoleResponse]{Items: response.Items, Pagination: response.Pagination}, err
		},
		func(item api.CustomRoleResponse) (bool, error) {
			if item.TeamID != team || seen[item.ID] {
				return false, errors.New("custom-role listing returned wrong-scope or duplicate metadata; refusing ambiguous ownership")
			}
			seen[item.ID] = true
			if item.ID == role {
				result, found = item, true
			}
			return true, nil
		})
	return result, found, err
}

func customRoleState(remote api.CustomRoleResponse, team, role int64) (CustomRoleState, error) {
	if remote.TeamID != team || remote.ID != role {
		return CustomRoleState{}, errors.New("custom-role response identity does not match the recorded team/role; inspect remote state")
	}
	roleID, err := identity.FormatInteger(role)
	if err != nil {
		return CustomRoleState{}, err
	}
	teamID, err := identity.FormatInteger(team)
	if err != nil {
		return CustomRoleState{}, err
	}
	statements, err := PublicRoleStatements(remote.Statements)
	if err != nil {
		return CustomRoleState{}, err
	}
	timestamp, err := identity.SafeTimestamp(remote.CreateTime)
	if err != nil {
		return CustomRoleState{}, err
	}
	state := CustomRoleState{CustomRoleArgs: CustomRoleArgs{TeamID: &teamID, Name: remote.Name, Description: management.OptionalQuery(remote.Description), Statements: statements},
		RoleID: roleID, CreateTime: &timestamp, MetadataComplete: true}
	if creator := management.OptionalQuery(remote.Creator); creator != nil {
		text, err := identity.FormatInteger(*creator)
		if err != nil {
			return CustomRoleState{}, err
		}
		state.CreatorID = &text
	}
	return state, nil
}

func descriptionText(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func roleMatches(args CustomRoleArgs, state CustomRoleState) bool {
	return args.Name == state.Name && equalRoleStatements(args.Statements, state.Statements) &&
		(args.Description == nil || descriptionText(args.Description) == descriptionText(state.Description))
}

func partialCustomRole(err error) error {
	return infer.ResourceInitFailedError{Reasons: []string{err.Error(), "Known custom-role identity retained. Refresh/reconcile metadata before explicitly retrying; no mutation was replayed and no members were reassigned."}}
}

// The pinned mapper omits nil slices, losing their unknown-marker paths.
// Preserve encodable shapes only where the actual request carries an unknown;
// the inference encoder restores those original markers. Missing known action
// arrays are not filled, and no prior-state permission is substituted.
func roleStatementShape(statements []RoleStatement, raw property.Value) []RoleStatement {
	if raw.IsComputed() {
		return []RoleStatement{}
	}
	if raw.IsArray() {
		for index := range statements {
			if index >= raw.AsArray().Len() {
				break
			}
			value := raw.AsArray().Get(index)
			if value.IsMap() && value.AsMap().Get("actions").IsComputed() {
				statements[index].Actions = new([]string{})
			}
		}
	}
	return statements
}
