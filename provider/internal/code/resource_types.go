package code

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"

	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

type TypecheckMode string

var fingerprintInputFields = []string{"workingDirectory", "workspaceRoot", "sources", "typecheck", "codegen", "auditMessage", "redeployTrigger", "deploymentName", "allowDeletingLargeIndexes", "allowUnstagingSchema"}

func (TypecheckMode) Values() []infer.EnumValue[TypecheckMode] {
	return []infer.EnumValue[TypecheckMode]{{Name: "Enable", Value: "enable"}, {Name: "Disable", Value: "disable"}}
}

type CodeDeploymentArgs struct {
	DeploymentName            string         `pulumi:"deploymentName"`
	DeployKey                 string         `pulumi:"deployKey" provider:"secret"`
	WorkingDirectory          string         `pulumi:"workingDirectory"`
	WorkspaceRoot             *string        `pulumi:"workspaceRoot,optional"`
	Sources                   *Sources       `pulumi:"sources,optional"`
	Typecheck                 *TypecheckMode `pulumi:"typecheck,optional"`
	Codegen                   *bool          `pulumi:"codegen,optional"`
	AuditMessage              *string        `pulumi:"auditMessage,optional"`
	RedeployTrigger           *string        `pulumi:"redeployTrigger,optional"`
	DryRunOnPreview           bool           `pulumi:"dryRunOnPreview,optional"`
	TimeoutSeconds            int            `pulumi:"timeoutSeconds,optional"`
	AllowDeletingLargeIndexes bool           `pulumi:"allowDeletingLargeIndexes,optional"`
	AllowUnstagingSchema      bool           `pulumi:"allowUnstagingSchema,optional"`
	SourceFingerprint         *string        `pulumi:"sourceFingerprint,optional"`
	ReleaseFingerprint        *string        `pulumi:"releaseFingerprint,optional"`
}

type CodeDeploymentState struct {
	CodeDeploymentArgs
	LastAppliedFingerprint *string  `pulumi:"lastAppliedFingerprint,optional"`
	AppliedAt              *float64 `pulumi:"appliedAt,optional"`
	AppliedCLIVersion      *string  `pulumi:"appliedCliVersion,optional"`
	DeploymentURL          *string  `pulumi:"deploymentUrl,optional"`
	ObservedDeploymentType *string  `pulumi:"observedDeploymentType,optional"`
	AttemptedFingerprint   *string  `pulumi:"attemptedFingerprint,optional"`
	Outcome                *string  `pulumi:"outcome,optional"`
	PreviewValidation      *string  `pulumi:"previewValidation,optional"`
}

type CodeDeployment struct {
	runner Runner
	node   string
}

// NewCodeDeployment uses only the pinned, fixture-verified compatibility policy.
func NewCodeDeployment() *CodeDeployment { return &CodeDeployment{runner: NewProcessRunner()} }

// WithRunner is a Go-only dependency-injection seam for the private fixture
// plugin. It is not part of the provider schema or consumer SDK.
func WithRunner(runner Runner, node string) *CodeDeployment {
	return &CodeDeployment{runner: runner, node: node}
}

func (resource *CodeDeployment) Annotate(a infer.Annotator) {
	a.SetToken("index", "CodeDeployment")
	a.Describe(&resource, "Workspace code-release receipt for an existing hosted target; never creates/deletes the backend, clears code or rolls back data. Uses the application's installed lockfile-controlled convex 1.52.0 CLI with Node >=22 in an isolated copy. Existing prod/dev/preview/custom paths and dry-run suppression are fixture-verified, not live-verified. Import/static lookup unsupported. dryRunOnPreview defaults false; no validation guarantee on no-change previews or data rollback/full code-drift guarantee.")
}

