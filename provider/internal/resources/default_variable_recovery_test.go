package resources

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func newRecoveringDefaultVariables(t *testing.T) (context.Context, *testutil.API, *testutil.DefaultVariables) {
	return newRecoveringDefaultVariablesWithBatch(t, 1)
}

func newRecoveringDefaultVariablesWithBatch(t *testing.T, batchSize int) (context.Context, *testutil.API, *testutil.DefaultVariables) {
	t.Helper()
	fixture := testutil.NewAPI(t)
	service := testutil.NewDefaultVariables(t, fixture)
	runtime := configuration.NewWithTransport(func(string) string { return "" }, fixture.Transport())
	if err := runtime.Configure(t.Context(), p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New("fixture-token"), "endpoint": property.New(fixture.URL()),
		"insecureDevelopment": property.New(true), "maxRetries": property.New(float64(0)),
		"requestsPerSecond": property.New(float64(100)), "defaultVariableBatchSize": property.New(float64(batchSize)),
	})}); err != nil {
		t.Fatal(err)
	}
	return runtime.Context(t.Context()), fixture, service
}

func TestDefaultVariableAmbiguousReadRecovery(t *testing.T) {
	for _, name := range []string{"committed500", "lost", "delayed", "absent", "different", "forbidden", "incomplete"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, fixture, service := newRecoveringDefaultVariables(t)
			behavior := testutil.DefaultVariableBehavior{Status: 500}
			confirmed := true
			zero := 0
			switch name {
			case "lost":
				behavior.LoseResponse = true
			case "delayed":
				behavior.HiddenReads = 2
			case "absent", "different":
				behavior.ApplyLimit, confirmed = &zero, false
			case "forbidden":
				behavior.ReadStatus, confirmed = 403, false
			case "incomplete":
				behavior.HasMore, confirmed = true, false
			}
			if name == "different" {
				service.Set(testutil.DefaultVariableKey{Project: 1, Type: api.DeploymentTypeProd, Name: "CONFIG"}, "old")
			}
			service.SetBehavior(behavior)
			args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "intended-secret"}
			start := time.Now()
			created, err := (&DefaultEnvironmentVariable{}).Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
			if confirmed && (err != nil || !created.Output.MetadataComplete || created.Output.Value != args.Value) {
				t.Fatalf("committed default did not recover: %v", err)
			}
			if !confirmed && (err == nil || strings.Contains(err.Error(), args.Value)) {
				t.Fatal("unconfirmed write was accepted or leaked its intended value")
			}
			_, changes, requests := service.Snapshot()
			if requests != 1 || len(changes) != 1 || time.Since(start) > 6*time.Second {
				t.Fatal("recovery replayed a mutation or exceeded its outer budget")
			}
			reads := len(fixture.Records()) - requests
			if reads < 1 || reads > 5 {
				t.Fatalf("unexpected recovery read count: %d", reads)
			}
		})
	}
}

func TestDefaultVariableRecoveryDeadlineAndCancellation(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		t.Run(map[bool]string{false: "deadline", true: "canceled"}[canceled], func(t *testing.T) {
			ctx, fixture, service := newRecoveringDefaultVariables(t)
			service.SetBehavior(testutil.DefaultVariableBehavior{HiddenReads: 100})
			client, err := clientFromContext(ctx)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
			defer cancel()
			if canceled {
				cancel()
			}
			start := time.Now()
			_, confirmed, err := recoverDefaultVariable(ctx, client, 1, DefaultEnvironmentVariableArgs{
				ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "secret",
			})
			if confirmed || (!errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled)) ||
				time.Since(start) > time.Second || fixture.WriteCount() != 0 {
				t.Fatalf("read recovery did not respect cancellation: %v", err)
			}
			if canceled && len(fixture.Records()) != 0 {
				t.Fatal("pre-canceled recovery made a request")
			}
		})
	}
}

