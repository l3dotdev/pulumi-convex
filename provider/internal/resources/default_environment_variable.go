package resources

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type DefaultEnvironmentVariable struct{}

type DefaultEnvironmentVariableArgs struct {
	ProjectID                  string         `pulumi:"projectId"`
	DeploymentType             DeploymentType `pulumi:"deploymentType"`
	Name                       string         `pulumi:"name"`
	Value                      string         `pulumi:"value" provider:"secret"`
	ApplyToExistingDeployments bool           `pulumi:"applyToExistingDeployments,optional"`
}

type DefaultEnvironmentVariableState struct {
	DefaultEnvironmentVariableArgs
	MetadataComplete bool    `pulumi:"metadataComplete"`
	MutationOutcome  *string `pulumi:"mutationOutcome,optional"`
	PendingValue     *string `pulumi:"pendingValue,optional" provider:"secret"`
}

func (variable *DefaultEnvironmentVariable) Annotate(a infer.Annotator) {
	a.SetToken("index", "DefaultEnvironmentVariable")
	a.Describe(&variable, "One project/deployment-type/name default environment variable. Value changes upsert only this tuple. Defaults affect future deployments, not running deployment variables. Import with v1/default-variable/<project-id>/<type>/<escaped-name>. Identity changes replace; values are always secret.")
}

func (args *DefaultEnvironmentVariableArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.ProjectID, "Owning project ID as a canonical nonnegative decimal int64 string.")
	a.Describe(&args.DeploymentType, "Exactly one deployment type: dev, prod, preview, or custom. Other types remain independently owned.")
	a.Describe(&args.Name, "Exact nonempty variable name. Names are metadata; never put a secret value in this field or in an import ID.")
	a.Describe(&args.Value, "Secret default value. An empty string is a valid value, not deletion. Removing the resource deletes only its project/type/name tuple.")
	a.Describe(&args.ApplyToExistingDeployments, "Explicit opt-in, default false. Mutations asynchronously upsert/delete this variable on existing cloud deployments of this type and may overwrite their values. Enabling the flag submits one rollout even if the default value is unchanged. Success proves submission only, not convergence.")
	a.SetDefault(&args.ApplyToExistingDeployments, false)
}

func (state *DefaultEnvironmentVariableState) Annotate(a infer.Annotator) {
	a.Describe(&state.MetadataComplete, "Whether a complete, unambiguous filtered management read confirmed the tuple. This does not prove running deployments have adopted the default.")
	a.Describe(&state.MutationOutcome, "Unresolved upsert evidence: defaultPending or propagationUncertain. Absent when no pending outcome remains. Matching default metadata never proves an uncertain rollout was submitted.")
	a.Describe(&state.PendingValue, "Secret intended upsert value retained only while an ambiguous mutation needs reconciliation.")
}

func (*DefaultEnvironmentVariable) WireDependencies(f infer.FieldSelector, args *DefaultEnvironmentVariableArgs, state *DefaultEnvironmentVariableState) {
	project, kind, name, value := f.InputField(&args.ProjectID), f.InputField(&args.DeploymentType), f.InputField(&args.Name), f.InputField(&args.Value)
	f.OutputField(&state.ProjectID).DependsOn(project)
	f.OutputField(&state.DeploymentType).DependsOn(kind)
	f.OutputField(&state.Name).DependsOn(name)
	f.OutputField(&state.Value).DependsOn(project, kind, name, value)
	f.OutputField(&state.Value).AlwaysSecret()
	f.OutputField(&state.MetadataComplete).DependsOn(project, kind, name)
	f.OutputField(&state.MetadataComplete).NeverSecret()
	f.OutputField(&state.ApplyToExistingDeployments).DependsOn(f.InputField(&args.ApplyToExistingDeployments))
	f.OutputField(&state.MutationOutcome).DependsOn(project, kind, name)
	f.OutputField(&state.MutationOutcome).NeverSecret()
	f.OutputField(&state.PendingValue).DependsOn(project, kind, name, value)
	f.OutputField(&state.PendingValue).AlwaysSecret()
}

