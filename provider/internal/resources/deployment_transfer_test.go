package resources

import (
	"errors"
	"net/http"
	"testing"

	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestDeploymentTransferConsentTeamAndStableIdentity(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
	remote.projectTeams[9007199254740993] = 1
	state, err := deploymentState(remote.cloud)
	if err != nil {
		t.Fatal(err)
	}
	args := DeploymentArgs{ProjectID: "9007199254740993", DeploymentType: Production}
	resource := &Deployment{}
	old := property.NewMap(map[string]property.Value{"projectId": property.New("1"), "deploymentType": property.New("prod")})
	checked, err := resource.Check(ctx, infer.CheckRequest{OldInputs: old, NewInputs: old.Set("projectId", property.New(args.ProjectID))})
	if err != nil || len(checked.Failures) == 0 {
		t.Fatal("Check accepted unconsented project transfer")
	}
	if _, err := resource.Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: state, Inputs: args}); err == nil {
		t.Fatal("Diff accepted unconsented transfer")
	}
	if _, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: state.Name, State: state, Inputs: args}); err == nil ||
		len(fixture.Records()) != 0 {
		t.Fatal("unconsented transfer contacted API")
	}
	args.AllowProjectTransfer = true
	diff, err := resource.Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: state, Inputs: args})
	if err != nil || diff.DetailedDiff["projectId"].Kind != p.Update || diff.DeleteBeforeReplace || fixture.WriteCount() != 0 {
		t.Fatalf("consented transfer was not in-place: %v", err)
	}
	if _, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: state.Name, State: state, Inputs: args, DryRun: true}); err != nil || fixture.WriteCount() != 0 {
		t.Fatal("transfer preview mutated API")
	}
	updated, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: state.Name, State: state, Inputs: args})
	if err != nil || updated.Output.Name != state.Name || updated.Output.ProjectID != args.ProjectID || !updated.Output.MetadataComplete ||
		!updated.Output.AllowProjectTransfer || fixture.WriteCount() != 1 {
		t.Fatalf("bodyless 204 transfer failed to preserve identity/precision: %v", err)
	}
	diff, err = resource.Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: updated.Output, Inputs: args})
	if err != nil || diff.HasChanges {
		t.Fatal("successful transfer did not converge")
	}
	args.AllowProjectTransfer = false
	updated, err = resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: state.Name, State: updated.Output, Inputs: args})
	if err != nil || updated.Output.AllowProjectTransfer || fixture.WriteCount() != 1 {
		t.Fatal("removing consent caused remote work or retained stale permission")
	}
	remote.mu.Lock()
	defer remote.mu.Unlock()
	if remote.transfers != 1 || remote.deletes != 0 {
		t.Fatal("successful transfer was replayed or replaced the backend")
	}
}

func TestDeploymentCrossTeamAndInaccessibleTransferDestinations(t *testing.T) {
	t.Parallel()
	for _, destination := range []string{"cross-team", "missing"} {
		t.Run(destination, func(t *testing.T) {
			ctx, fixture, remote := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
			if destination == "cross-team" {
				remote.projectTeams[2] = 2
			}
			state, err := deploymentState(remote.cloud)
			if err != nil {
				t.Fatal(err)
			}
			args := DeploymentArgs{ProjectID: "2", DeploymentType: Production, AllowProjectTransfer: true}
			if _, err := (&Deployment{}).Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: state, Inputs: args}); err == nil {
				t.Fatal("unsupported destination accepted during diff")
			}
			if _, err := (&Deployment{}).Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: state.Name, State: state, Inputs: args}); err == nil ||
				fixture.WriteCount() != 0 {
				t.Fatal("unsupported transfer mutated infrastructure")
			}
			remote.mu.Lock()
			defer remote.mu.Unlock()
			if remote.transfers != 0 || remote.deletes != 0 || remote.cloud.ProjectID != 1 {
				t.Fatal("cross-team/missing destination caused transfer or destructive fallback")
			}
		})
	}
}

func TestDeploymentTransferPartialStateAfterFollowupFailure(t *testing.T) {
	t.Parallel()
	for _, stage := range []string{"read", "patch", "transfer"} {
		t.Run(stage, func(t *testing.T) {
			ctx, fixture, remote := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
			remote.projectTeams[2] = 1
			state, err := deploymentState(remote.cloud)
			if err != nil {
				t.Fatal(err)
			}
			switch stage {
			case "read":
				remote.failReadAfterTransfer = true
			case "patch":
				remote.patchStatus = http.StatusForbidden
			case "transfer":
				remote.transferStatus = http.StatusServiceUnavailable
			}
			args := DeploymentArgs{ProjectID: "2", DeploymentType: Production, AllowProjectTransfer: true, SendLogsToClient: pointer(EnabledSetting)}
			resource := &Deployment{}
			updated, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: state.Name, State: state, Inputs: args})
			var partial infer.ResourceInitFailedError
			if !errors.As(err, &partial) || updated.Output.Name != state.Name {
				t.Fatal("transfer/follow-up failure lost known deployment identity")
			}
			if stage != "transfer" && updated.Output.ProjectID != "2" {
				t.Fatal("successful transfer was checkpointed with the old association")
			}
			before := fixture.WriteCount()
			remote.mu.Lock()
			if remote.transfers != 1 || remote.deletes != 0 {
				t.Error("failed transfer sequence replayed or deleted")
			}
			remote.failReadAfterTransfer, remote.readStatus, remote.patchStatus, remote.transferStatus = false, 0, 0, 0
			remote.mu.Unlock()
			repaired, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: state.Name, State: updated.Output, Inputs: args})
			if err != nil || repaired.Output.ProjectID != "2" || !repaired.Output.MetadataComplete {
				t.Fatalf("partial transfer did not reconcile: %v", err)
			}
			remote.mu.Lock()
			defer remote.mu.Unlock()
			expectedTransfers := 1
			expectedWrites := before + 1
			if stage == "transfer" {
				expectedTransfers, expectedWrites = 2, before+2
			}
			if remote.transfers != expectedTransfers || remote.deletes != 0 || fixture.WriteCount() != expectedWrites {
				t.Fatal("explicit reconciliation replayed a successful transfer or used replacement")
			}
		})
	}
}
