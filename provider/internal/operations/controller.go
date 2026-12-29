package operations

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"time"

	contractdata "github.com/l3dev/pulumi-convex/provider/api"
	"github.com/l3dev/pulumi-convex/provider/internal/contract"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

// Definition wires concrete, typed operation resources. It is Go-only provider
// code, not a generic public HTTP/action escape hatch. Execute must use Submit
// for its single mutation and may then perform supported read-only observation.
type Definition[I Keyed, O any] struct {
	Kind      string
	Operation string
	NewState  func(I) O
	Inputs    func(O) I
	Receipt   func(*O) *Receipt
	Execute   func(context.Context, I, *O, *Attempt) error
	Validate  func(I) error
	// Preflight is a fixed provider-owned authorization/availability guard.
	// It runs only during real create, before allocating or submitting a receipt.
	Preflight func(context.Context, I) error
	Defaults  func(context.Context, property.Map) property.Map
	Random    io.Reader
}

type Controller[I Keyed, O any] struct{ definition Definition[I, O] }

// Embed the controller by value in concrete resources: the pinned inference
// annotator traverses zero resource values, including embedded fields.
func NewController[I Keyed, O any](definition Definition[I, O]) (*Controller[I, O], error) {
	inventory, err := contract.ReadInventory([]byte(contractdata.Inventory()))
	if err != nil {
		return nil, err
	}
	binding, exists := inventory.Bindings[definition.Operation]
	if !validKind(definition.Kind) || !exists || binding.Kind != "operation" || !strings.HasPrefix(definition.Operation, "POST ") ||
		reflect.TypeFor[I]().Kind() != reflect.Struct || reflect.TypeFor[O]().Kind() != reflect.Struct ||
		definition.NewState == nil || definition.Inputs == nil || definition.Receipt == nil || definition.Execute == nil {
		return nil, errors.New("operation definition requires a fixed catalogued action and typed state/receipt callbacks")
	}
	return &Controller[I, O]{definition: definition}, nil
}

func (controller *Controller[I, O]) Check(ctx context.Context, request infer.CheckRequest) (infer.CheckResponse[I], error) {
	raw := request.NewInputs
	if controller.definition.Defaults != nil {
		raw = controller.definition.Defaults(ctx, raw)
	}
	args, failures, err := infer.DefaultCheck[I](ctx, raw)
	if err != nil || len(failures) != 0 {
		return infer.CheckResponse[I]{Inputs: args, Failures: failures}, err
	}
	if !raw.Get("executionKey").IsComputed() {
		if err := validateExecutionKey(args.Execution().ExecutionKey); err != nil {
			failures = append(failures, p.CheckFailure{Property: "executionKey", Reason: err.Error()})
		}
	}
	if !raw.HasComputed() && controller.definition.Validate != nil {
		if err := controller.definition.Validate(args); err != nil {
			failures = append(failures, p.CheckFailure{Property: "", Reason: err.Error()})
		}
	}
	return infer.CheckResponse[I]{Inputs: args, Failures: failures}, nil
}

func (controller *Controller[I, O]) WireDependencies(f infer.FieldSelector, _ *I, state *O) {
	receipt := controller.definition.Receipt(state)
	if receipt == nil {
		return
	}
	f.OutputField(&receipt.ReceiptID).NeverSecret()
	f.OutputField(&receipt.Operation).NeverSecret()
	f.OutputField(&receipt.Outcome).NeverSecret()
	f.OutputField(&receipt.StartedAt).NeverSecret()
	f.OutputField(&receipt.FinishedAt).NeverSecret()
}

