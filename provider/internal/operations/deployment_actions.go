package operations

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/oapi-codegen/nullable"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type DeploymentActionTarget struct {
	DeploymentName string `pulumi:"deploymentName"`
}

func (target *DeploymentActionTarget) Annotate(a infer.Annotator) {
	a.Describe(&target.DeploymentName, "Exact unescaped deployment name, not a URL or credential. Changing it intentionally submits a new action.")
}

type CustomDomainValidationArgs struct {
	ExecutionArgs
	DeploymentActionTarget
}

type CustomDomainValidationState struct {
	CustomDomainValidationArgs
	Receipt
}

type CustomDomainValidation struct {
	Controller[CustomDomainValidationArgs, CustomDomainValidationState]
}

func (operation *CustomDomainValidation) Annotate(a infer.Annotator) {
	a.SetToken("operations", "CustomDomainValidation")
	a.Describe(&operation, "Explicitly request revalidation of this deployment's unverified custom domains. Submitted means API acceptance, not successful DNS verification. No DNS changes, polling, domain creation or ownership transfer. Use listCustomDomains independently to observe pending/verified metadata. Refresh and no-op apply never resubmit; receipt deletion never detaches domains. Import/static lookup unsupported.")
}

func NewCustomDomainValidation() (*CustomDomainValidation, error) {
	controller, err := NewController(Definition[CustomDomainValidationArgs, CustomDomainValidationState]{
		Kind: "custom-domain-validation", Operation: "POST /deployments/{deployment_name}/validate_custom_domains",
		NewState: func(args CustomDomainValidationArgs) CustomDomainValidationState {
			return CustomDomainValidationState{CustomDomainValidationArgs: args}
		},
		Inputs: func(state CustomDomainValidationState) CustomDomainValidationArgs {
			return state.CustomDomainValidationArgs
		},
		Receipt:  func(state *CustomDomainValidationState) *Receipt { return &state.Receipt },
		Validate: func(args CustomDomainValidationArgs) error { return validateDeploymentTarget(args.DeploymentName) },
		Execute: func(ctx context.Context, args CustomDomainValidationArgs, _ *CustomDomainValidationState, attempt *Attempt) error {
			client, err := operationClient(ctx)
			if err != nil {
				return err
			}
			_, err = Submit[struct{}](ctx, attempt, client, func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.ValidateCustomDomains(ctx, args.DeploymentName)
			})
			return err
		},
	})
	if err != nil {
		return nil, err
	}
	return &CustomDomainValidation{Controller: *controller}, nil
}

type AttributionClaims struct {
	ComponentPath *string `pulumi:"componentPath,optional"`
	FunctionName  *string `pulumi:"functionName,optional"`
	FunctionType  *string `pulumi:"functionType,optional"`
}

func (claims *AttributionClaims) Annotate(a infer.Annotator) {
	a.Describe(&claims.ComponentPath, "Optional exact gateway attribution claim. Omit for a root-component caller; no inferred component path.")
	a.Describe(&claims.FunctionName, "Optional exact caller function attribution claim.")
	a.Describe(&claims.FunctionType, "Optional exact caller function-type attribution claim; not a permission grant.")
}

type LocalAiGatewayTokenArgs struct {
	ExecutionArgs
	DeploymentActionTarget
	Attribution *AttributionClaims `pulumi:"attribution,optional"`
}

type LocalAiGatewayTokenState struct {
	LocalAiGatewayTokenArgs
	Receipt
	Token *string `pulumi:"token,optional" provider:"secret"`
}

type LocalAiGatewayToken struct {
	Controller[LocalAiGatewayTokenArgs, LocalAiGatewayTokenState]
}

func (operation *LocalAiGatewayToken) Annotate(a infer.Annotator) {
	a.SetToken("operations", "LocalAiGatewayToken")
	a.Describe(&operation, "Explicitly mint a short-lived AI gateway JWT for a verified local deployment. Requires supported deployment metadata before the single mint request; cloud targets fail without minting. Token is a secret historical output, not automatically renewed or revoked on receipt deletion. Expiry does not cause drift or a refresh mint. Inspect the target then intentionally change executionKey to mint again. Import/static lookup unsupported.")
}

func (args *LocalAiGatewayTokenArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.Attribution, "Optional caller attribution. Omission sends the required API attribution object with all claims absent, without inventing a caller identity.")
}

func (state *LocalAiGatewayTokenState) Annotate(a infer.Annotator) {
	a.Describe(&state.Token, "One-time short-lived secret returned by the mint endpoint; absent for unconfirmed/uncertain minting. Preserved historically even after expiry. Not a durable integration credential.")
}

func (operation *LocalAiGatewayToken) WireDependencies(f infer.FieldSelector, args *LocalAiGatewayTokenArgs, state *LocalAiGatewayTokenState) {
	operation.Controller.WireDependencies(f, args, state)
	f.OutputField(&state.Token).AlwaysSecret()
}

func NewLocalAiGatewayToken() (*LocalAiGatewayToken, error) {
	controller, err := NewController(Definition[LocalAiGatewayTokenArgs, LocalAiGatewayTokenState]{
		Kind: "local-ai-gateway-token", Operation: "POST /deployments/{deployment_name}/mint_ai_gateway_jwt",
		NewState: func(args LocalAiGatewayTokenArgs) LocalAiGatewayTokenState {
			return LocalAiGatewayTokenState{LocalAiGatewayTokenArgs: args}
		},
		Inputs:   func(state LocalAiGatewayTokenState) LocalAiGatewayTokenArgs { return state.LocalAiGatewayTokenArgs },
		Receipt:  func(state *LocalAiGatewayTokenState) *Receipt { return &state.Receipt },
		Validate: func(args LocalAiGatewayTokenArgs) error { return validateDeploymentTarget(args.DeploymentName) },
		Execute:  executeLocalAiGatewayToken,
	})
	if err != nil {
		return nil, err
	}
	return &LocalAiGatewayToken{Controller: *controller}, nil
}

func executeLocalAiGatewayToken(ctx context.Context, args LocalAiGatewayTokenArgs, state *LocalAiGatewayTokenState, attempt *Attempt) error {
	client, err := operationClient(ctx)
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
	local, err := remote.AsPlatformDeploymentResponse1()
	if err != nil || local.Kind != "local" || local.Name != args.DeploymentName {
		return errors.New("AI gateway minting requires exact supported local deployment metadata, not a cloud or mismatched target")
	}
	body := api.MintLocalAiGatewayJwtArgs{}
	if args.Attribution != nil {
		claims := args.Attribution
		if claims.ComponentPath != nil {
			body.Attribution.ComponentPath = nullable.NewNullableWithValue(*claims.ComponentPath)
		}
		if claims.FunctionName != nil {
			body.Attribution.FunctionName = nullable.NewNullableWithValue(*claims.FunctionName)
		}
		if claims.FunctionType != nil {
			body.Attribution.FunctionType = nullable.NewNullableWithValue(*claims.FunctionType)
		}
	}
	response, err := Submit[api.MintLocalAiGatewayJwtResponse](ctx, attempt, client, func(ctx context.Context, wire *api.Client) (*http.Response, error) {
		return wire.MintAiGatewayJwt(ctx, args.DeploymentName, body)
	})
	if err != nil {
		return err
	}
	if strings.TrimSpace(response.Token) == "" {
		return errors.New("AI gateway mint response contained no usable token; accepted receipt retained without inventing a secret")
	}
	state.Token = &response.Token
	return attempt.Confirm()
}
