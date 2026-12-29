package operations

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/oapi-codegen/nullable"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type InvitationRole string

func (InvitationRole) Values() []infer.EnumValue[InvitationRole] {
	return []infer.EnumValue[InvitationRole]{{Name: "Admin", Value: "admin"}, {Name: "Developer", Value: "developer"}, {Name: "Custom", Value: "custom"}}
}

type MemberRole string

func (MemberRole) Values() []infer.EnumValue[MemberRole] {
	return []infer.EnumValue[MemberRole]{{Name: "Admin", Value: "admin"}, {Name: "Developer", Value: "developer"}}
}

type InvitationTarget struct {
	Email string `pulumi:"email" provider:"secret"`
}

func (target *InvitationTarget) Annotate(a infer.Annotator) {
	a.Describe(&target.Email, "Exact invitation email address (secret). A changed address deliberately requests another action; display-name forms and surrounding whitespace are rejected.")
}

type TeamInvitationArgs struct {
	ExecutionArgs
	TeamScope
	InvitationTarget
	Role        InvitationRole `pulumi:"role"`
	CustomRoles *[]string      `pulumi:"customRoles,optional"`
}

type TeamInvitationState struct {
	TeamInvitationArgs
	Receipt
}

type TeamInvitation struct {
	Controller[TeamInvitationArgs, TeamInvitationState]
}

func (operation *TeamInvitation) Annotate(a infer.Annotator) {
	a.SetToken("operations", "TeamInvitation")
	a.Describe(&operation, "PAT-only invitation submission receipt. Requires admin/developer without customRoles, or custom with a nonempty exact list of role IDs. Submitted is API acceptance, not member acceptance. Refresh does not recreate an accepted invitation; deleting this receipt neither cancels it nor removes a member. Import/static lookup unsupported.")
}

func (args *TeamInvitationArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.Role, "Required role: admin/developer forbid customRoles; custom requires a nonempty customRoles list.")
	a.Describe(&args.CustomRoles, "Exact canonical decimal custom-role IDs, required only for role custom. Empty and duplicate lists are rejected; no automatic role creation, expansion or lookup.")
}

func (operation *TeamInvitation) WireDependencies(f infer.FieldSelector, args *TeamInvitationArgs, state *TeamInvitationState) {
	operation.Controller.WireDependencies(f, args, state)
	f.OutputField(&state.Email).AlwaysSecret()
}

func NewTeamInvitation() (*TeamInvitation, error) {
	controller, err := NewController(Definition[TeamInvitationArgs, TeamInvitationState]{
		Kind: "team-invitation", Operation: "POST /teams/{team_id}/invite_team_member", Defaults: teamDefaults,
		NewState: func(args TeamInvitationArgs) TeamInvitationState {
			return TeamInvitationState{TeamInvitationArgs: args}
		},
		Inputs:    func(state TeamInvitationState) TeamInvitationArgs { return state.TeamInvitationArgs },
		Receipt:   func(state *TeamInvitationState) *Receipt { return &state.Receipt },
		Validate:  validateInvitation,
		Preflight: func(ctx context.Context, _ TeamInvitationArgs) error { return requireMembershipPAT(ctx) },
		Execute: func(ctx context.Context, args TeamInvitationArgs, _ *TeamInvitationState, attempt *Attempt) error {
			team, err := scopeTeamID(args.TeamScope)
			if err != nil {
				return err
			}
			client, err := operationClient(ctx)
			if err != nil {
				return err
			}
			body := api.CreateInvitationArgs{Email: args.Email, Role: api.Role(args.Role)}
			if args.CustomRoles != nil {
				roles, err := membershipRoleIDs(args.CustomRoles)
				if err != nil {
					return err
				}
				body.CustomRoles = nullable.NewNullableWithValue(roles)
			}
			_, err = Submit[struct{}](ctx, attempt, client, func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.InviteTeamMember(ctx, team, body)
			})
			return err
		},
	})
	if err != nil {
		return nil, err
	}
	return &TeamInvitation{Controller: *controller}, nil
}

type TeamInvitationCancellationArgs struct {
	ExecutionArgs
	TeamScope
	InvitationTarget
}

type TeamInvitationCancellationState struct {
	TeamInvitationCancellationArgs
	Receipt
}

type TeamInvitationCancellation struct {
	Controller[TeamInvitationCancellationArgs, TeamInvitationCancellationState]
}

