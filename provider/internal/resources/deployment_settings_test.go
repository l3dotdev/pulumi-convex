package resources

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestDeploymentSettingsOverrideResetClearAndOmission(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
	resource := &Deployment{}
	args := DeploymentArgs{ProjectID: "1", DeploymentType: Production,
		DashboardEditConfirmation: pointer(DisabledSetting), SendLogsToClient: pointer(EnabledSetting),
		Expiration: &DeploymentExpiration{Mode: ExpirationAt, At: pointer(float64(1900000000000))},
	}
	created, err := resource.Create(ctx, infer.CreateRequest[DeploymentArgs]{Inputs: args})
	if err != nil || created.ID != "calm-cow-456" || created.Output.DashboardEditConfirmation == nil ||
		*created.Output.DashboardEditConfirmation != DisabledSetting || !equalExpiration(created.Output.Expiration, args.Expiration) {
		t.Fatalf("create-then-patch settings: %v", err)
	}
	assertPatch := func(wanted map[string]string) {
		t.Helper()
		remote.mu.Lock()
		defer remote.mu.Unlock()
		if len(remote.patches) == 0 {
			t.Fatal("no deployment patch recorded")
		}
		actual := map[string]string{}
		for name, value := range remote.patches[len(remote.patches)-1] {
			actual[name] = string(value)
		}
		if !reflect.DeepEqual(actual, wanted) {
			t.Fatalf("PATCH omission/reset contract: got %v, wanted %v", actual, wanted)
		}
	}
	assertPatch(map[string]string{"dashboardEditConfirmation": "false", "sendLogsToClient": "true"})
	args.DashboardEditConfirmation, args.SendLogsToClient = pointer(DefaultSetting), pointer(DefaultSetting)
	args.Expiration = &DeploymentExpiration{Mode: ExpirationNever}
	args.Class, args.Reference, args.IsDefault, args.DeploymentType = pointer("s16"), pointer("changed-ref"), pointer(false), Development
	before := fixture.WriteCount()
	if _, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{
		ID: created.ID, Inputs: args, State: created.Output, DryRun: true,
	}); err != nil || fixture.WriteCount() != before {
		t.Fatal("settings preview mutated Convex")
	}
	diff, err := resource.Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{Inputs: args, State: created.Output})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"deploymentType", "class", "reference", "isDefault", "dashboardEditConfirmation", "sendLogsToClient", "expiration"} {
		if change, exists := diff.DetailedDiff[key]; !exists || change.Kind != p.Update {
			t.Fatalf("mutable setting %s did not plan in-place update", key)
		}
	}
	updated, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: created.ID, Inputs: args, State: created.Output})
	if err != nil || updated.Output.Name != created.ID || updated.Output.DeploymentType != Development {
		t.Fatalf("settings update lost identity: %v", err)
	}
	assertPatch(map[string]string{
		"dashboardEditConfirmation": "null", "sendLogsToClient": "null", "expiresAt": "null",
		"class": `"s16"`, "reference": `"changed-ref"`, "isDefault": "false", "deploymentType": `"dev"`,
	})
	if updated.Output.DashboardEditConfirmationOverride != nil || updated.Output.SendLogsToClientOverride != nil ||
		updated.Output.ExpiresAt != nil || *updated.Output.DashboardEditConfirmation != DefaultSetting {
		t.Fatal("reset/clear metadata did not converge")
	}
	read, err := resource.Read(ctx, infer.ReadRequest[DeploymentArgs, DeploymentState]{ID: created.ID, Inputs: args, State: updated.Output})
	if err != nil || !equalExpiration(read.Inputs.Expiration, args.Expiration) ||
		!equalOptional(read.Inputs.SendLogsToClient, args.SendLogsToClient) {
		t.Fatalf("refresh lost explicit reset modes: %v", err)
	}
	diff, err = resource.Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{Inputs: args, State: read.State})
	if err != nil || diff.HasChanges {
		t.Fatal("reset/clear caused perpetual diff")
	}
	before = fixture.WriteCount()
	if _, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: created.ID, Inputs: args, State: read.State}); err != nil || fixture.WriteCount() != before {
		t.Fatal("unchanged reset/clear replayed writes")
	}
	remote.mu.Lock()
	remote.cloud.DashboardEditConfirmation = nullable.NewNullableWithValue(true)
	remote.cloud.SendLogsToClient = nullable.NewNullableWithValue(false)
	remote.cloud.ExpiresAt = nullable.NewNullableWithValue(int64(2000000000000))
	remote.mu.Unlock()
	omitted := DeploymentArgs{ProjectID: "1", DeploymentType: Development}
	read, err = resource.Read(ctx, infer.ReadRequest[DeploymentArgs, DeploymentState]{ID: created.ID, Inputs: omitted})
	if err != nil || read.Inputs.Expiration != nil || read.Inputs.DashboardEditConfirmation != nil ||
		read.Inputs.SendLogsToClient != nil || read.State.ExpiresAt == nil {
		t.Fatal("unmanaged reads adopted settings or discarded authoritative outputs")
	}
	diff, err = resource.Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{Inputs: omitted, State: read.State})
	if err != nil || diff.HasChanges {
		t.Fatal("omitted settings produced writes or reset intent")
	}
}

