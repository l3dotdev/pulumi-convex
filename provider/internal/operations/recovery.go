package operations

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type ProjectRecovery struct {
	Controller[ProjectRecoveryArgs, ProjectRecoveryState]
}

type ProjectRecoveryArgs struct {
	ExecutionArgs
	TeamScope
	ProjectID string `pulumi:"projectId"`
}

type ProjectRecoveryState struct {
	ProjectRecoveryArgs
	Receipt
	ObservedName *string `pulumi:"observedName,optional"`
	ObservedSlug *string `pulumi:"observedSlug,optional"`
}

func (operation *ProjectRecovery) Annotate(a infer.Annotator) {
	a.SetToken("operations", "ProjectRecovery")
	a.Describe(&operation, "Explicitly recover a deleted project within the API's seven-day recovery window. Submits one recovery POST, then verifies the same project/team through a supported GET. Confirmation covers project existence, not every child deployment's recovery. Rejected/expired recovery never falls back to project creation. Refresh retains history; deleting the receipt does not delete the recovered project. Import unsupported.")
}

func (args *ProjectRecoveryArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.ProjectID, "Exact canonical decimal ID of the deleted project. No project is created if recovery is unavailable. Changing this ID deliberately requests another action.")
}

func (state *ProjectRecoveryState) Annotate(a infer.Annotator) {
	a.Describe(&state.ObservedName, "Project name observed after accepted recovery and exact scope verification; absent when observation failed. Historical, not a drift-managed desired name.")
	a.Describe(&state.ObservedSlug, "Project slug observed after accepted recovery. Refresh preserves historical receipt evidence rather than recovering again.")
}

func NewProjectRecovery() (*ProjectRecovery, error) {
	controller, err := NewController(Definition[ProjectRecoveryArgs, ProjectRecoveryState]{
		Kind: "project-recovery", Operation: "POST /teams/{team_id}/projects/{project_id}/recover",
		Defaults: teamDefaults,
		Validate: func(args ProjectRecoveryArgs) error { _, _, err := projectRecoveryTarget(args); return err },
		NewState: func(args ProjectRecoveryArgs) ProjectRecoveryState {
			return ProjectRecoveryState{ProjectRecoveryArgs: args}
		},
		Inputs:  func(state ProjectRecoveryState) ProjectRecoveryArgs { return state.ProjectRecoveryArgs },
		Receipt: func(state *ProjectRecoveryState) *Receipt { return &state.Receipt },
		Execute: executeProjectRecovery,
	})
	if err != nil {
		return nil, err
	}
	return &ProjectRecovery{Controller: *controller}, nil
}

func projectRecoveryTarget(args ProjectRecoveryArgs) (int64, int64, error) {
	team, err := scopeTeamID(args.TeamScope)
	if err != nil {
		return 0, 0, err
	}
	project, err := identity.ParseInteger(args.ProjectID)
	return team, project, err
}

func executeProjectRecovery(ctx context.Context, args ProjectRecoveryArgs, state *ProjectRecoveryState, attempt *Attempt) error {
	team, project, err := projectRecoveryTarget(args)
	if err != nil {
		return err
	}
	client, err := operationClient(ctx)
	if err != nil {
		return err
	}
	_, err = Submit[struct{}](ctx, attempt, client, func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.RecoverProject(ctx, team, project)
	})
	if err != nil {
		return err
	}
	observed, err := readRecoveryProject(ctx, client, team, project)
	if err != nil {
		return err
	}
	state.ObservedName, state.ObservedSlug = &observed.Name, &observed.Slug
	return attempt.Confirm()
}

type DeploymentRecovery struct {
	Controller[DeploymentRecoveryArgs, DeploymentRecoveryState]
}

type DeploymentRecoveryArgs struct {
	ExecutionArgs
	TeamScope
	DeploymentName string `pulumi:"deploymentName"`
}

type DeploymentRecoveryState struct {
	DeploymentRecoveryArgs
	Receipt
	ObservedProjectID      *string  `pulumi:"observedProjectId,optional"`
	ObservedDeploymentID   *string  `pulumi:"observedDeploymentId,optional"`
	ObservedDeploymentType *string  `pulumi:"observedDeploymentType,optional"`
	ObservedURL            *string  `pulumi:"observedUrl,optional"`
	ObservedIsDefault      *bool    `pulumi:"observedIsDefault,optional"`
	ObservedExpiresAt      *float64 `pulumi:"observedExpiresAt,optional"`
}

func (operation *DeploymentRecovery) Annotate(a infer.Annotator) {
	a.SetToken("operations", "DeploymentRecovery")
	a.Describe(&operation, "Explicitly recover an eligible deleted cloud deployment within the API's seven-day window. Submits one POST and verifies the same cloud name and owning team through supported deployment/project GETs. Custom domains are not restored; expiration is not restored; a competing default may leave the recovered deployment non-default. No settings patches, replacement deployment, domain recreation, or default reassignment are attempted. Deleting this historical receipt does not delete the backend. Import unsupported.")
}

func (args *DeploymentRecoveryArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.DeploymentName, "Stable server-assigned name of the deleted deployment, not a URL, deploy key, or local target. API eligibility and recovery window remain authoritative.")
}