func (operation *TeamInvitationCancellation) Annotate(a infer.Annotator) {
	a.SetToken("operations", "TeamInvitationCancellation")
	a.Describe(&operation, "PAT-only explicit cancellation of a pending invitation by exact email. API acceptance is submitted, not proof of a membership change. Already accepted invitations are not member removals; API rejection remains an error. Refresh does not replay and receipt deletion does not reinvite or restore permissions. Import/static lookup unsupported.")
}

func (operation *TeamInvitationCancellation) WireDependencies(f infer.FieldSelector, args *TeamInvitationCancellationArgs, state *TeamInvitationCancellationState) {
	operation.Controller.WireDependencies(f, args, state)
	f.OutputField(&state.Email).AlwaysSecret()
}

func NewTeamInvitationCancellation() (*TeamInvitationCancellation, error) {
	controller, err := NewController(Definition[TeamInvitationCancellationArgs, TeamInvitationCancellationState]{
		Kind: "team-invitation-cancellation", Operation: "POST /teams/{team_id}/cancel_team_member_invite", Defaults: teamDefaults,
		NewState: func(args TeamInvitationCancellationArgs) TeamInvitationCancellationState {
			return TeamInvitationCancellationState{TeamInvitationCancellationArgs: args}
		},
		Inputs: func(state TeamInvitationCancellationState) TeamInvitationCancellationArgs {
			return state.TeamInvitationCancellationArgs
		},
		Receipt: func(state *TeamInvitationCancellationState) *Receipt { return &state.Receipt },
		Validate: func(args TeamInvitationCancellationArgs) error {
			return validateInvitationTarget(args.TeamScope, args.InvitationTarget)
		},
		Preflight: func(ctx context.Context, _ TeamInvitationCancellationArgs) error { return requireMembershipPAT(ctx) },
		Execute: func(ctx context.Context, args TeamInvitationCancellationArgs, _ *TeamInvitationCancellationState, attempt *Attempt) error {
			team, err := scopeTeamID(args.TeamScope)
			if err != nil {
				return err
			}
			client, err := operationClient(ctx)
			if err != nil {
				return err
			}
			_, err = Submit[struct{}](ctx, attempt, client, func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.CancelTeamMemberInvite(ctx, team, api.CancelInvitationArgs{Email: args.Email})
			})
			return err
		},
	})
	if err != nil {
		return nil, err
	}
	return &TeamInvitationCancellation{Controller: *controller}, nil
}

type TeamMemberRoleChangeArgs struct {
	ExecutionArgs
	TeamScope
	MemberID    string      `pulumi:"memberId"`
	Role        *MemberRole `pulumi:"role,optional"`
	CustomRoles *[]string   `pulumi:"customRoles,optional"`
}

type TeamMemberRoleChangeState struct {
	TeamMemberRoleChangeArgs
	Receipt
}

type TeamMemberRoleChange struct {
	Controller[TeamMemberRoleChangeArgs, TeamMemberRoleChangeState]
}

func (operation *TeamMemberRoleChange) Annotate(a infer.Annotator) {
	a.SetToken("operations", "TeamMemberRoleChange")
	a.Describe(&operation, "PAT-only explicit member role change. Select exactly one built-in role (admin/developer) or a nonempty exact customRoles list. Submitted records API acceptance, not continuous permission ownership. Refresh never reapplies permissions; deleting this receipt never restores previous permissions or membership. Import/static lookup unsupported.")
}

func (args *TeamMemberRoleChangeArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.MemberID, "Exact canonical decimal member ID, not an email, invitation ID, or JavaScript number.")
	a.Describe(&args.Role, "Built-in admin/developer role, mutually exclusive with customRoles. The value custom is not accepted here.")
	a.Describe(&args.CustomRoles, "Nonempty exact canonical decimal custom-role IDs; replaces the member's custom roles and sets its role to custom. Mutually exclusive with role; empty does not mean clear or grant all.")
}