func (*DefaultEnvironmentVariable) Check(ctx context.Context, request infer.CheckRequest) (infer.CheckResponse[DefaultEnvironmentVariableArgs], error) {
	value := request.NewInputs.Get("value")
	if !value.IsNull() && !value.IsComputed() && !value.IsString() {
		return infer.CheckResponse[DefaultEnvironmentVariableArgs]{Failures: []p.CheckFailure{{
			Property: "value", Reason: "must be a string; an empty string is valid",
		}}}, nil
	}
	args, failures, err := infer.DefaultCheck[DefaultEnvironmentVariableArgs](ctx, request.NewInputs)
	if err != nil || len(failures) != 0 {
		return infer.CheckResponse[DefaultEnvironmentVariableArgs]{Inputs: args, Failures: failures}, err
	}
	if !request.NewInputs.Get("projectId").IsComputed() {
		if _, err := identity.ParseInteger(args.ProjectID); err != nil {
			failures = append(failures, p.CheckFailure{Property: "projectId", Reason: err.Error()})
		}
	}
	if !request.NewInputs.Get("deploymentType").IsComputed() && !api.DeploymentType(args.DeploymentType).Valid() {
		failures = append(failures, p.CheckFailure{Property: "deploymentType", Reason: "must be dev, prod, preview, or custom"})
	}
	if !request.NewInputs.Get("name").IsComputed() {
		if err := validateDefaultVariableName(args.Name); err != nil {
			failures = append(failures, p.CheckFailure{Property: "name", Reason: err.Error()})
		}
	}
	return infer.CheckResponse[DefaultEnvironmentVariableArgs]{Inputs: args, Failures: failures}, nil
}

func (*DefaultEnvironmentVariable) Diff(ctx context.Context, request infer.DiffRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]) (infer.DiffResponse, error) {
	diff := map[string]p.PropertyDiff{}
	raw, hasRaw := infer.GetRawRequest[p.DiffRequest](ctx)
	for _, field := range []struct{ name, desired, actual string }{
		{"projectId", request.Inputs.ProjectID, request.State.ProjectID},
		{"deploymentType", string(request.Inputs.DeploymentType), string(request.State.DeploymentType)},
		{"name", request.Inputs.Name, request.State.Name},
	} {
		if field.desired != field.actual || hasRaw && raw.Inputs.Get(field.name).IsComputed() {
			diff[field.name] = p.PropertyDiff{Kind: p.UpdateReplace, InputDiff: true}
		}
	}
	if request.Inputs.Value != request.State.Value || hasRaw && raw.Inputs.Get("value").IsComputed() {
		diff["value"] = p.PropertyDiff{Kind: p.Update, InputDiff: true}
	}
	if request.Inputs.ApplyToExistingDeployments != request.State.ApplyToExistingDeployments ||
		hasRaw && raw.Inputs.Get("applyToExistingDeployments").IsComputed() {
		diff["applyToExistingDeployments"] = p.PropertyDiff{Kind: p.Update, InputDiff: true}
	}
	if !request.State.MetadataComplete {
		diff["metadataComplete"] = p.PropertyDiff{Kind: p.Update, InputDiff: false}
	}
	if request.State.MutationOutcome != nil {
		diff["mutationOutcome"] = p.PropertyDiff{Kind: p.Update, InputDiff: false}
	}
	return infer.DiffResponse{HasChanges: len(diff) != 0, DetailedDiff: diff}, nil
}

