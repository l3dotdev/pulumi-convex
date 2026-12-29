package operations

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/management"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

type unitArgs struct {
	ExecutionArgs
	Target string `pulumi:"target"`
}
type unitState struct {
	unitArgs
	Receipt
	Lost bool `pulumi:"lost,optional"`
}

func definition() Definition[unitArgs, unitState] {
	return Definition[unitArgs, unitState]{
		Kind: "unit-action", Operation: "POST /deployments/{deployment_name}/validate_custom_domains",
		NewState: func(args unitArgs) unitState { return unitState{unitArgs: args} },
		Inputs:   func(state unitState) unitArgs { return state.unitArgs },
		Receipt:  func(state *unitState) *Receipt { return &state.Receipt },
		Execute:  func(context.Context, unitArgs, *unitState, *Attempt) error { return nil },
	}
}

func controller(t *testing.T, def Definition[unitArgs, unitState]) *Controller[unitArgs, unitState] {
	t.Helper()
	value, err := NewController(def)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestDefinitionRejectsUncataloguedAndResourceMutations(t *testing.T) {
	for _, edit := range []func(*Definition[unitArgs, unitState]){
		func(def *Definition[unitArgs, unitState]) { def.Kind = "bad/kind" },
		func(def *Definition[unitArgs, unitState]) { def.Operation = "GET /projects/{project_id}" },
		func(def *Definition[unitArgs, unitState]) { def.Operation = "POST /teams/{team_id}/create_project" },
		func(def *Definition[unitArgs, unitState]) { def.Operation = "POST /arbitrary" },
		func(def *Definition[unitArgs, unitState]) { def.NewState = nil },
		func(def *Definition[unitArgs, unitState]) { def.Inputs = nil },
		func(def *Definition[unitArgs, unitState]) { def.Receipt = nil },
		func(def *Definition[unitArgs, unitState]) { def.Execute = nil },
	} {
		def := definition()
		edit(&def)
		if _, err := NewController(def); err == nil {
			t.Fatal("unsafe/unwired operation definition accepted")
		}
	}
}

func TestControllerCheckDefaultsAndApplyPrerequisites(t *testing.T) {
	def := definition()
	def.Defaults = func(_ context.Context, raw property.Map) property.Map {
		return raw.Set("target", property.New("default-target"))
	}
	def.Validate = func(args unitArgs) error {
		if args.ExecutionKey == "invalid" {
			return errors.New("invalid local intent")
		}
		return nil
	}
	value := controller(t, def)
	checked, err := value.Check(t.Context(), infer.CheckRequest{NewInputs: property.NewMap(map[string]property.Value{"executionKey": property.New("one")})})
	if err != nil || len(checked.Failures) != 0 || checked.Inputs.Target != "default-target" {
		t.Fatal("operation defaults were not checked")
	}
	checked, err = value.Check(t.Context(), infer.CheckRequest{NewInputs: property.NewMap(map[string]property.Value{"executionKey": property.New("invalid")})})
	if err != nil || len(checked.Failures) != 1 {
		t.Fatal("local operation validation was bypassed")
	}
	checked, err = value.Check(t.Context(), infer.CheckRequest{NewInputs: property.NewMap(map[string]property.Value{"executionKey": property.New(float64(1))})})
	if err != nil || len(checked.Failures) == 0 {
		t.Fatal("invalid operation input type was accepted")
	}
	for _, key := range []string{"", "invalid"} {
		if _, err := value.Create(t.Context(), infer.CreateRequest[unitArgs]{Inputs: unitArgs{ExecutionArgs: ExecutionArgs{ExecutionKey: key}}}); err == nil {
			t.Fatal("real Create bypassed execution-key/local validation")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := value.Create(ctx, infer.CreateRequest[unitArgs]{Inputs: unitArgs{ExecutionArgs: ExecutionArgs{ExecutionKey: "one"}}}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled create continued")
	}
	def = definition()
	def.Random = errorReader{}
	if _, err := controller(t, def).Create(t.Context(), infer.CreateRequest[unitArgs]{Inputs: unitArgs{ExecutionArgs: ExecutionArgs{ExecutionKey: "one"}}}); err == nil {
		t.Fatal("failed random identity allocation continued")
	}
	for _, perform := range []func(context.Context, unitArgs, *unitState, *Attempt) error{
		func(context.Context, unitArgs, *unitState, *Attempt) error { return nil },
		func(context.Context, unitArgs, *unitState, *Attempt) error {
			return errors.New("operation-secret-sentinel")
		},
	} {
		def = definition()
		def.Execute = perform
		result, err := controller(t, def).Create(t.Context(), infer.CreateRequest[unitArgs]{Inputs: unitArgs{ExecutionArgs: ExecutionArgs{ExecutionKey: "one"}}})
		if err == nil || result.ID != "" || strings.Contains(err.Error(), "operation-secret-sentinel") {
			t.Fatal("unsubmitted action fabricated a receipt or exposed callback errors")
		}
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestReceiptValidationRandomIdentityAndLostCallbackState(t *testing.T) {
	for _, kind := range []string{"", strings.Repeat("a", 65), "UPPER", "bad/kind"} {
		if validKind(kind) {
			t.Fatal("invalid receipt kind accepted")
		}
	}
	for _, key := range []string{"", string([]byte{0xff}), "bad\rkey", strings.Repeat("a", 257)} {
		if validateExecutionKey(key) == nil {
			t.Fatal("invalid intent accepted")
		}
	}
	id, err := newReceiptID("unit-action", strings.NewReader(strings.Repeat("x", 16)))
	if err != nil || validateReceiptID(id, "unit-action") != nil {
		t.Fatal("valid receipt ID failed canonical codec")
	}
	receipt := Receipt{ReceiptID: id, Operation: "unit-action", Outcome: Submitted}
	if err := validateRecorded(id, "unit-action", receipt); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"bad", id + "0", strings.ToUpper(id), "v1/operation/other/" + strings.Repeat("0", 32)} {
		if validateReceiptID(bad, "unit-action") == nil {
			t.Fatal("invalid receipt identity accepted")
		}
	}
	for _, bad := range []Receipt{{}, {ReceiptID: id + "0", Operation: "unit-action", Outcome: Submitted}, {ReceiptID: id, Operation: "other", Outcome: Submitted}, {ReceiptID: id, Operation: "unit-action"}} {
		if validateRecorded(id, "unit-action", bad) == nil {
			t.Fatal("fabricated receipt state accepted")
		}
	}
	def := definition()
	def.Receipt = func(state *unitState) *Receipt {
		if state.Lost {
			return nil
		}
		return &state.Receipt
	}
	def.Execute = func(_ context.Context, _ unitArgs, state *unitState, attempt *Attempt) error {
		attempt.attempted, attempt.accepted = true, true
		state.Lost = true
		return nil
	}
	result, err := controller(t, def).Create(t.Context(), infer.CreateRequest[unitArgs]{Inputs: unitArgs{ExecutionArgs: ExecutionArgs{ExecutionKey: "one"}}})
	if err == nil || result.ID == "" || result.Output.ReceiptID != result.ID || result.Output.Outcome != Submitted || result.Output.Lost {
		t.Fatal("accepted operation lost its fallback receipt on malformed callback state")
	}
}

func TestReceiptCallbacksNeverInventHistoryOrReplay(t *testing.T) {
	args := unitArgs{ExecutionArgs: ExecutionArgs{ExecutionKey: "one"}, Target: "target"}
	def := definition()
	value := controller(t, def)
	id := "v1/operation/unit-action/" + strings.Repeat("0", 32)
	state := unitState{unitArgs: args, Receipt: Receipt{ReceiptID: id, Operation: "unit-action", Outcome: Uncertain}}
	preview, err := value.Update(t.Context(), infer.UpdateRequest[unitArgs, unitState]{ID: id, State: state, Inputs: args, DryRun: true})
	if err != nil || preview.Output.Outcome != Uncertain {
		t.Fatal("uncertain preview altered history or failed")
	}
	_, err = value.Update(t.Context(), infer.UpdateRequest[unitArgs, unitState]{ID: id, State: state, Inputs: args})
	var partial infer.ResourceInitFailedError
	if !errors.As(err, &partial) {
		t.Fatal("same-intent uncertainty was cleared")
	}
	for _, id := range []string{"bad", id} {
		empty := unitState{unitArgs: args}
		if _, err := value.Read(t.Context(), infer.ReadRequest[unitArgs, unitState]{ID: id, State: empty}); err == nil {
			t.Fatal("read invented receipt history")
		}
		if _, err := value.Diff(t.Context(), infer.DiffRequest[unitArgs, unitState]{ID: id, State: empty, Inputs: args}); err == nil {
			t.Fatal("diff accepted imported receipt history")
		}
		if _, err := value.Update(t.Context(), infer.UpdateRequest[unitArgs, unitState]{ID: id, State: empty, Inputs: args}); err == nil {
			t.Fatal("update accepted imported receipt history")
		}
	}
	def.Receipt = func(*unitState) *Receipt { return nil }
	value = controller(t, def)
	if _, err := value.Create(t.Context(), infer.CreateRequest[unitArgs]{Inputs: args}); err == nil {
		t.Fatal("create accepted unwired receipt state")
	}
	if _, err := value.Read(t.Context(), infer.ReadRequest[unitArgs, unitState]{ID: id, State: state}); err == nil {
		t.Fatal("read accepted unwired receipt state")
	}
	if _, err := value.Diff(t.Context(), infer.DiffRequest[unitArgs, unitState]{ID: id, State: state, Inputs: args}); err == nil {
		t.Fatal("diff accepted unwired receipt state")
	}
	if _, err := value.Update(t.Context(), infer.UpdateRequest[unitArgs, unitState]{ID: id, State: state, Inputs: args}); err == nil {
		t.Fatal("update accepted unwired receipt state")
	}
}

func TestSafeExecutionErrorsAndReadInputWrapper(t *testing.T) {
	for _, err := range []error{context.Canceled, context.DeadlineExceeded, errors.New("operation-secret-sentinel"), &management.Failure{Operation: "validate custom domains", Kind: management.Authorization, Status: 403}} {
		text := safeExecutionError(err)
		if text == "" || strings.Contains(text, "operation-secret-sentinel") {
			t.Fatal("operation diagnostics exposed raw callback error")
		}
	}
	for _, test := range []struct {
		typ string
		id  string
		err error
	}{
		{"convex:operations:FixtureReceipt", "known", nil}, {"convex:index:Project", "known", nil}, {"convex:operations:FixtureReceipt", "", nil}, {"convex:operations:FixtureReceipt", "known", errors.New("failed")},
	} {
		provider := WithReceiptReadInputs(p.Provider{Read: func(context.Context, p.ReadRequest) (p.ReadResponse, error) {
			return p.ReadResponse{ID: test.id, Inputs: property.NewMap(map[string]property.Value{"label": property.New("private")})}, test.err
		}})
		response, err := provider.Read(t.Context(), p.ReadRequest{Urn: resource.URN("urn:pulumi:test::test::" + test.typ + "::object"), Properties: property.NewMap(map[string]property.Value{"label": property.New("private").WithSecret(true)})})
		shouldSecret := test.typ == "convex:operations:FixtureReceipt" && test.id != "" && test.err == nil
		if !errors.Is(err, test.err) || response.Inputs.Get("label").IsSecret() != shouldSecret {
			t.Fatal("receipt secret shape wrapper affected another resource/error or lost historical secrecy")
		}
	}
}
