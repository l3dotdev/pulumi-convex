package functions

import (
	"context"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type TeamRole string

func (TeamRole) Values() []infer.EnumValue[TeamRole] {
	return []infer.EnumValue[TeamRole]{{Name: "Admin", Value: "admin"}, {Name: "Developer", Value: "developer"}, {Name: "Custom", Value: "custom"}}
}

type AttachedRoleInfo struct {
	RoleID string `pulumi:"roleId"`
	Name   string `pulumi:"name"`
}

type TeamMemberInfo struct {
	MemberID         string              `pulumi:"memberId"`
	Name             *string             `pulumi:"name,optional"`
	Email            string              `pulumi:"email" provider:"secret"`
	Role             TeamRole            `pulumi:"role"`
	CustomRoles      *[]AttachedRoleInfo `pulumi:"customRoles,optional"`
	DirectoryManaged *bool               `pulumi:"directoryManaged,optional"`
}
type TeamMembersResult struct {
	Items           []TeamMemberInfo `pulumi:"items"`
	DirectorySynced *bool            `pulumi:"directorySynced,optional"`
}
type ListTeamMembers struct{}

func (fn *ListTeamMembers) Annotate(a infer.Annotator) {
	a.SetToken("index", "listTeamMembers")
	a.Describe(&fn, "Read team members and attached-role/directory metadata. PAT-only API. Does not assign, invite, remove, or detach members. No pagination controls exist. Emails are secret outputs; prefer Output calls or explicitly wrap Promise results with pulumi.secret.")
}

func (*ListTeamMembers) Invoke(ctx context.Context, request infer.FunctionRequest[TeamArgs]) (infer.FunctionResponse[TeamMembersResult], error) {
	team, err := teamID(ctx, request.Input)
	if err != nil {
		return infer.FunctionResponse[TeamMembersResult]{}, err
	}
	return query(ctx, "GET /teams/{team_id}/list_members", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListTeamMembers(ctx, team)
	}, func(remote api.PlatformListTeamMembersResponse) (TeamMembersResult, error) {
		items, err := convertItems(remote.Items, teamMemberInfo)
		return TeamMembersResult{Items: items, DirectorySynced: management.OptionalQuery(remote.DirectorySynced)}, err
	})
}

func attachedRoles(remote *[]api.TeamMemberCustomRole) (*[]AttachedRoleInfo, error) {
	if remote == nil {
		return nil, nil
	}
	items, err := convertItems(*remote, func(role api.TeamMemberCustomRole) (AttachedRoleInfo, error) {
		id, err := identity.FormatInteger(role.ID)
		return AttachedRoleInfo{RoleID: id, Name: role.Name}, err
	})
	return &items, err
}

func teamMemberInfo(remote api.TeamMember) (TeamMemberInfo, error) {
	id, err := identity.FormatInteger(remote.ID)
	if err != nil {
		return TeamMemberInfo{}, err
	}
	roles, err := attachedRoles(management.OptionalQuery(remote.CustomRoles))
	if err != nil {
		return TeamMemberInfo{}, err
	}
	return TeamMemberInfo{MemberID: id, Name: management.OptionalQuery(remote.Name), Email: remote.Email, Role: TeamRole(remote.Role),
		CustomRoles: roles, DirectoryManaged: management.OptionalQuery(remote.DirectoryManaged)}, nil
}

type InvitationInfo struct {
	Email       string              `pulumi:"email" provider:"secret"`
	Expired     bool                `pulumi:"expired"`
	Role        TeamRole            `pulumi:"role"`
	CustomRoles *[]AttachedRoleInfo `pulumi:"customRoles,optional"`
}
type PendingInvitationsResult struct {
	Items []InvitationInfo `pulumi:"items"`
}
type ListPendingTeamInvites struct{}

func (fn *ListPendingTeamInvites) Annotate(a infer.Annotator) {
	a.SetToken("index", "listPendingTeamInvites")
	a.Describe(&fn, "Read pending invitations, including expiration and attached custom roles. PAT-only API. Never sends/cancels invitations or assigns roles. No page controls exist. Emails are secret outputs; use Output calls or explicitly wrap Promise results with pulumi.secret.")
}

func (*ListPendingTeamInvites) Invoke(ctx context.Context, request infer.FunctionRequest[TeamArgs]) (infer.FunctionResponse[PendingInvitationsResult], error) {
	team, err := teamID(ctx, request.Input)
	if err != nil {
		return infer.FunctionResponse[PendingInvitationsResult]{}, err
	}
	return query(ctx, "GET /teams/{team_id}/list_pending_invites", func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.ListPendingTeamInvites(ctx, team)
	}, func(remote api.PlatformListInvitationsResponse) (PendingInvitationsResult, error) {
		items, err := convertItems(remote.Items, func(invite api.InvitationResponse) (InvitationInfo, error) {
			roles, err := attachedRoles(management.OptionalQuery(invite.CustomRoles))
			return InvitationInfo{Email: invite.Email, Expired: invite.Expired, Role: TeamRole(invite.Role), CustomRoles: roles}, err
		})
		return PendingInvitationsResult{Items: items}, err
	})
}