func (args *CodeDeploymentArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.DeploymentName, "Exact existing hosted deployment name. Target changes replace the code receipt without deleting either backend.")
	a.Describe(&args.DeployKey, "Required secret deployment-specific dev/prod/existing-preview/custom key whose encoded name matches deploymentName. No project/provisioning key, ambient key, old-state key or management-token fallback.")
	a.Describe(&args.WorkingDirectory, "Installed application directory on the provider host. Files must exist during planning/apply; no remote build/archive or implicit installation.")
	a.Describe(&args.WorkspaceRoot, "Declared workspace root containing the app and pnpm-lock.yaml; defaults to the nearest ancestor lockfile. Imported workspace sources must be declared.")
	a.Describe(&args.Sources, "Declared sources: app-relative includes/excludes and workspace-relative additionalPaths. Omitted/empty includes tracks the literal functions directory from the app's convex.json (default convex/; without config, react-scripts apps use src/convex/). Explicit includes overrides that default. Required manifests/config/locks always tracked; env/generated/cache/dependency bytes excluded from public source hashes.")
	a.Describe(&args.Typecheck, "Verified typecheck policy: enable (default) or disable. No silent try/fallback.")
	a.SetDefault(&args.Typecheck, TypecheckMode("enable"))
	a.Describe(&args.Codegen, "Generate bindings only inside the isolated execution copy; default true.")
	a.Describe(&args.AuditMessage, "Optional non-secret single-line deployment audit message, up to 1024 bytes; tracked as release intent.")
	a.Describe(&args.RedeployTrigger, "Optional stable non-secret redeploy label. Changing it deliberately requests another push; do not generate a new value every evaluation.")
	a.Describe(&args.DryRunOnPreview, "Opt-in installed-CLI validation only in genuine preview create/update callbacks with known prerequisites. Default false. No guarantee of execution on no-change previews or full deployment rehearsal.")
	a.SetDefault(&args.DryRunOnPreview, false)
	a.Describe(&args.TimeoutSeconds, "Bounded runtime/process timeout (1–1800 seconds), default 600. A timeout can occur after remote work; never blindly retried.")
	a.SetDefault(&args.TimeoutSeconds, 600)
	a.Describe(&args.AllowDeletingLargeIndexes, "Explicit narrow acknowledgment for deleting large indexes on a real push; does not bypass index-creation/backfill checks or all confirmations.")
	a.Describe(&args.AllowUnstagingSchema, "Explicit acknowledgment for discarding a staged validator. Default false; not blanket confirmation.")
	a.Describe(&args.SourceFingerprint, "Provider-computed non-secret source/config/lock/CLI fingerprint. Check recomputes it; do not set manually. Apply verifies the reviewed snapshot before executing.")
	a.Describe(&args.ReleaseFingerprint, "Provider-computed effective release intent, excluding credentials and preview-only policy. Do not set manually.")
}

func (state *CodeDeploymentState) Annotate(a infer.Annotator) {
	a.Describe(&state.LastAppliedFingerprint, "Last confirmed successful real-push fingerprint. Preview, skipped validation and later remote timestamps never manufacture it.")
	a.Describe(&state.AppliedAt, "Local confirmed-success time in milliseconds, not complete remote-code drift detection.")
	a.Describe(&state.AppliedCLIVersion, "Installed application CLI version used for the last confirmed real push.")
	a.Describe(&state.AttemptedFingerprint, "Release intent whose subprocess started but did not confirm success. Same-intent reconciliation never blindly replays; inspect remote state and change redeployTrigger or sources intentionally.")
	a.Describe(&state.Outcome, "Historical succeeded or uncertain execution evidence. Prior successful metadata is retained when a later subprocess fails.")
	a.Describe(&state.PreviewValidation, "Ephemeral preview result: disabled, skipped or validated. Not a successful real release and not persisted as apply completion evidence.")
}

func (resource *CodeDeployment) WireDependencies(f infer.FieldSelector, _ *CodeDeploymentArgs, state *CodeDeploymentState) {
	f.OutputField(&state.DeployKey).AlwaysSecret()
	f.OutputField(&state.PreviewValidation).AlwaysKnown()
	for _, field := range []any{&state.SourceFingerprint, &state.ReleaseFingerprint, &state.LastAppliedFingerprint, &state.AppliedAt, &state.AppliedCLIVersion, &state.DeploymentURL, &state.ObservedDeploymentType, &state.AttemptedFingerprint, &state.Outcome, &state.PreviewValidation} {
		f.OutputField(field).NeverSecret()
	}
}