func TestDefaultVariableUpdateCommittedErrorRecovers(t *testing.T) {
	ctx, fixture, service := newRecoveringDefaultVariables(t)
	args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "one"}
	resource := &DefaultEnvironmentVariable{}
	created, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
	if err != nil {
		t.Fatal(err)
	}
	args.Value = "two"
	service.SetBehavior(testutil.DefaultVariableBehavior{Status: http.StatusInternalServerError})
	updated, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{
		ID: created.ID, State: created.Output, Inputs: args,
	})
	if err != nil || updated.Output.Value != "two" || !updated.Output.MetadataComplete || fixture.WriteCount() != 2 {
		t.Fatalf("update did not recover without replay: %v", err)
	}
}

func TestDefaultVariableUncertainCreateRetainsIdentityButUnsentDoesNot(t *testing.T) {
	ctx, fixture, service := newRecoveringDefaultVariables(t)
	zero := 0
	service.SetBehavior(testutil.DefaultVariableBehavior{Status: 500, ApplyLimit: &zero, ReadStatus: 403})
	args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "pending-secret"}
	resource := &DefaultEnvironmentVariable{}
	created, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
	var partial infer.ResourceInitFailedError
	if !errors.As(err, &partial) || created.ID != "v1/default-variable/1/prod/CONFIG" ||
		created.Output.MetadataComplete || created.Output.MutationOutcome == nil ||
		*created.Output.MutationOutcome != defaultPending || created.Output.PendingValue == nil ||
		*created.Output.PendingValue != args.Value {
		t.Fatal("uncertain create lost pending intent or tuple identity")
	}
	before := len(fixture.Records())
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	unsent, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
	if err == nil || unsent.ID != "" || unsent.Output.MutationOutcome != nil || len(fixture.Records()) != before {
		t.Fatal("unsent create manufactured partial state")
	}
}

func TestDefaultVariableUncertainUpdatePreservesConfirmedValue(t *testing.T) {
	ctx, _, service := newRecoveringDefaultVariables(t)
	args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "confirmed-secret"}
	resource := &DefaultEnvironmentVariable{}
	created, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
	if err != nil {
		t.Fatal(err)
	}
	zero := 0
	service.SetBehavior(testutil.DefaultVariableBehavior{Status: 500, ApplyLimit: &zero})
	args.Value = "pending-secret"
	updated, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{
		ID: created.ID, State: created.Output, Inputs: args,
	})
	var partial infer.ResourceInitFailedError
	if !errors.As(err, &partial) || updated.Output.Value != created.Output.Value ||
		updated.Output.MetadataComplete || updated.Output.PendingValue == nil || *updated.Output.PendingValue != args.Value {
		t.Fatal("uncertain update replaced last confirmed value with unconfirmed intent")
	}
}

func TestDefaultVariablePendingRefreshAndReapply(t *testing.T) {
	ctx, fixture, service := newRecoveringDefaultVariables(t)
	args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "pending-secret"}
	state := pendingDefaultVariable(DefaultEnvironmentVariableState{DefaultEnvironmentVariableArgs: args}, args)
	id, _, _ := defaultVariableIdentity(args)
	resource := &DefaultEnvironmentVariable{}
	diff, err := resource.Diff(ctx, infer.DiffRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{State: state, Inputs: args})
	if err != nil || !diff.HasChanges || diff.DetailedDiff["mutationOutcome"].Kind != p.Update {
		t.Fatal("pending intent was invisible to diff")
	}
	readRequest := infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: id, State: state, Inputs: args}
	missing, err := resource.Read(ctx, readRequest)
	if err != nil || missing.ID != id || missing.State.MutationOutcome == nil || missing.State.MetadataComplete ||
		missing.Inputs.Value != args.Value {
		t.Fatal("temporarily absent pending tuple lost its checkpoint or inputs")
	}
	service.Set(testutil.DefaultVariableKey{Project: 1, Type: api.DeploymentTypeProd, Name: "CONFIG"}, args.Value)
	observed, err := resource.Read(ctx, readRequest)
	if err != nil || observed.State.MutationOutcome != nil || observed.State.PendingValue != nil || !observed.State.MetadataComplete {
		t.Fatal("authoritative match did not clear pending default intent")
	}
	updated, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{
		ID: id, State: state, Inputs: args,
	})
	if err != nil || updated.Output.MutationOutcome != nil || fixture.WriteCount() != 0 {
		t.Fatal("pending no-change repair repeated a mutation")
	}
	service.SetBehavior(testutil.DefaultVariableBehavior{ReadStatus: 404})
	gone, err := resource.Read(ctx, readRequest)
	if err != nil || gone.ID != "" {
		t.Fatal("confirmed missing parent did not clear scoped pending identity")
	}
}

