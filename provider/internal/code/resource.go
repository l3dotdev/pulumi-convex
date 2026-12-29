package code

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/management"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
)

func (resource *CodeDeployment) Diff(ctx context.Context, request infer.DiffRequest[CodeDeploymentArgs, CodeDeploymentState]) (infer.DiffResponse, error) {
	if err := validateCodeState(request.ID, request.State); err != nil {
		return infer.DiffResponse{}, err
	}
	diffs := codeInputDiff(request.State.CodeDeploymentArgs, request.Inputs)
	if raw, ok := infer.GetRawRequest[p.DiffRequest](ctx); ok {
		for name := range raw.Inputs.All() {
			if raw.Inputs.Get(name).HasComputed() && !raw.Inputs.Get(name).Equals(raw.State.Get(name)) {
				kind := p.Update
				if name == "deploymentName" {
					kind = p.UpdateReplace
				}
				diffs[name] = p.PropertyDiff{Kind: kind, InputDiff: true}
			}
		}
	}
	if len(diffs) == 0 && request.State.AttemptedFingerprint != nil {
		diffs["outcome"] = p.PropertyDiff{Kind: p.Update, InputDiff: false}
	}
	return infer.DiffResponse{HasChanges: len(diffs) > 0, DetailedDiff: diffs}, nil
}

func (resource *CodeDeployment) Create(ctx context.Context, request infer.CreateRequest[CodeDeploymentArgs]) (infer.CreateResponse[CodeDeploymentState], error) {
	state := CodeDeploymentState{CodeDeploymentArgs: request.Inputs}
	if raw, ok := infer.GetRawRequest[p.CreateRequest](ctx); ok {
		if err := validatePublicHashInputs(raw.Properties); err != nil {
			return infer.CreateResponse[CodeDeploymentState]{}, err
		}
	}
	if request.DryRun {
		unknown := false
		policyUnknown := false
		if raw, ok := infer.GetRawRequest[p.CreateRequest](ctx); ok {
			unknown = raw.Properties.HasComputed()
			policyUnknown = raw.Properties.Get("dryRunOnPreview").HasComputed()
		}
		preview, err := resource.preview(ctx, request.Inputs, state, unknown, policyUnknown)
		return infer.CreateResponse[CodeDeploymentState]{Output: preview}, err
	}
	if raw, ok := infer.GetRawRequest[p.CreateRequest](ctx); ok && raw.Properties.HasComputed() {
		return infer.CreateResponse[CodeDeploymentState]{}, errors.New("code execution requires known desired inputs; no old-state key/source substitution")
	}
	output, started, err := resource.execute(ctx, request.Inputs, state, false)
	if err != nil && !started {
		return infer.CreateResponse[CodeDeploymentState]{}, err
	}
	response := infer.CreateResponse[CodeDeploymentState]{ID: codeIdentity(request.Inputs.DeploymentName), Output: output}
	if err != nil {
		return response, codeInitFailure(output)
	}
	return response, nil
}