func TestDeploymentSettingsValidationAndUnknowns(t *testing.T) {
	t.Parallel()
	ctx, fixture, _ := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
	resource := &Deployment{}
	base := property.NewMap(map[string]property.Value{"projectId": property.New("1"), "deploymentType": property.New("prod")})
	for _, value := range []property.Value{
		property.New(property.Computed),
		property.New(property.NewMap(map[string]property.Value{"mode": property.New(property.Computed), "at": property.New(float64(1900000000000))})),
		property.New(property.NewMap(map[string]property.Value{"mode": property.New("at"), "at": property.New(property.Computed)})),
	} {
		checked, err := resource.Check(ctx, infer.CheckRequest{NewInputs: base.Set("expiration", value).
			Set("dashboardEditConfirmation", property.New(property.Computed)).Set("sendLogsToClient", property.New(property.Computed))})
		if err != nil || len(checked.Failures) != 0 {
			t.Fatalf("unknown setting prerequisites rejected: %v", err)
		}
	}
	for _, expiration := range []*DeploymentExpiration{
		{Mode: ExpirationAt}, {Mode: ExpirationAt, At: pointer(1.5)}, {Mode: ExpirationAt, At: pointer(float64(-1))},
		{Mode: ExpirationAt, At: pointer(math.NaN())}, {Mode: ExpirationAt, At: pointer(math.Inf(1))},
		{Mode: ExpirationAt, At: pointer(float64(1 << 53))}, {Mode: ExpirationNever, At: pointer(float64(1900000000000))},
		{Mode: "sentinel-secret"},
	} {
		if validateExpiration(expiration) == nil {
			t.Fatal("invalid or conflicting expiration accepted")
		}
	}
	for _, values := range []property.Map{
		base.Set("dashboardEditConfirmation", property.New("reset")),
		base.Set("sendLogsToClient", property.New(true)),
		base.Set("expiration", property.New(property.NewMap(map[string]property.Value{"mode": property.New("at")}))),
		base.Set("expiration", property.New(property.NewMap(map[string]property.Value{"mode": property.New("never"), "at": property.New(float64(1900000000000))}))),
		base.Set("expiration", property.New(property.NewMap(map[string]property.Value{"mode": property.New("never"), "at": property.New(property.Computed)}))),
	} {
		checked, err := resource.Check(ctx, infer.CheckRequest{NewInputs: values})
		if err != nil || len(checked.Failures) == 0 {
			t.Fatalf("invalid setting passed Check: %v", err)
		}
	}
	for _, mode := range []BooleanSetting{DefaultSetting, EnabledSetting, DisabledSetting} {
		value := booleanOverride(&mode)
		if actual := booleanSetting(management.OptionalQuery(value)); *actual != mode {
			t.Fatal("boolean normalization lost override/reset")
		}
	}
	if booleanOverride(nil).IsSpecified() || expirationOverride(nil).IsSpecified() || len(fixture.Records()) != 0 {
		t.Fatal("omitted mode became explicit null or validation contacted API")
	}
}