func (controller *Controller[I, O]) Diff(ctx context.Context, request infer.DiffRequest[I, O]) (infer.DiffResponse, error) {
	state := request.State
	receipt := controller.definition.Receipt(&state)
	if receipt == nil {
		return infer.DiffResponse{}, errors.New("operation state has no receipt")
	}
	if err := validateRecorded(request.ID, controller.definition.Kind, *receipt); err != nil {
		return infer.DiffResponse{}, err
	}
	diffs := intentDiff(controller.definition.Inputs(state), request.Inputs)
	// Typed decoding intentionally does not substitute old values for unknowns.
	// Ensure an unresolved changed input remains visible as replacement intent.
	if raw, ok := infer.GetRawRequest[p.DiffRequest](ctx); ok {
		for key := range intentFields(request.Inputs) {
			if raw.Inputs.Get(key).HasComputed() && !raw.State.Get(key).Equals(raw.Inputs.Get(key)) {
				diffs[key] = p.PropertyDiff{Kind: p.UpdateReplace, InputDiff: true}
			}
		}
	}
	if len(diffs) == 0 && receipt.Outcome == Uncertain {
		// A refresh cannot silently turn an uncertain action into success by
		// clearing engine initialization errors. Same-intent Update only
		// reports the retained uncertainty; it never invokes Execute.
		diffs["outcome"] = p.PropertyDiff{Kind: p.Update, InputDiff: false}
	}
	return infer.DiffResponse{HasChanges: len(diffs) > 0, DetailedDiff: diffs}, nil
}