func (resource *CodeDeployment) Update(ctx context.Context, request infer.UpdateRequest[CodeDeploymentArgs, CodeDeploymentState]) (infer.UpdateResponse[CodeDeploymentState], error) {
	if err := validateCodeState(request.ID, request.State); err != nil {
		return infer.UpdateResponse[CodeDeploymentState]{}, err
	}
	if raw, ok := infer.GetRawRequest[p.UpdateRequest](ctx); ok {
		if err := validatePublicHashInputs(raw.Inputs); err != nil {
			return infer.UpdateResponse[CodeDeploymentState]{}, err
		}
	}
	if request.DryRun {
		unknown := false
		policyUnknown := false
		if raw, ok := infer.GetRawRequest[p.UpdateRequest](ctx); ok {
			unknown = raw.Inputs.HasComputed()
			policyUnknown = raw.Inputs.Get("dryRunOnPreview").HasComputed()
		}
		state, err := resource.preview(ctx, request.Inputs, request.State, unknown, policyUnknown)
		return infer.UpdateResponse[CodeDeploymentState]{Output: state}, err
	}
	if request.Inputs.DeploymentName != request.State.DeploymentName {
		return infer.UpdateResponse[CodeDeploymentState]{}, errors.New("code deployment target changes require replacement, never an in-place retarget")
	}
	if raw, ok := infer.GetRawRequest[p.UpdateRequest](ctx); ok && raw.Inputs.HasComputed() {
		return infer.UpdateResponse[CodeDeploymentState]{}, errors.New("code update requires known desired inputs; stale authentication/source values are not executable")
	}
	if _, err := ParseDeployCredential(request.Inputs.DeploymentName, request.Inputs.DeployKey); err != nil {
		return infer.UpdateResponse[CodeDeploymentState]{}, err
	}
	if request.Inputs.ReleaseFingerprint == nil {
		return infer.UpdateResponse[CodeDeploymentState]{}, errors.New("code update requires a reviewed release fingerprint; run planning again")
	}
	if request.State.AttemptedFingerprint != nil && *request.State.AttemptedFingerprint == *request.Inputs.ReleaseFingerprint {
		return infer.UpdateResponse[CodeDeploymentState]{Output: request.State}, codeInitFailure(request.State)
	}
	if request.State.AttemptedFingerprint == nil && request.State.LastAppliedFingerprint != nil && *request.State.LastAppliedFingerprint == *request.Inputs.ReleaseFingerprint {
		// Authentication/preview/timeout policy updates do not re-push code.
		state := request.State
		state.CodeDeploymentArgs, state.PreviewValidation = request.Inputs, nil
		return infer.UpdateResponse[CodeDeploymentState]{Output: state}, nil
	}
	output, started, err := resource.execute(ctx, request.Inputs, request.State, false)
	if err != nil && !started {
		return infer.UpdateResponse[CodeDeploymentState]{Output: request.State}, err
	}
	response := infer.UpdateResponse[CodeDeploymentState]{Output: output}
	if err != nil {
		return response, codeInitFailure(output)
	}
	return response, nil
}

func (resource *CodeDeployment) Read(ctx context.Context, request infer.ReadRequest[CodeDeploymentArgs, CodeDeploymentState]) (infer.ReadResponse[CodeDeploymentArgs, CodeDeploymentState], error) {
	if err := validateCodeState(request.ID, request.State); err != nil {
		return infer.ReadResponse[CodeDeploymentArgs, CodeDeploymentState]{}, err
	}
	client, err := codeClient(ctx)
	if err != nil {
		return infer.ReadResponse[CodeDeploymentArgs, CodeDeploymentState]{}, err
	}
	_, err = readCloudTarget(ctx, client, request.State.DeploymentName, "")
	var failure *management.Failure
	if errors.As(err, &failure) && failure.Kind == management.Missing {
		return infer.ReadResponse[CodeDeploymentArgs, CodeDeploymentState]{}, nil
	}
	if err != nil {
		return infer.ReadResponse[CodeDeploymentArgs, CodeDeploymentState]{}, err
	}
	// Refresh checks target existence only. No local file/runtime inspection,
	// deploy key reuse, timestamp inference, bundling or subprocess execution.
	return infer.ReadResponse[CodeDeploymentArgs, CodeDeploymentState]{ID: request.ID, Inputs: request.State.CodeDeploymentArgs, State: request.State}, nil
}

func (*CodeDeployment) Delete(context.Context, infer.DeleteRequest[CodeDeploymentState]) (infer.DeleteResponse, error) {
	return infer.DeleteResponse{}, nil
}

func (resource *CodeDeployment) preview(ctx context.Context, args CodeDeploymentArgs, prior CodeDeploymentState, unknown, policyUnknown bool) (CodeDeploymentState, error) {
	state := prior
	state.CodeDeploymentArgs = args
	if policyUnknown {
		state.PreviewValidation = new("skipped")
		previewDiagnostic(ctx, "skipped", "desired preview-validation policy is unresolved; no old policy or authentication was used")
		return state, nil
	}
	if !args.DryRunOnPreview {
		state.PreviewValidation = new("disabled")
		previewDiagnostic(ctx, "disabled", "dryRunOnPreview is false; no CLI validation was launched")
		return state, nil
	}
	if unknown {
		state.PreviewValidation = new("skipped")
		previewDiagnostic(ctx, "skipped", "desired source/target/key/runtime policy prerequisites are unresolved; no old values were used")
		return state, nil
	}
	output, _, err := resource.execute(ctx, args, state, true)
	if err != nil {
		return state, err
	}
	output.PreviewValidation = new("validated")
	previewDiagnostic(ctx, "validated", "installed CLI dry-run completed; this is not real release evidence or a full deployment rehearsal")
	return output, nil
}