func TestDeploymentUpdateFollowupFailureAndReadOnlyRepair(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
	resource := &Deployment{}
	args := DeploymentArgs{ProjectID: "1", DeploymentType: Production}
	created, err := resource.Create(ctx, infer.CreateRequest[DeploymentArgs]{Inputs: args})
	if err != nil {
		t.Fatal(err)
	}
	remote.mu.Lock()
	remote.failReadAfterPatch = true
	remote.mu.Unlock()
	args.SendLogsToClient = pointer(EnabledSetting)
	updated, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: created.ID, Inputs: args, State: created.Output})
	var partial infer.ResourceInitFailedError
	if !errors.As(err, &partial) || updated.Output.Name != created.ID || updated.Output.MetadataComplete ||
		*updated.Output.SendLogsToClient != EnabledSetting {
		t.Fatal("bodyless PATCH follow-up failure lost update evidence")
	}
	remote.mu.Lock()
	remote.failReadAfterPatch, remote.readStatus = false, 0
	remote.mu.Unlock()
	before := fixture.WriteCount()
	repaired, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: created.ID, Inputs: args, State: updated.Output})
	if err != nil || !repaired.Output.MetadataComplete || fixture.WriteCount() != before {
		t.Fatal("metadata repair replayed successful update")
	}
}

func TestDeploymentSettingsPartialFailureReconciliation(t *testing.T) {
	t.Parallel()
	for _, stage := range []string{"patch", "read"} {
		t.Run(stage, func(t *testing.T) {
			ctx, fixture, remote := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
			remote.mu.Lock()
			if stage == "patch" {
				remote.patchStatus = http.StatusForbidden
			} else {
				remote.failReadAfterPatch = true
			}
			remote.mu.Unlock()
			resource := &Deployment{}
			args := DeploymentArgs{ProjectID: "1", DeploymentType: Production, SendLogsToClient: pointer(EnabledSetting)}
			created, err := resource.Create(ctx, infer.CreateRequest[DeploymentArgs]{Inputs: args})
			var partial infer.ResourceInitFailedError
			if !errors.As(err, &partial) || created.ID != "calm-cow-456" || created.Output.MetadataComplete || fixture.WriteCount() != 2 {
				t.Fatal("create-then-patch failure lost known identity or replayed a mutation")
			}
			remote.mu.Lock()
			remote.patchStatus, remote.readStatus, remote.failReadAfterPatch = 0, 0, false
			remote.mu.Unlock()
			updated, err := resource.Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: created.ID, Inputs: args, State: created.Output})
			if err != nil || !updated.Output.MetadataComplete || *updated.Output.SendLogsToClient != EnabledSetting {
				t.Fatalf("partial deployment did not reconcile: %v", err)
			}
			remote.mu.Lock()
			defer remote.mu.Unlock()
			expectedPatches := 1
			if stage == "patch" {
				expectedPatches = 2
			}
			if remote.creates != 1 || len(remote.patches) != expectedPatches {
				t.Fatal("partial reconciliation created a second backend or replayed successful PATCH")
			}
		})
	}
}

func TestDeploymentExpirationCreateWireModes(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"omit", "at", "never"} {
		t.Run(mode, func(t *testing.T) {
			ctx, fixture, _ := newDeploymentFixture(t, 1, Preview, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
			args := DeploymentArgs{ProjectID: "1", DeploymentType: Preview}
			if mode != "omit" {
				args.Expiration = &DeploymentExpiration{Mode: ExpirationMode(mode)}
				if mode == "at" {
					args.Expiration.At = pointer(float64(1900000000000))
				}
			}
			if _, err := (&Deployment{}).Create(ctx, infer.CreateRequest[DeploymentArgs]{Inputs: args}); err != nil {
				t.Fatal(err)
			}
			records := fixture.Records()
			if len(records) != 1 {
				t.Fatal("expiration create performed extra writes")
			}
			var body map[string]json.RawMessage
			if err := json.Unmarshal(records[0].Body, &body); err != nil {
				t.Fatal(err)
			}
			keys := []string{}
			for name := range body {
				keys = append(keys, name)
			}
			if mode == "omit" && slices.Contains(keys, "expiresAt") ||
				mode == "at" && string(body["expiresAt"]) != "1900000000000" ||
				mode == "never" && string(body["expiresAt"]) != "null" {
				t.Fatal("expiration creation lost omission/override/clear distinction")
			}
		})
	}
}
