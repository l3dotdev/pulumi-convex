package operations

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/pulumi/pulumi-go-provider/infer"
)

const teamCreationRestriction = "TeamCreation is restricted/unverified and cannot execute: Convex reserves /teams/create_team for approved integrations, and the pinned empty security array does not establish an authentication workflow. Obtain official integration authentication evidence from platforms@convex.dev; there is no anonymous, PAT, OAuth, alternate-endpoint or user-configurable bypass"

type TeamCreationArgs struct {
	ExecutionArgs
	Name                        string `pulumi:"name"`
	DefaultRegion               string `pulumi:"defaultRegion"`
	AcknowledgeRestrictedAccess bool   `pulumi:"acknowledgeRestrictedAccess"`
}

type CreatedTeam struct {
	ID            string  `pulumi:"id"`
	Name          string  `pulumi:"name"`
	Slug          string  `pulumi:"slug"`
	Suspended     bool    `pulumi:"suspended"`
	DefaultRegion *string `pulumi:"defaultRegion,optional"`
}

type TeamCreationState struct {
	TeamCreationArgs
	Receipt
	Team *CreatedTeam `pulumi:"team,optional"`
}

type TeamCreation struct {
	Controller[TeamCreationArgs, TeamCreationState]
}

func (operation *TeamCreation) Annotate(a infer.Annotator) {
	a.SetToken("operations", "TeamCreation")
	a.Describe(&operation, "RESTRICTED/UNVERIFIED: schema and typed 201 contract fixture only; execution is unconditionally disabled pending official approved-integration authentication evidence. Acknowledgment is required but does not unlock execution. Empty OpenAPI security is not anonymous authorization. No team CRUD, fallback provisioning, or deletion/permission rollback. Import/static lookup unsupported.")
}

func (args *TeamCreationArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.Name, "Proposed team name for the restricted integration API. No request is sent while authentication remains unverified.")
	a.Describe(&args.DefaultRegion, "Required region from the pinned API enum. No implicit provider/default-region substitution.")
	a.Describe(&args.AcknowledgeRestrictedAccess, "Must be true to acknowledge integration-only restrictions. This is not approval or authentication and never enables the guarded request.")
}

func NewTeamCreation() (*TeamCreation, error) {
	controller, err := NewController(Definition[TeamCreationArgs, TeamCreationState]{
		Kind: "team-creation", Operation: "POST /teams/create_team",
		NewState: func(args TeamCreationArgs) TeamCreationState { return TeamCreationState{TeamCreationArgs: args} },
		Inputs:   func(state TeamCreationState) TeamCreationArgs { return state.TeamCreationArgs },
		Receipt:  func(state *TeamCreationState) *Receipt { return &state.Receipt },
		Validate: func(args TeamCreationArgs) error {
			if !args.AcknowledgeRestrictedAccess {
				return errors.New("TeamCreation requires acknowledgeRestrictedAccess: true; acknowledgment does not authorize or enable this restricted API")
			}
			if strings.TrimSpace(args.Name) == "" || strings.ContainsAny(args.Name, "\r\n") {
				return errors.New("set a nonempty proposed team name without line breaks")
			}
			if !api.RegionName(args.DefaultRegion).Valid() {
				return errors.New("defaultRegion must be a supported region in the pinned contract")
			}
			return nil
		},
		Preflight: func(context.Context, TeamCreationArgs) error { return errors.New(teamCreationRestriction) },
		// Deliberately unreachable in the registered resource. Kept typed and
		// fixture-tested so future approval cannot silently invent a 200/empty
		// contract. Enabling requires a reviewed provider code change and evidence.
		Execute: executeTeamCreationContract,
	})
	if err != nil {
		return nil, err
	}
	return &TeamCreation{Controller: *controller}, nil
}

func executeTeamCreationContract(ctx context.Context, args TeamCreationArgs, state *TeamCreationState, attempt *Attempt) error {
	client, err := operationClient(ctx)
	if err != nil {
		return err
	}
	remote, err := Submit[api.TeamResponse](ctx, attempt, client, func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.CreateTeam(ctx, api.PlatformCreateTeamArgs{Name: args.Name, DefaultRegion: api.RegionName(args.DefaultRegion)})
	})
	if err != nil {
		return err
	}
	id, err := identity.FormatInteger(remote.ID)
	if err != nil {
		return err
	}
	state.Team = &CreatedTeam{ID: id, Name: remote.Name, Slug: remote.Slug, Suspended: remote.Suspended}
	if region := management.OptionalQuery(remote.DefaultRegion); region != nil {
		state.Team.DefaultRegion = new(string(*region))
	}
	return attempt.Confirm()
}
