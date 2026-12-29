package testutil

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/operations"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"
)

// ReceiptFixture exists only in the test-only plugin and protocol tests. It is
// deliberately absent from the production provider/schema/consumer SDK.
type ReceiptFixture struct {
	operations.Controller[ReceiptFixtureArgs, ReceiptFixtureState]
}

type ReceiptFixtureArgs struct {
	operations.ExecutionArgs
	DeploymentName string `pulumi:"deploymentName"`
	AuditLabel     string `pulumi:"auditLabel" provider:"secret"`
}

type ReceiptFixtureState struct {
	ReceiptFixtureArgs
	operations.Receipt
	Observed *bool `pulumi:"observed,optional"`
}

func (operation *ReceiptFixture) Annotate(a infer.Annotator) {
	a.SetToken("operations", "FixtureReceipt")
	a.Describe(&operation, "Test-only shared receipt controller fixture; never a published resource.")
}

func (operation *ReceiptFixture) WireDependencies(f infer.FieldSelector, args *ReceiptFixtureArgs, state *ReceiptFixtureState) {
	operation.Controller.WireDependencies(f, args, state)
	f.OutputField(&state.AuditLabel).AlwaysSecret()
}

func NewReceiptProvider() (p.Provider, error) {
	controller, err := operations.NewController(operations.Definition[ReceiptFixtureArgs, ReceiptFixtureState]{
		Kind: "fixture-validation", Operation: "POST /deployments/{deployment_name}/validate_custom_domains",
		NewState: func(args ReceiptFixtureArgs) ReceiptFixtureState {
			return ReceiptFixtureState{ReceiptFixtureArgs: args}
		},
		Inputs:  func(state ReceiptFixtureState) ReceiptFixtureArgs { return state.ReceiptFixtureArgs },
		Receipt: func(state *ReceiptFixtureState) *operations.Receipt { return &state.Receipt },
		Validate: func(args ReceiptFixtureArgs) error {
			if args.DeploymentName == "" || strings.ContainsAny(args.DeploymentName, "/\\%?#") || args.DeploymentName == "." || args.DeploymentName == ".." {
				return errors.New("fixture deployment selector is invalid")
			}
			return nil
		},
		Execute: func(ctx context.Context, args ReceiptFixtureArgs, state *ReceiptFixtureState, attempt *operations.Attempt) error {
			runtime := configuration.FromContext(ctx)
			if runtime == nil {
				return errors.New("fixture provider is unconfigured")
			}
			client, err := runtime.Client()
			if err != nil {
				return err
			}
			_, err = operations.Submit[struct{}](ctx, attempt, client, func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.ValidateCustomDomains(ctx, args.DeploymentName)
			})
			if err != nil {
				return err
			}
			if args.AuditLabel == "observation-fails" {
				return errors.New("operation-secret-sentinel")
			}
			if args.AuditLabel == "confirmed" {
				state.Observed = new(true)
				return attempt.Confirm()
			}
			return nil
		},
	})
	if err != nil {
		return p.Provider{}, err
	}
	runtime := configuration.New(os.Getenv)
	return runtime.Wrap(operations.WithReceiptReadInputs(infer.Provider(infer.Options{
		Config:    infer.Config(&configuration.Config{}),
		Resources: []infer.InferredResource{infer.Resource(&ReceiptFixture{Controller: *controller})},
		ModuleMap: map[tokens.ModuleName]tokens.ModuleName{"configuration": "index", "operations": "operations"},
	}))), nil
}