func (resource *CodeDeployment) execute(ctx context.Context, args CodeDeploymentArgs, prior CodeDeploymentState, preview bool) (state CodeDeploymentState, started bool, err error) {
	state = prior
	if args.TimeoutSeconds == 0 {
		args.TimeoutSeconds = 600
	}
	if args.TimeoutSeconds < 1 || args.TimeoutSeconds > 1800 {
		return state, false, errors.New("timeoutSeconds must be from 1 to 1800")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(args.TimeoutSeconds)*time.Second)
	defer cancel()
	if args.ReleaseFingerprint == nil || args.SourceFingerprint == nil {
		return state, false, errors.New("code execution requires provider-computed source/release fingerprints from a reviewed plan")
	}
	credential, err := ParseDeployCredential(args.DeploymentName, args.DeployKey)
	if err != nil {
		return state, false, err
	}
	workspace, snapshot, err := captureArgs(ctx, args)
	if err != nil {
		return state, false, err
	}
	if snapshot.ReleaseFingerprint != *args.ReleaseFingerprint || snapshot.SourceFingerprint != *args.SourceFingerprint {
		return state, false, errors.New("source/effective release inputs changed after planning; replan before execution")
	}
	unlock, err := targetLock(ctx, args.DeploymentName)
	if err != nil {
		return state, false, err
	}
	defer unlock()
	client, err := codeClient(ctx)
	if err != nil {
		return state, false, err
	}
	target, err := VerifyCloudTarget(ctx, client, credential)
	if err != nil {
		return state, false, err
	}
	stage, err := StageContext(ctx, workspace, sourceArgs(args), releaseSettings(args), *args.ReleaseFingerprint, "")
	if err != nil {
		return state, false, err
	}
	defer func() {
		if closeErr := stage.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	probeWorkspace := workspace
	probeWorkspace.Application = stage.Application
	runtime, err := ProbeRuntime(ctx, resource.node, probeWorkspace, resource.runner)
	if err != nil {
		return state, false, err
	}
	environment, err := ChildEnvironment(stage, runtime, os.Getenv)
	if err != nil {
		return state, false, err
	}
	confirmed := false
	err = stage.WithCredential(credential.value, func(file string) error {
		command, err := BuildCommand(workspace, stage, runtime, releaseSettings(args), ExecutionPolicy{
			DryRun: preview,
		}, file, environment)
		if err != nil {
			return err
		}
		command.SecretValues = []string{credential.value}
		result, runErr := resource.runner.Run(ctx, command)
		started = true
		var execution *ExecutionError
		if errors.As(runErr, &execution) {
			started = execution.Started
		}
		// Injection seams are not trusted with redaction: sanitize again before
		// any public diagnostics, even when a controlled fixture runner is used.
		for _, text := range []string{result.Stdout, result.Stderr} {
			capture := new(boundedCapture)
			_, _ = capture.Write([]byte(text))
			safe := capture.safe(command.SecretValues)
			if safe != "" {
				if runErr != nil {
					p.GetLogger(ctx).Warning(safe)
				} else {
					p.GetLogger(ctx).Debug(safe)
				}
			}
		}
		if runErr != nil {
			return errors.New("installed Convex CLI did not confirm successful execution; inspect redacted diagnostics before requesting another push")
		}
		confirmed = true
		return nil
	})
	if preview {
		return state, started, err
	}
	if started {
		state.CodeDeploymentArgs = args
		state.DeploymentURL, state.ObservedDeploymentType = &target.URL, &target.DeploymentType
		if confirmed {
			state.LastAppliedFingerprint = args.ReleaseFingerprint
			state.AppliedAt = new(float64(time.Now().UnixMilli()))
			state.AppliedCLIVersion = &workspace.CLIVersion
			state.AttemptedFingerprint, state.PreviewValidation = nil, nil
			state.Outcome = new("succeeded")
		} else {
			state.AttemptedFingerprint = args.ReleaseFingerprint
			state.Outcome = new("uncertain")
			state.PreviewValidation = nil
		}
	}
	return state, started, err
}

func codeInitFailure(state CodeDeploymentState) error {
	reason := "Code execution outcome is uncertain; prior successful fingerprint is retained. No blind replay occurred. Inspect remote state and intentionally change redeployTrigger or source intent to execute again; refresh cannot prove rollback."
	if state.Outcome != nil && *state.Outcome == "succeeded" {
		reason = "Code push was confirmed, but isolated execution cleanup failed; successful release evidence is retained. Inspect private temporary files before continuing."
	}
	return infer.ResourceInitFailedError{Reasons: []string{reason}}
}
