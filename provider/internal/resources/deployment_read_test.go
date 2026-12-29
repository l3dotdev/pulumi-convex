package resources

import (
	"testing"

	"github.com/oapi-codegen/nullable"
	"github.com/pulumi/pulumi-go-provider/infer"
)

func TestDeploymentImportLeavesOptionalSettingsUnmanaged(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDeploymentFixture(t, 9007199254740993, Preview, "aws-eu-west-1", "https://calm-cow-456.eu-west-1.convex.cloud")
	remote.cloud.DashboardEditConfirmation = nullable.NewNullableWithValue(true)
	remote.cloud.SendLogsToClient = nullable.NewNullableWithValue(false)
	remote.cloud.ExpiresAt = nullable.NewNullableWithValue(int64(1900000000000))
	resource := &Deployment{}
	imported, err := resource.Read(ctx, infer.ReadRequest[DeploymentArgs, DeploymentState]{ID: "calm-cow-456"})
	if err != nil || imported.Inputs.ProjectID != "9007199254740993" || imported.Inputs.DeploymentType != Preview {
		t.Fatalf("import did not reconstruct required inputs exactly: %v", err)
	}
	args, state := imported.Inputs, imported.State
	if args.Region != nil || args.Class != nil || args.Reference != nil || args.IsDefault != nil ||
		args.DashboardEditConfirmation != nil || args.SendLogsToClient != nil || args.Expiration != nil || args.AllowProjectTransfer {
		t.Fatal("import claimed ownership of optional settings or fabricated transfer consent")
	}
	if state.Region == nil || *state.Region != "aws-eu-west-1" || *state.DashboardEditConfirmation != EnabledSetting ||
		*state.SendLogsToClient != DisabledSetting || state.Expiration.Mode != ExpirationAt {
		t.Fatal("import discarded authoritative metadata")
	}
	diff, err := resource.Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: state, Inputs: args})
	if err != nil || diff.HasChanges || fixture.WriteCount() != 0 {
		t.Fatalf("minimal imported inputs did not converge: %v", err)
	}
	// Opting in to existing settings should also be a no-op.
	args.Region, args.Class, args.Reference, args.IsDefault = state.Region, state.Class, state.Reference, state.IsDefault
	args.DashboardEditConfirmation, args.SendLogsToClient, args.Expiration = state.DashboardEditConfirmation, state.SendLogsToClient, state.Expiration
	diff, err = resource.Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: state, Inputs: args})
	if err != nil || diff.HasChanges {
		t.Fatal("adopting matching explicit settings scheduled a mutation")
	}
}

func TestDeploymentRefreshReconstructsOnlyOwnedSettingsAndCorrectsDrift(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDeploymentFixture(t, 1, Production, "aws-eu-west-1", "https://calm-cow-456.eu-west-1.convex.cloud")
	resource := &Deployment{}
	desired := DeploymentArgs{ProjectID: "1", DeploymentType: Production,
		Class: pointer("standard"), DashboardEditConfirmation: pointer(DefaultSetting),
		Expiration: &DeploymentExpiration{Mode: ExpirationNever},
	}
	remote.cloud.DashboardEditConfirmation = nullable.NewNullableWithValue(false)
	remote.cloud.SendLogsToClient = nullable.NewNullableWithValue(true)
	remote.cloud.ExpiresAt = nullable.NewNullableWithValue(int64(1900000000000))
	remote.cloud.Class = "s16"
	read, err := resource.Read(ctx, infer.ReadRequest[DeploymentArgs, DeploymentState]{ID: "calm-cow-456", Inputs: desired})
	if err != nil || read.Inputs.Class == nil || *read.Inputs.Class != "s16" ||
		*read.Inputs.DashboardEditConfirmation != DisabledSetting || read.Inputs.Expiration.Mode != ExpirationAt ||
		read.Inputs.SendLogsToClient != nil || read.Inputs.Reference != nil || read.Inputs.Region != nil ||
		fixture.WriteCount() != 0 {
		t.Fatalf("refresh reconstructed wrong ownership or failed to detect drift: %v", err)
	}
	diff, err := resource.Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: read.State, Inputs: desired})
	if err != nil || len(diff.DetailedDiff) != 3 {
		t.Fatal("managed drift was missed or unmanaged logging/reference adopted")
	}
	repaired, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: read.ID, State: read.State, Inputs: desired})
	if err != nil || repaired.Output.Expiration.Mode != ExpirationNever ||
		*repaired.Output.DashboardEditConfirmation != DefaultSetting || *repaired.Output.SendLogsToClient != EnabledSetting {
		t.Fatalf("drift repair altered an unmanaged setting: %v", err)
	}
	read, err = resource.Read(ctx, infer.ReadRequest[DeploymentArgs, DeploymentState]{ID: read.ID, State: repaired.Output, Inputs: desired})
	if err != nil || read.Inputs.Expiration.Mode != ExpirationNever ||
		*read.Inputs.DashboardEditConfirmation != DefaultSetting || read.Inputs.SendLogsToClient != nil {
		t.Fatal("reset/clear ownership oscillated on refresh")
	}
	diff, err = resource.Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: read.State, Inputs: desired})
	if err != nil || diff.HasChanges || fixture.WriteCount() != 1 {
		t.Fatal("refreshed reset modes did not converge")
	}
}