func NewTeamMemberRoleChange() (*TeamMemberRoleChange, error) {
	controller, err := NewController(Definition[TeamMemberRoleChangeArgs, TeamMemberRoleChangeState]{
		Kind: "team-member-role-change", Operation: "POST /teams/{team_id}/update_team_member_role", Defaults: teamDefaults,
		NewState: func(args TeamMemberRoleChangeArgs) TeamMemberRoleChangeState {
			return TeamMemberRoleChangeState{TeamMemberRoleChangeArgs: args}
		},
		Inputs:    func(state TeamMemberRoleChangeState) TeamMemberRoleChangeArgs { return state.TeamMemberRoleChangeArgs },
		Receipt:   func(state *TeamMemberRoleChangeState) *Receipt { return &state.Receipt },
		Validate:  validateMemberRoleChange,
		Preflight: func(ctx context.Context, _ TeamMemberRoleChangeArgs) error { return requireMembershipPAT(ctx) },
		Execute: func(ctx context.Context, args TeamMemberRoleChangeArgs, _ *TeamMemberRoleChangeState, attempt *Attempt) error {
			team, err := scopeTeamID(args.TeamScope)
			if err != nil {
				return err
			}
			member, err := identity.ParseInteger(args.MemberID)
			if err != nil {
				return err
			}
			body := api.UpdateTeamMemberRoleArgs{MemberID: member}
			if args.Role != nil {
				body.Role = nullable.NewNullableWithValue(api.Role(*args.Role))
			}
			if args.CustomRoles != nil {
				roles, err := membershipRoleIDs(args.CustomRoles)
				if err != nil {
					return err
				}
				body.CustomRoles = nullable.NewNullableWithValue(roles)
			}
			client, err := operationClient(ctx)
			if err != nil {
				return err
			}
			_, err = Submit[struct{}](ctx, attempt, client, func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.UpdateTeamMemberRole(ctx, team, body)
			})
			return err
		},
	})
	if err != nil {
		return nil, err
	}
	return &TeamMemberRoleChange{Controller: *controller}, nil
}

func requireMembershipPAT(ctx context.Context) error {
	runtime := configuration.FromContext(ctx)
	if runtime == nil {
		return errors.New("membership operation requires a configured provider")
	}
	kind := runtime.Config().CredentialContext
	if kind == nil || *kind != configuration.PersonalAccessToken {
		return errors.New("membership operations require explicit personalAccessToken credentialContext; OAuth/team/project/unknown contexts and saved-login fallbacks are unsupported")
	}
	return nil
}

func validateInvitationTarget(scope TeamScope, target InvitationTarget) error {
	if _, err := scopeTeamID(scope); err != nil {
		return err
	}
	parsed, err := mail.ParseAddress(target.Email)
	if err != nil || parsed.Name != "" || parsed.Address != target.Email || strings.TrimSpace(target.Email) != target.Email || strings.ContainsAny(target.Email, "\r\n") {
		return errors.New("email must be an exact address without display name, whitespace padding or control characters")
	}
	return nil
}

func membershipRoleIDs(values *[]string) ([]int64, error) {
	if values == nil || len(*values) == 0 {
		return nil, errors.New("customRoles must contain at least one exact canonical decimal role ID")
	}
	result := make([]int64, 0, len(*values))
	seen := map[int64]bool{}
	for _, value := range *values {
		id, err := identity.ParseInteger(value)
		if err != nil || seen[id] {
			return nil, errors.New("customRoles must contain unique canonical nonnegative decimal int64 IDs")
		}
		seen[id] = true
		result = append(result, id)
	}
	return result, nil
}

func validateInvitation(args TeamInvitationArgs) error {
	if err := validateInvitationTarget(args.TeamScope, args.InvitationTarget); err != nil {
		return err
	}
	switch args.Role {
	case "admin", "developer":
		if args.CustomRoles != nil {
			return errors.New("built-in invitation roles forbid customRoles, including an empty list")
		}
	case "custom":
		if _, err := membershipRoleIDs(args.CustomRoles); err != nil {
			return err
		}
	default:
		return errors.New("invitation role must be admin, developer or custom")
	}
	return nil
}

func validateMemberRoleChange(args TeamMemberRoleChangeArgs) error {
	if _, err := scopeTeamID(args.TeamScope); err != nil {
		return err
	}
	if _, err := identity.ParseInteger(args.MemberID); err != nil {
		return err
	}
	if (args.Role == nil) == (args.CustomRoles == nil) {
		return errors.New("select exactly one role or nonempty customRoles")
	}
	if args.Role != nil {
		if *args.Role != "admin" && *args.Role != "developer" {
			return errors.New("member role must be admin or developer; use customRoles to assign custom permissions")
		}
		return nil
	}
	_, err := membershipRoleIDs(args.CustomRoles)
	return err
}