func (*DefaultEnvironmentVariable) Create(ctx context.Context, request infer.CreateRequest[DefaultEnvironmentVariableArgs]) (infer.CreateResponse[DefaultEnvironmentVariableState], error) {
	state := DefaultEnvironmentVariableState{DefaultEnvironmentVariableArgs: request.Inputs}
	if request.DryRun {
		return infer.CreateResponse[DefaultEnvironmentVariableState]{Output: state}, nil
	}
	id, projectID, err := defaultVariableIdentity(request.Inputs)
	if err != nil {
		return infer.CreateResponse[DefaultEnvironmentVariableState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.CreateResponse[DefaultEnvironmentVariableState]{}, err
	}
	release, err := client.DefaultVariableTurn(ctx, projectID, api.DeploymentType(request.Inputs.DeploymentType), request.Inputs.Name)
	if err != nil {
		return infer.CreateResponse[DefaultEnvironmentVariableState]{}, err
	}
	defer release()
	if err := writeDefaultVariable(ctx, client, projectID, request.Inputs, nullable.NewNullableWithValue(request.Inputs.Value)); err != nil {
		if uncertainDefaultVariable(err) && !request.Inputs.ApplyToExistingDeployments {
			observed, confirmed, _ := recoverDefaultVariable(ctx, client, projectID, request.Inputs)
			if confirmed {
				return infer.CreateResponse[DefaultEnvironmentVariableState]{ID: id, Output: observed}, nil
			}
		}
		if uncertainDefaultVariable(err) {
			state = pendingDefaultVariable(state, request.Inputs)
			return infer.CreateResponse[DefaultEnvironmentVariableState]{ID: id, Output: state}, partialDefaultVariable(err)
		}
		return infer.CreateResponse[DefaultEnvironmentVariableState]{}, err
	}
	response := infer.CreateResponse[DefaultEnvironmentVariableState]{ID: id, Output: state}
	observed, exists, err := readDefaultVariable(ctx, client, projectID, request.Inputs)
	if err != nil {
		return response, partialDefaultVariable(err)
	}
	if !exists {
		return response, partialDefaultVariable(errors.New("accepted default-variable upsert is not yet visible; reconcile the known tuple"))
	}
	response.Output = observed
	return response, nil
}

func (*DefaultEnvironmentVariable) Read(ctx context.Context, request infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]) (infer.ReadResponse[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState], error) {
	args, projectID, err := decodeDefaultVariableIdentity(request.ID)
	if err != nil {
		return infer.ReadResponse[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{}, err
	}
	// This is local intent, never a setting inferred from a remote value.
	args.ApplyToExistingDeployments = request.Inputs.ApplyToExistingDeployments
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.ReadResponse[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{}, err
	}
	state, exists, err := readDefaultVariable(ctx, client, projectID, args)
	if isMissing(err) {
		return infer.ReadResponse[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{}, nil
	}
	if err != nil {
		return infer.ReadResponse[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{}, err
	}
	if !exists {
		if request.State.MutationOutcome == nil {
			return infer.ReadResponse[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{}, nil
		}
		// Absence in an existing project is not evidence that a pending write
		// never committed. Keep the checkpointed intent for explicit recovery.
		state = request.State
		state.ProjectID, state.DeploymentType, state.Name = args.ProjectID, args.DeploymentType, args.Name
		state.ApplyToExistingDeployments, state.MetadataComplete = args.ApplyToExistingDeployments, false
	} else {
		state = carryDefaultRecovery(state, request.State)
	}
	return infer.ReadResponse[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: request.ID, Inputs: state.DefaultEnvironmentVariableArgs, State: state}, nil
}

func (*DefaultEnvironmentVariable) Update(ctx context.Context, request infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]) (infer.UpdateResponse[DefaultEnvironmentVariableState], error) {
	if request.DryRun {
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{Output: DefaultEnvironmentVariableState{DefaultEnvironmentVariableArgs: request.Inputs}}, nil
	}
	id, projectID, err := defaultVariableIdentity(request.Inputs)
	if err != nil {
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{}, err
	}
	if id != request.ID {
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{}, errors.New("default-variable identity changes require replacement")
	}
	if request.State.MutationOutcome != nil && *request.State.MutationOutcome == propagationUncertain &&
		request.Inputs.ApplyToExistingDeployments {
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{Output: request.State}, partialDefaultVariable(errors.New(
			"propagation submission remains uncertain; set applyToExistingDeployments to false and apply to relinquish unresolved rollout intent. An earlier rollout may still run. After that checkpoint is saved, an explicit false-to-true change can submit a new rollout",
		))
	}
	propagationActivated := request.Inputs.ApplyToExistingDeployments && !request.State.ApplyToExistingDeployments
	if request.State.MutationOutcome == nil && request.State.MetadataComplete && request.State.Value == request.Inputs.Value && !propagationActivated {
		output := request.State
		output.ApplyToExistingDeployments = request.Inputs.ApplyToExistingDeployments
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{Output: output}, nil
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{}, err
	}
	release, err := client.DefaultVariableTurn(ctx, projectID, api.DeploymentType(request.Inputs.DeploymentType), request.Inputs.Name)
	if err != nil {
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{Output: request.State}, err
	}
	defer release()
	state, exists, err := readDefaultVariable(ctx, client, projectID, request.Inputs)
	if err != nil {
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{Output: request.State}, err
	}
	if exists && state.Value == request.Inputs.Value && !propagationActivated {
		// For propagationUncertain with explicit policy=false this is the
		// acknowledgement transition: clear local intent, never cancel/reissue
		// an unobservable earlier rollout.
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{Output: state}, nil
	}
	if err := writeDefaultVariable(ctx, client, projectID, request.Inputs, nullable.NewNullableWithValue(request.Inputs.Value)); err != nil {
		if uncertainDefaultVariable(err) && !request.Inputs.ApplyToExistingDeployments {
			observed, confirmed, _ := recoverDefaultVariable(ctx, client, projectID, request.Inputs)
			if confirmed {
				return infer.UpdateResponse[DefaultEnvironmentVariableState]{Output: observed}, nil
			}
		}
		output := request.State
		output.MetadataComplete = false
		if uncertainDefaultVariable(err) {
			output = pendingDefaultVariable(output, request.Inputs)
		}
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{Output: output}, partialDefaultVariable(err)
	}
	output := DefaultEnvironmentVariableState{DefaultEnvironmentVariableArgs: request.Inputs}
	observed, exists, err := readDefaultVariable(ctx, client, projectID, request.Inputs)
	if err != nil {
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{Output: output}, partialDefaultVariable(err)
	}
	if !exists {
		return infer.UpdateResponse[DefaultEnvironmentVariableState]{Output: output}, partialDefaultVariable(errors.New("updated default-variable tuple is not yet visible"))
	}
	return infer.UpdateResponse[DefaultEnvironmentVariableState]{Output: observed}, nil
}

func (*DefaultEnvironmentVariable) Delete(ctx context.Context, request infer.DeleteRequest[DefaultEnvironmentVariableState]) (infer.DeleteResponse, error) {
	args, projectID, err := decodeDefaultVariableIdentity(request.ID)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	args.ApplyToExistingDeployments = request.State.ApplyToExistingDeployments
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	release, err := client.DefaultVariableTurn(ctx, projectID, api.DeploymentType(args.DeploymentType), args.Name)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	defer release()
	_, exists, err := readDefaultVariable(ctx, client, projectID, args)
	if isMissing(err) || err == nil && !exists && !args.ApplyToExistingDeployments {
		return infer.DeleteResponse{}, nil
	}
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	err = writeDefaultVariable(ctx, client, projectID, args, nullable.NewNullNullable[string]())
	if isMissing(err) {
		err = nil
	}
	return infer.DeleteResponse{}, err
}

func validateDefaultVariableName(name string) error {
	if name == "" || len(name) > 4096 || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return errors.New("name must be nonempty UTF-8 metadata without control characters and at most 4096 bytes")
	}
	return nil
}

func defaultVariableIdentity(args DefaultEnvironmentVariableArgs) (string, int64, error) {
	projectID, err := identity.ParseInteger(args.ProjectID)
	if err != nil {
		return "", 0, err
	}
	if !api.DeploymentType(args.DeploymentType).Valid() {
		return "", 0, errors.New("deployment type must be dev, prod, preview, or custom")
	}
	if err := validateDefaultVariableName(args.Name); err != nil {
		return "", 0, err
	}
	id, err := identity.Encode(identity.DefaultEnvironmentVariable, args.ProjectID, string(args.DeploymentType), args.Name)
	return id, projectID, err
}

func decodeDefaultVariableIdentity(id string) (DefaultEnvironmentVariableArgs, int64, error) {
	parts, err := identity.Decode(identity.DefaultEnvironmentVariable, id)
	if err != nil {
		return DefaultEnvironmentVariableArgs{}, 0, err
	}
	args := DefaultEnvironmentVariableArgs{ProjectID: parts[0], DeploymentType: DeploymentType(parts[1]), Name: parts[2]}
	_, projectID, err := defaultVariableIdentity(args)
	return args, projectID, err
}

func readDefaultVariable(ctx context.Context, client *management.Client, projectID int64, args DefaultEnvironmentVariableArgs) (DefaultEnvironmentVariableState, bool, error) {
	kind := api.DeploymentType(args.DeploymentType)
	response, err := management.Call[api.PaginatedDefaultEnvironmentVariablesResponse](ctx, client, "GET /projects/{project_id}/list_default_environment_variables",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.ListDefaultEnvironmentVariables(ctx, projectID, &api.ListDefaultEnvironmentVariablesParams{Name: &args.Name, DeploymentType: &kind})
		})
	if err != nil {
		return DefaultEnvironmentVariableState{}, false, err
	}
	// The pinned operation has no continuation request controls. The official
	// dashboard also rejects hasMore here; never invent a cursor or trust a
	// partial value/absence. See api/evidence/default-variable-pagination.md.
	if response.Pagination.HasMore {
		return DefaultEnvironmentVariableState{}, false, errors.New("unexpected incomplete pagination for default variables; no verified continuation request is available")
	}
	state := DefaultEnvironmentVariableState{DefaultEnvironmentVariableArgs: args, MetadataComplete: true}
	found := false
	for _, variable := range response.Items {
		if variable.Name == args.Name && slices.Contains(variable.DeploymentTypes, kind) {
			if found {
				return DefaultEnvironmentVariableState{}, false, errors.New("ambiguous duplicate default-variable tuple; refusing to guess its value or deletion selector")
			}
			state.Value, found = variable.Value, true
		}
	}
	return state, found, nil
}

func writeDefaultVariable(ctx context.Context, client *management.Client, projectID int64, args DefaultEnvironmentVariableArgs, value nullable.Nullable[string]) error {
	propagate := args.ApplyToExistingDeployments
	change := api.DefaultEnvironmentVariableChangeArgs{
		Name: args.Name, DeploymentType: api.DeploymentType(args.DeploymentType), Value: value, ApplyToExistingDeployments: &propagate,
	}
	return client.UpdateDefaultVariable(ctx, projectID, change)
}

func partialDefaultVariable(err error) error {
	return infer.ResourceInitFailedError{Reasons: []string{err.Error(), "Known default-variable tuple retained; reconcile metadata before explicitly retrying. No mutation was replayed automatically."}}
}