func (resource *CodeDeployment) Check(ctx context.Context, request infer.CheckRequest) (infer.CheckResponse[CodeDeploymentArgs], error) {
	args, failures, err := infer.DefaultCheck[CodeDeploymentArgs](ctx, request.NewInputs)
	if err != nil || len(failures) != 0 {
		return infer.CheckResponse[CodeDeploymentArgs]{Inputs: args, Failures: failures}, err
	}
	for _, field := range fingerprintInputFields {
		if request.NewInputs.Get(field).HasSecrets() {
			failures = append(failures, p.CheckFailure{Property: field, Reason: "public source/release fingerprint inputs must not be secret; deployKey is separately secret and excluded"})
		}
	}
	if len(failures) != 0 {
		return infer.CheckResponse[CodeDeploymentArgs]{Inputs: args, Failures: failures}, nil
	}
	if !request.NewInputs.Get("deploymentName").HasComputed() && !request.NewInputs.Get("deployKey").HasComputed() {
		if _, err := ParseDeployCredential(args.DeploymentName, args.DeployKey); err != nil {
			failures = append(failures, p.CheckFailure{Property: "deployKey", Reason: err.Error()})
		}
	}
	sourceKnown := true
	for _, field := range []string{"workingDirectory", "workspaceRoot", "sources"} {
		sourceKnown = sourceKnown && !request.NewInputs.Get(field).HasComputed()
	}
	releaseKnown := sourceKnown
	for _, field := range fingerprintInputFields {
		releaseKnown = releaseKnown && !request.NewInputs.Get(field).HasComputed()
	}
	args.SourceFingerprint, args.ReleaseFingerprint = nil, nil
	if sourceKnown {
		_, snapshot, err := captureArgs(ctx, args)
		if err != nil {
			failures = append(failures, p.CheckFailure{Property: "workingDirectory", Reason: err.Error()})
		} else {
			args.SourceFingerprint = &snapshot.SourceFingerprint
			if releaseKnown {
				args.ReleaseFingerprint = &snapshot.ReleaseFingerprint
			}
		}
	}
	if args.TimeoutSeconds == 0 && request.NewInputs.Get("timeoutSeconds").IsNull() {
		args.TimeoutSeconds = 600
	}
	if !request.NewInputs.Get("timeoutSeconds").HasComputed() && (args.TimeoutSeconds < 1 || args.TimeoutSeconds > 1800) {
		failures = append(failures, p.CheckFailure{Property: "timeoutSeconds", Reason: "timeoutSeconds must be an integer from 1 to 1800"})
	}
	// Framework scalar defaults can normalize a supplied zero to the default.
	// Validate the raw desired value too, so explicit zero is not accepted.
	if timeout := request.NewInputs.Get("timeoutSeconds"); timeout.IsNumber() && (timeout.AsNumber() < 1 || timeout.AsNumber() > 1800 || timeout.AsNumber() != math.Trunc(timeout.AsNumber())) {
		failures = append(failures, p.CheckFailure{Property: "timeoutSeconds", Reason: "timeoutSeconds must be an integer from 1 to 1800"})
	}
	return infer.CheckResponse[CodeDeploymentArgs]{Inputs: args, Failures: failures}, nil
}

func captureArgs(ctx context.Context, args CodeDeploymentArgs) (Workspace, Snapshot, error) {
	if args.WorkspaceRoot != nil && *args.WorkspaceRoot == "" {
		return Workspace{}, Snapshot{}, errors.New("explicit workspaceRoot must not be empty; omit it to use nearest-lockfile discovery")
	}
	workspace, err := ResolveWorkspace(args.WorkingDirectory, optionalString(args.WorkspaceRoot))
	if err != nil {
		return Workspace{}, Snapshot{}, err
	}
	snapshot, err := CaptureContext(ctx, workspace, sourceArgs(args), releaseSettings(args))
	return workspace, snapshot, err
}

