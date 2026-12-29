package resources

import (
	"errors"
	"net/http"
	"testing"

	"github.com/pulumi/pulumi-go-provider/infer"
)

func TestDefaultVariablePropagationConsentCreateUpdateDelete(t *testing.T) {
	t.Parallel()
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "default-only", true: "propagate"}[enabled], func(t *testing.T) {
			ctx, fixture, remote := newDefaultVariableFixture(t, 1)
			args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "first-secret", ApplyToExistingDeployments: enabled}
			resource := &DefaultEnvironmentVariable{}
			created, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
			if err != nil {
				t.Fatal(err)
			}
			args.Value = "second-secret"
			updated, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID, State: created.Output, Inputs: args})
			if err != nil {
				t.Fatal(err)
			}
			before := fixture.WriteCount()
			if _, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID, State: updated.Output, Inputs: args}); err != nil || fixture.WriteCount() != before {
				t.Fatal("unchanged propagation policy replayed rollout")
			}
			read, err := resource.Read(ctx, infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID, State: updated.Output, Inputs: args})
			if err != nil || read.Inputs.ApplyToExistingDeployments != enabled || fixture.WriteCount() != before {
				t.Fatal("refresh invented/lost consent or submitted rollout")
			}
			imported, err := resource.Read(ctx, infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID})
			if err != nil || imported.Inputs.ApplyToExistingDeployments {
				t.Fatal("import inferred propagation consent from remote value")
			}
			if _, err := resource.Delete(ctx, infer.DeleteRequest[DefaultEnvironmentVariableState]{ID: created.ID, State: updated.Output}); err != nil {
				t.Fatal(err)
			}
			remote.mu.Lock()
			defer remote.mu.Unlock()
			if len(remote.changes) != 3 {
				t.Fatal("propagation lifecycle did not use one request per mutation")
			}
			for _, change := range remote.changes {
				if change.ApplyToExistingDeployments == nil || *change.ApplyToExistingDeployments != enabled || string(change.DeploymentType) != "prod" || change.Name != "CONFIG" {
					t.Fatal("propagation consent or scope did not reach the exact mutation")
				}
			}
			if !remote.changes[2].Value.IsNull() {
				t.Fatal("propagated deletion did not send explicit null")
			}
		})
	}
}

func TestDefaultVariablePropagationActivationAndPolicyOnlyDisable(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDefaultVariableFixture(t, 1)
	args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "secret"}
	resource := &DefaultEnvironmentVariable{}
	created, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
	if err != nil {
		t.Fatal(err)
	}
	args.ApplyToExistingDeployments = true
	diff, err := resource.Diff(ctx, infer.DiffRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{State: created.Output, Inputs: args})
	if err != nil || !diff.HasChanges {
		t.Fatal("explicit consent activation was not visible in diff")
	}
	updated, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID, State: created.Output, Inputs: args})
	if err != nil || fixture.WriteCount() != 2 || !updated.Output.ApplyToExistingDeployments {
		t.Fatal("enabling propagation did not submit exactly one unchanged-value rollout")
	}
	args.ApplyToExistingDeployments = false
	disabled, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID, State: updated.Output, Inputs: args})
	if err != nil || disabled.Output.ApplyToExistingDeployments || fixture.WriteCount() != 2 {
		t.Fatal("disabling propagation wrote to running deployments or retained consent")
	}
	remote.mu.Lock()
	defer remote.mu.Unlock()
	if remote.changes[1].ApplyToExistingDeployments == nil || !*remote.changes[1].ApplyToExistingDeployments {
		t.Fatal("activation did not submit explicit consent")
	}
}

func TestDefaultVariablePropagationSuccessfulSubmissionNotReplayedAfterReadFailure(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDefaultVariableFixture(t, 1)
	resource := &DefaultEnvironmentVariable{}
	args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "secret"}
	created, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
	if err != nil {
		t.Fatal(err)
	}
	remote.mu.Lock()
	remote.readStatusAfterWrite = http.StatusServiceUnavailable
	remote.mu.Unlock()
	args.ApplyToExistingDeployments = true
	submitted, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID, State: created.Output, Inputs: args})
	var partial infer.ResourceInitFailedError
	if !errors.As(err, &partial) || submitted.Output.MetadataComplete || !submitted.Output.ApplyToExistingDeployments || fixture.WriteCount() != 2 {
		t.Fatal("successful rollout submission lost checkpointed consent after follow-up failure")
	}
	remote.mu.Lock()
	remote.readStatus, remote.readStatusAfterWrite = 0, 0
	remote.mu.Unlock()
	repaired, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID, State: submitted.Output, Inputs: args})
	if err != nil || !repaired.Output.MetadataComplete || fixture.WriteCount() != 2 {
		t.Fatal("metadata repair replayed accepted rollout submission")
	}
}

func TestDefaultVariableAbsentDeleteOnlyPropagatesWithCheckpointedConsent(t *testing.T) {
	t.Parallel()
	for _, enabled := range []bool{false, true} {
		ctx, fixture, remote := newDefaultVariableFixture(t, 1)
		args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "CONFIG", ApplyToExistingDeployments: enabled}
		id, _, _ := defaultVariableIdentity(args)
		if _, err := (&DefaultEnvironmentVariable{}).Delete(ctx, infer.DeleteRequest[DefaultEnvironmentVariableState]{ID: id, State: DefaultEnvironmentVariableState{DefaultEnvironmentVariableArgs: args}}); err != nil {
			t.Fatal(err)
		}
		expected := 0
		if enabled {
			expected = 1
		}
		if fixture.WriteCount() != expected {
			t.Fatal("absent default deletion ignored propagation consent semantics")
		}
		remote.mu.Lock()
		remote.readStatus = http.StatusNotFound
		remote.mu.Unlock()
		if _, err := (&DefaultEnvironmentVariable{}).Delete(ctx, infer.DeleteRequest[DefaultEnvironmentVariableState]{ID: id, State: DefaultEnvironmentVariableState{DefaultEnvironmentVariableArgs: args}}); err != nil || fixture.WriteCount() != expected {
			t.Fatal("missing project attempted propagation")
		}
	}
}