func TestDefaultVariableLegacyStateDoesNotInventPendingEvidence(t *testing.T) {
	ctx, _, service := newRecoveringDefaultVariables(t)
	args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "secret", ApplyToExistingDeployments: true}
	service.Set(testutil.DefaultVariableKey{Project: 1, Type: api.DeploymentTypeProd, Name: "CONFIG"}, args.Value)
	state := DefaultEnvironmentVariableState{DefaultEnvironmentVariableArgs: args, MetadataComplete: true}
	id, _, _ := defaultVariableIdentity(args)
	read, err := (&DefaultEnvironmentVariable{}).Read(ctx, infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{
		ID: id, Inputs: args, State: state,
	})
	if err != nil || read.State.MutationOutcome != nil || read.State.PendingValue != nil || !read.State.ApplyToExistingDeployments {
		t.Fatal("legacy checkpoint invented an uncertain mutation or lost propagation policy")
	}
}

func TestDefaultVariableUncertainPropagationNeverReplays(t *testing.T) {
	ctx, fixture, service := newRecoveringDefaultVariables(t)
	service.SetBehavior(testutil.DefaultVariableBehavior{Status: 500})
	args := DefaultEnvironmentVariableArgs{
		ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "secret", ApplyToExistingDeployments: true,
	}
	resource := &DefaultEnvironmentVariable{}
	created, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
	var partial infer.ResourceInitFailedError
	if !errors.As(err, &partial) || created.Output.MutationOutcome == nil ||
		*created.Output.MutationOutcome != propagationUncertain || created.ID == "" {
		t.Fatal("ambiguous propagated create lost uncertainty")
	}
	service.SetBehavior(testutil.DefaultVariableBehavior{})
	read, err := resource.Read(ctx, infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{
		ID: created.ID, Inputs: args, State: created.Output,
	})
	if err != nil || !read.State.MetadataComplete || read.State.Value != args.Value ||
		read.State.MutationOutcome == nil || *read.State.MutationOutcome != propagationUncertain {
		t.Fatal("matching default value incorrectly proved rollout submission")
	}
	for range 2 {
		updated, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{
			ID: created.ID, State: read.State, Inputs: args,
		})
		if !errors.As(err, &partial) || !strings.Contains(strings.Join(partial.Reasons, " "), "relinquish") ||
			updated.Output.MutationOutcome == nil || fixture.WriteCount() != 1 {
			t.Fatal("unchanged apply cleared or replayed an uncertain rollout")
		}
	}
}

func TestDefaultVariablePropagationAcknowledgementRequiresSavedTransition(t *testing.T) {
	ctx, fixture, service := newRecoveringDefaultVariables(t)
	service.SetBehavior(testutil.DefaultVariableBehavior{Status: 500})
	args := DefaultEnvironmentVariableArgs{
		ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "secret", ApplyToExistingDeployments: true,
	}
	resource := &DefaultEnvironmentVariable{}
	created, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
	if err == nil || created.Output.MutationOutcome == nil {
		t.Fatal("test did not establish uncertain propagation")
	}
	service.SetBehavior(testutil.DefaultVariableBehavior{})
	args.ApplyToExistingDeployments = false
	acknowledged, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{
		ID: created.ID, State: created.Output, Inputs: args,
	})
	if err != nil || acknowledged.Output.MutationOutcome != nil || acknowledged.Output.PendingValue != nil ||
		acknowledged.Output.ApplyToExistingDeployments || fixture.WriteCount() != 1 {
		t.Fatal("acknowledgement submitted a rollout or failed to clear unresolved intent")
	}
	args.ApplyToExistingDeployments = true
	if _, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{
		ID: created.ID, State: created.Output, Inputs: args,
	}); err == nil || fixture.WriteCount() != 1 {
		t.Fatal("rollout could be resubmitted without the acknowledgement checkpoint")
	}
	submitted, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{
		ID: created.ID, State: acknowledged.Output, Inputs: args,
	})
	if err != nil || !submitted.Output.ApplyToExistingDeployments || submitted.Output.MutationOutcome != nil || fixture.WriteCount() != 2 {
		t.Fatal("explicit saved false-to-true transition did not submit exactly one new rollout")
	}
}