func validatePublicHashInputs(raw property.Map) error {
	for _, field := range fingerprintInputFields {
		if raw.Get(field).HasSecrets() {
			return errors.New("tracked source/release settings must not be secret inputs; only the deploy key is separately secret and excluded from public hashing")
		}
	}
	if value := raw.Get("timeoutSeconds"); value.IsNumber() && (value.AsNumber() < 1 || value.AsNumber() > 1800 || value.AsNumber() != math.Trunc(value.AsNumber())) {
		return errors.New("timeoutSeconds must be an integer from 1 to 1800")
	}
	return nil
}

func sourceArgs(args CodeDeploymentArgs) Sources {
	if args.Sources == nil {
		return Sources{}
	}
	return *args.Sources
}
func optionalString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
func releaseSettings(args CodeDeploymentArgs) ReleaseSettings {
	mode := "enable"
	if args.Typecheck != nil {
		mode = string(*args.Typecheck)
	}
	return ReleaseSettings{DeploymentName: args.DeploymentName, Typecheck: mode, Codegen: args.Codegen == nil || *args.Codegen, AuditMessage: optionalString(args.AuditMessage), RedeployTrigger: optionalString(args.RedeployTrigger), AllowDeletingLargeIndexes: args.AllowDeletingLargeIndexes, AllowUnstagingSchema: args.AllowUnstagingSchema}
}

func codeClient(ctx context.Context) (*management.Client, error) {
	runtime := configuration.FromContext(ctx)
	if runtime == nil {
		return nil, errors.New("code deployment requires its explicitly configured management provider")
	}
	return runtime.Client()
}

func codeIdentity(name string) string { return "v1/code-deployment/" + name }
func validateCodeState(id string, state CodeDeploymentState) error {
	if state.LastAppliedFingerprint == nil && state.AttemptedFingerprint == nil {
		return errors.New("CodeDeployment import/static lookup is unsupported: remote metadata cannot reconstruct source/workspace dependencies or successful release evidence")
	}
	if id != codeIdentity(state.DeploymentName) || !validDeploymentName(state.DeploymentName) {
		return errors.New("code release state does not match its target identity")
	}
	return nil
}

var targetExecutions sync.Map

func targetLock(ctx context.Context, name string) (func(), error) {
	gate := make(chan struct{}, 1)
	gate <- struct{}{}
	value, _ := targetExecutions.LoadOrStore(name, gate)
	lock := value.(chan struct{})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-lock:
		return func() { lock <- struct{}{} }, nil
	}
}

func codeInputDiff(old, new CodeDeploymentArgs) map[string]p.PropertyDiff {
	result := map[string]p.PropertyDiff{}
	before, after := reflect.ValueOf(old), reflect.ValueOf(new)
	for index := 0; index < before.NumField(); index++ {
		name := strings.Split(before.Type().Field(index).Tag.Get("pulumi"), ",")[0]
		if !reflect.DeepEqual(before.Field(index).Interface(), after.Field(index).Interface()) {
			kind := p.Update
			if name == "deploymentName" {
				kind = p.UpdateReplace
			}
			result[name] = p.PropertyDiff{Kind: kind, InputDiff: true}
		}
	}
	return result
}

func WithCodeReadInputs(provider p.Provider) p.Provider {
	read := provider.Read
	provider.Read = func(ctx context.Context, request p.ReadRequest) (p.ReadResponse, error) {
		response, err := read(ctx, request)
		if err != nil || request.Urn.Type().String() != "convex:index:CodeDeployment" {
			return response, err
		}
		value := response.Inputs.Get("deployKey")
		if !value.IsNull() {
			response.Inputs = response.Inputs.Set("deployKey", value.WithSecret(true))
		}
		return response, nil
	}
	return provider
}

func previewDiagnostic(ctx context.Context, status, reason string) {
	p.GetLogger(ctx).Info(fmt.Sprintf("CodeDeployment preview validation %s: %s", status, reason))
}