func (controller *Controller[I, O]) Create(ctx context.Context, request infer.CreateRequest[I]) (infer.CreateResponse[O], error) {
	state := controller.definition.NewState(request.Inputs)
	if request.DryRun {
		return infer.CreateResponse[O]{Output: state}, nil
	}
	if raw, ok := infer.GetRawRequest[p.CreateRequest](ctx); ok && raw.Properties.HasComputed() {
		return infer.CreateResponse[O]{}, errors.New("operation execution requires known desired inputs; no prior-state substitution or fallback execution")
	}
	if err := validateExecutionKey(request.Inputs.Execution().ExecutionKey); err != nil {
		return infer.CreateResponse[O]{}, err
	}
	if controller.definition.Validate != nil {
		if err := controller.definition.Validate(request.Inputs); err != nil {
			return infer.CreateResponse[O]{}, err
		}
	}
	if controller.definition.Preflight != nil {
		if err := controller.definition.Preflight(ctx, request.Inputs); err != nil {
			return infer.CreateResponse[O]{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return infer.CreateResponse[O]{}, err
	}
	receipt := controller.definition.Receipt(&state)
	if receipt == nil {
		return infer.CreateResponse[O]{}, errors.New("operation state has no receipt")
	}
	id, err := newReceiptID(controller.definition.Kind, controller.definition.Random)
	if err != nil {
		return infer.CreateResponse[O]{}, err
	}
	started, err := identity.SafeTimestamp(time.Now().UnixMilli())
	if err != nil {
		return infer.CreateResponse[O]{}, err
	}
	*receipt = Receipt{ReceiptID: id, Operation: controller.definition.Kind, StartedAt: &started}
	fallback := state
	attempt := &Attempt{operation: controller.definition.Operation}
	err = controller.definition.Execute(ctx, request.Inputs, &state, attempt)
	if !attempt.attempted {
		if err == nil {
			err = errors.New("operation callback did not submit an action")
		}
		return infer.CreateResponse[O]{}, errors.New(safeExecutionError(err))
	}
	if !attempt.accepted && !attempt.uncertain {
		return infer.CreateResponse[O]{}, errors.New(safeExecutionError(err))
	}
	finished := float64(time.Now().UnixMilli())
	// A callback may replace state while decoding typed outputs. Re-establish
	// the provider-owned receipt rather than trusting callback-supplied IDs.
	receipt = controller.definition.Receipt(&state)
	if receipt == nil {
		state = fallback
		receipt = controller.definition.Receipt(&state)
		err = errors.New("operation callback lost its receipt")
	}
	*receipt = Receipt{ReceiptID: id, Operation: controller.definition.Kind, StartedAt: &started, FinishedAt: &finished, Outcome: Submitted}
	if attempt.uncertain {
		receipt.Outcome = Uncertain
	} else if attempt.confirmed && err == nil {
		receipt.Outcome = Succeeded
	}
	response := infer.CreateResponse[O]{ID: id, Output: state}
	if err != nil || attempt.uncertain {
		return response, infer.ResourceInitFailedError{Reasons: []string{safeExecutionError(err), receiptGuidance(receipt.Outcome)}}
	}
	return response, nil
}

func (controller *Controller[I, O]) Read(_ context.Context, request infer.ReadRequest[I, O]) (infer.ReadResponse[I, O], error) {
	state := request.State
	receipt := controller.definition.Receipt(&state)
	if receipt == nil {
		return infer.ReadResponse[I, O]{}, errors.New("operation state has no receipt")
	}
	if err := validateRecorded(request.ID, controller.definition.Kind, *receipt); err != nil {
		return infer.ReadResponse[I, O]{}, err
	}
	return infer.ReadResponse[I, O]{ID: request.ID, Inputs: controller.definition.Inputs(state), State: state}, nil
}

func (controller *Controller[I, O]) Update(_ context.Context, request infer.UpdateRequest[I, O]) (infer.UpdateResponse[O], error) {
	state := request.State
	receipt := controller.definition.Receipt(&state)
	if receipt == nil {
		return infer.UpdateResponse[O]{}, errors.New("operation state has no receipt")
	}
	if err := validateRecorded(request.ID, controller.definition.Kind, *receipt); err != nil {
		return infer.UpdateResponse[O]{}, err
	}
	if len(intentDiff(controller.definition.Inputs(state), request.Inputs)) != 0 {
		return infer.UpdateResponse[O]{}, errors.New("operation intent changes require a replacement receipt; in-place Update cannot execute an action")
	}
	response := infer.UpdateResponse[O]{Output: state}
	if receipt.Outcome == Uncertain && !request.DryRun {
		return response, infer.ResourceInitFailedError{Reasons: []string{receiptGuidance(Uncertain)}}
	}
	return response, nil
}

func (*Controller[I, O]) Delete(context.Context, infer.DeleteRequest[O]) (infer.DeleteResponse, error) {
	return infer.DeleteResponse{}, nil // Forgetting a receipt is never an inverse action.
}

func receiptGuidance(outcome ReceiptOutcome) string {
	if outcome == Uncertain {
		return "Operation outcome is uncertain. Receipt retained; no action was replayed. Inspect remote state before intentionally changing executionKey/arguments. Refresh cannot prove rollback, and losing this checkpoint can lose the receipt."
	}
	return "Operation was accepted, but follow-up observation failed. Receipt retained; subsequent reconciliation must not resubmit the action. API acceptance is not proof of asynchronous convergence."
}

func intentDiff[I any](old, new I) map[string]p.PropertyDiff {
	before, after := intentFields(old), intentFields(new)
	result := map[string]p.PropertyDiff{}
	for key, value := range after {
		if !reflect.DeepEqual(before[key], value) {
			result[key] = p.PropertyDiff{Kind: p.UpdateReplace, InputDiff: true}
		}
	}
	return result
}

func intentFields(value any) map[string]any {
	result := map[string]any{}
	var walk func(reflect.Value)
	walk = func(value reflect.Value) {
		for value.Kind() == reflect.Pointer {
			if value.IsNil() {
				return
			}
			value = value.Elem()
		}
		if value.Kind() != reflect.Struct {
			return
		}
		for index := range value.NumField() {
			field := value.Type().Field(index)
			item := value.Field(index)
			tag := strings.Split(field.Tag.Get("pulumi"), ",")[0]
			if field.PkgPath != "" {
				continue
			}
			if field.Anonymous && tag == "" {
				walk(item)
				continue
			}
			if tag != "" && tag != "-" {
				result[tag] = item.Interface()
			}
		}
	}
	walk(reflect.ValueOf(value))
	return result
}