func TestDefaultVariableBatchIndependentOutcomes(t *testing.T) {
	for _, mode := range []string{"success", "committed500", "lost", "partial"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			ctx, fixture, service := newRecoveringDefaultVariablesWithBatch(t, 2)
			behavior := testutil.DefaultVariableBehavior{}
			switch mode {
			case "committed500":
				behavior.Status = 500
			case "lost":
				behavior.LoseResponse = true
			case "partial":
				one := 1
				behavior.Status, behavior.ApplyLimit = 500, &one
			}
			service.SetBehavior(behavior)
			unmanaged := testutil.DefaultVariableKey{Project: 1, Type: api.DeploymentTypeDev, Name: "CONFIG_0"}
			service.Set(unmanaged, "unmanaged-secret")
			type result struct {
				index    int
				response infer.CreateResponse[DefaultEnvironmentVariableState]
				err      error
			}
			results := make(chan result, 2)
			start := make(chan struct{})
			var ready sync.WaitGroup
			ready.Add(2)
			for index := range 2 {
				go func() {
					ready.Done()
					<-start
					response, err := (&DefaultEnvironmentVariable{}).Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{
						Inputs: DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production,
							Name: fmt.Sprintf("CONFIG_%d", index), Value: fmt.Sprintf("batch-secret-%d", index)},
					})
					results <- result{index: index, response: response, err: err}
				}()
			}
			ready.Wait()
			close(start)
			confirmed := 0
			for range 2 {
				result := <-results
				name, value := fmt.Sprintf("CONFIG_%d", result.index), fmt.Sprintf("batch-secret-%d", result.index)
				if result.response.ID != "v1/default-variable/1/prod/"+name {
					t.Fatal("batch entry lost independent tuple identity")
				}
				if result.err == nil {
					confirmed++
					if !result.response.Output.MetadataComplete || result.response.Output.Value != value ||
						result.response.Output.MutationOutcome != nil {
						t.Fatal("confirmed batch entry did not receive authoritative metadata")
					}
				} else {
					var partial infer.ResourceInitFailedError
					if !errors.As(result.err, &partial) || result.response.Output.MutationOutcome == nil ||
						*result.response.Output.MutationOutcome != defaultPending || result.response.Output.PendingValue == nil ||
						*result.response.Output.PendingValue != value || strings.Contains(strings.Join(partial.Reasons, " "), value) {
						t.Fatal("unconfirmed batch entry lost secret-safe recovery intent")
					}
				}
			}
			expected := 2
			if mode == "partial" {
				expected = 1
			}
			values, changes, requests := service.Snapshot()
			if confirmed != expected || requests != 1 || fixture.WriteCount() != 1 || len(changes) != 2 ||
				values[unmanaged] != "unmanaged-secret" {
				t.Fatalf("batch was replayed, confused member outcomes, or changed unmanaged scope: confirmed=%d requests=%d", confirmed, requests)
			}
			for _, count := range changes {
				if count != 1 {
					t.Fatal("an individual batch change was submitted more than once")
				}
			}
			for _, record := range fixture.Records() {
				if record.Method == http.MethodGet && !strings.Contains(record.RawQuery, "deploymentType=prod") {
					t.Fatal("batch verification did not preserve exact tuple filters")
				}
			}
		})
	}
}
