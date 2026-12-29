package resources

import (
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestDeploymentReferenceConstraints(t *testing.T) {
	t.Parallel()
	for _, reference := range []string{"abc", "feature/pr-123", "123", "---", strings.Repeat("a", 100)} {
		if err := validateReference(reference); err != nil {
			t.Fatalf("valid deployment reference rejected: %v", err)
		}
	}
	for _, reference := range []string{"", "ab", "UPPER", "has space", "bad_under", strings.Repeat("a", 101),
		"happy-capybara-123", "local-fixture", "prod", "dev", "cloud", "local", "default", "name", "new", "existing", "deployment", "preview"} {
		if err := validateReference(reference); err == nil {
			t.Fatal("invalid/reserved deployment reference accepted")
		}
	}
	resource := &Deployment{}
	ctx, fixture, _ := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
	base := property.NewMap(map[string]property.Value{"projectId": property.New("1"), "deploymentType": property.New("preview"), "isDefault": property.New(false)})
	checked, err := resource.Check(ctx, infer.CheckRequest{NewInputs: base})
	if err != nil || len(checked.Failures) == 0 {
		t.Fatal("preview creation accepted forbidden isDefault")
	}
	checked, err = resource.Check(ctx, infer.CheckRequest{NewInputs: base, OldInputs: base})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatal("preview update cannot explicitly clear default status")
	}
	checked, err = resource.Check(ctx, infer.CheckRequest{NewInputs: base.Set("isDefault", property.New(true)), OldInputs: base})
	if err != nil || len(checked.Failures) == 0 {
		t.Fatal("preview update accepted default=true")
	}
	if len(fixture.Records()) != 0 {
		t.Fatal("pure constraints validation touched API")
	}
}

func TestDeploymentRegionReplacementOrderingAndNoTransferFallback(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name         string
		kind         DeploymentType
		oldDefault   bool
		reference    *string
		isDefault    *bool
		deleteBefore bool
	}{
		{"default-production", Production, true, nil, nil, true},
		{"default-development", Development, true, nil, nil, true},
		{"retained-reference", Preview, false, pointer("fixture-ref"), nil, true},
		{"generated-reference", Preview, false, nil, nil, false},
		{"new-reference", Preview, false, pointer("replacement-ref"), nil, false},
		{"explicit-nondefault", Production, true, nil, pointer(false), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, fixture, remote := newDeploymentFixture(t, 1, test.kind, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
			remote.cloud.IsDefault = test.oldDefault
			state, err := deploymentState(remote.cloud)
			if err != nil {
				t.Fatal(err)
			}
			args := DeploymentArgs{ProjectID: "1", DeploymentType: test.kind, Region: pointer("aws-eu-west-1"),
				Reference: test.reference, IsDefault: test.isDefault}
			diff, err := (&Deployment{}).Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: state, Inputs: args})
			if err != nil || !diff.HasChanges || diff.DetailedDiff["region"].Kind != p.UpdateReplace ||
				diff.DeleteBeforeReplace != test.deleteBefore || fixture.WriteCount() != 0 {
				t.Fatalf("region replacement ordering incorrect: %v", err)
			}
			args.ProjectID = "2"
			if _, err := (&Deployment{}).Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: state, Inputs: args}); err == nil || fixture.WriteCount() != 0 {
				t.Fatal("project transfer silently became replacement")
			}
		})
	}
}

func TestDeploymentUniquenessConflictsNeverDeleteOrTakeOver(t *testing.T) {
	t.Parallel()
	for _, conflict := range []string{"reference", "default"} {
		t.Run(conflict, func(t *testing.T) {
			ctx, fixture, remote := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
			other := remote.cloud
			other.Name, other.Reference, other.ID = "other-cloud", "other-ref", 2
			if conflict == "reference" {
				other.Reference, other.IsDefault = "wanted-ref", false
			}
			remote.siblings = []api.PlatformDeploymentResponse0{other}
			state, err := deploymentState(remote.cloud)
			if err != nil {
				t.Fatal(err)
			}
			args := DeploymentArgs{ProjectID: "1", DeploymentType: Production, Region: pointer("aws-eu-west-1"), Reference: pointer("wanted-ref")}
			if conflict == "default" {
				args.IsDefault = pointer(true)
			}
			_, err = (&Deployment{}).Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: state, Inputs: args})
			if err == nil || !strings.Contains(err.Error(), conflict) || fixture.WriteCount() != 0 {
				t.Fatal("preview missed uniqueness conflict or mutated remote objects")
			}
			if _, err := (&Deployment{}).Create(ctx, infer.CreateRequest[DeploymentArgs]{Inputs: args}); err == nil || fixture.WriteCount() != 0 {
				t.Fatal("creation attempted conflicting reference/default takeover")
			}
			args.Region = nil
			if _, err := (&Deployment{}).Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: state.Name, State: state, Inputs: args}); err == nil || fixture.WriteCount() != 0 {
				t.Fatal("update attempted conflicting reference/default takeover")
			}
		})
	}
}

func TestDefaultDeploymentTypeChangeRequiresExplicitDefault(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
	state, err := deploymentState(remote.cloud)
	if err != nil {
		t.Fatal(err)
	}
	args := DeploymentArgs{ProjectID: "1", DeploymentType: Preview}
	if _, err := (&Deployment{}).Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: state, Inputs: args}); err == nil {
		t.Fatal("default type change without explicit isDefault accepted")
	}
	args.IsDefault = pointer(false)
	diff, err := (&Deployment{}).Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: state, Inputs: args})
	if err != nil || diff.DetailedDiff["deploymentType"].Kind != p.Update || fixture.WriteCount() != 0 {
		t.Fatal("explicit default clearing did not plan type update")
	}
	updated, err := (&Deployment{}).Update(ctx, infer.UpdateRequest[DeploymentArgs, DeploymentState]{ID: state.Name, State: state, Inputs: args})
	if err != nil || updated.Output.DeploymentType != Preview || *updated.Output.IsDefault {
		t.Fatalf("default deployment type change did not preserve identity and clear default: %v", err)
	}
}