func (state *DeploymentRecoveryState) Annotate(a infer.Annotator) {
	a.Describe(&state.ObservedProjectID, "Exact owning project ID verified to belong to the requested team after accepted recovery.")
	a.Describe(&state.ObservedURL, "Historical API-returned cloud URL, preserving regional hostnames. No hostname is reconstructed.")
	a.Describe(&state.ObservedIsDefault, "Authoritative post-recovery default status, including false. Not a promise to restore its former default assignment.")
	a.Describe(&state.ObservedExpiresAt, "Authoritative post-recovery expiration when present. Absent for API null/unspecified; no old expiration is restored or inferred.")
}

func NewDeploymentRecovery() (*DeploymentRecovery, error) {
	controller, err := NewController(Definition[DeploymentRecoveryArgs, DeploymentRecoveryState]{
		Kind: "deployment-recovery", Operation: "POST /teams/{team_id}/deployments/{deployment_name}/recover",
		Defaults: teamDefaults,
		Validate: func(args DeploymentRecoveryArgs) error { _, err := deploymentRecoveryTarget(args); return err },
		NewState: func(args DeploymentRecoveryArgs) DeploymentRecoveryState {
			return DeploymentRecoveryState{DeploymentRecoveryArgs: args}
		},
		Inputs:  func(state DeploymentRecoveryState) DeploymentRecoveryArgs { return state.DeploymentRecoveryArgs },
		Receipt: func(state *DeploymentRecoveryState) *Receipt { return &state.Receipt },
		Execute: executeDeploymentRecovery,
	})
	if err != nil {
		return nil, err
	}
	return &DeploymentRecovery{Controller: *controller}, nil
}

func deploymentRecoveryTarget(args DeploymentRecoveryArgs) (int64, error) {
	team, err := scopeTeamID(args.TeamScope)
	if err != nil {
		return 0, err
	}
	return team, validateDeploymentTarget(args.DeploymentName)
}

func executeDeploymentRecovery(ctx context.Context, args DeploymentRecoveryArgs, state *DeploymentRecoveryState, attempt *Attempt) error {
	team, err := deploymentRecoveryTarget(args)
	if err != nil {
		return err
	}
	client, err := operationClient(ctx)
	if err != nil {
		return err
	}
	_, err = Submit[struct{}](ctx, attempt, client, func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.RecoverDeployment(ctx, team, args.DeploymentName)
	})
	if err != nil {
		return err
	}
	remote, err := management.Call[api.PlatformDeploymentResponse](ctx, client, "GET /deployments/{deployment_name}",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.PlatformGetDeployment(ctx, args.DeploymentName)
		})
	if err != nil {
		return err
	}
	cloud, err := remote.AsPlatformDeploymentResponse0()
	if err != nil || cloud.Kind != "cloud" || cloud.Name != args.DeploymentName {
		return errors.New("recovery observation did not match the requested cloud deployment")
	}
	observed, err := deploymentRecoveryObservation(cloud)
	if err != nil {
		return err
	}
	if _, err := readRecoveryProject(ctx, client, team, cloud.ProjectID); err != nil {
		return err
	}
	state.ObservedProjectID, state.ObservedDeploymentID = observed.projectID, observed.deploymentID
	state.ObservedDeploymentType, state.ObservedURL = observed.kind, observed.url
	state.ObservedIsDefault, state.ObservedExpiresAt = observed.isDefault, observed.expiresAt
	return attempt.Confirm()
}

func readRecoveryProject(ctx context.Context, client *management.Client, team, project int64) (api.ProjectResponse, error) {
	remote, err := management.Call[api.ProjectResponse](ctx, client, "GET /projects/{project_id}",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.GetProjectByID(ctx, project)
		})
	if err != nil {
		return api.ProjectResponse{}, err
	}
	if remote.ID != project || remote.TeamID != team {
		return api.ProjectResponse{}, errors.New("recovery observation returned a different project/team association")
	}
	return remote, nil
}

type recoveryObservation struct {
	projectID, deploymentID, kind, url *string
	isDefault                          *bool
	expiresAt                          *float64
}

func deploymentRecoveryObservation(remote api.PlatformDeploymentResponse0) (recoveryObservation, error) {
	project, err := identity.FormatInteger(remote.ProjectID)
	if err != nil {
		return recoveryObservation{}, err
	}
	deployment, err := identity.FormatInteger(remote.ID)
	if err != nil {
		return recoveryObservation{}, err
	}
	backend, err := url.Parse(remote.DeploymentURL)
	if err != nil || backend.Scheme != "https" || backend.Hostname() == "" || backend.User != nil || backend.RawQuery != "" || backend.ForceQuery || backend.Fragment != "" || backend.RawPath != "" || (backend.Path != "" && backend.Path != "/") {
		return recoveryObservation{}, errors.New("recovery observation has no usable authoritative HTTPS cloud URL")
	}
	result := recoveryObservation{projectID: &project, deploymentID: &deployment, kind: new(string(remote.DeploymentType)), url: &remote.DeploymentURL, isDefault: &remote.IsDefault}
	if value := management.OptionalQuery(remote.ExpiresAt); value != nil {
		timestamp, err := identity.SafeTimestamp(*value)
		if err != nil {
			return recoveryObservation{}, err
		}
		result.expiresAt = &timestamp
	}
	return result, nil
}
