package resources

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type DeploymentType string

const (
	Development DeploymentType = "dev"
	Production  DeploymentType = "prod"
	Preview     DeploymentType = "preview"
	Custom      DeploymentType = "custom"
)

func (DeploymentType) Values() []infer.EnumValue[DeploymentType] {
	return []infer.EnumValue[DeploymentType]{
		{Name: "Development", Value: Development}, {Name: "Production", Value: Production},
		{Name: "Preview", Value: Preview}, {Name: "Custom", Value: Custom},
	}
}

type Deployment struct{}

type DeploymentArgs struct {
	AllowProjectTransfer      bool                  `pulumi:"allowProjectTransfer,optional"`
	ProjectID                 string                `pulumi:"projectId"`
	DeploymentType            DeploymentType        `pulumi:"deploymentType"`
	Region                    *string               `pulumi:"region,optional"`
	Class                     *string               `pulumi:"class,optional"`
	Reference                 *string               `pulumi:"reference,optional"`
	IsDefault                 *bool                 `pulumi:"isDefault,optional"`
	DashboardEditConfirmation *BooleanSetting       `pulumi:"dashboardEditConfirmation,optional"`
	SendLogsToClient          *BooleanSetting       `pulumi:"sendLogsToClient,optional"`
	Expiration                *DeploymentExpiration `pulumi:"expiration,optional"`
}

type DeploymentState struct {
	AllowProjectTransfer              bool                  `pulumi:"allowProjectTransfer,optional"`
	ProjectID                         string                `pulumi:"projectId"`
	DeploymentType                    DeploymentType        `pulumi:"deploymentType"`
	Region                            *string               `pulumi:"region,optional"`
	Class                             *string               `pulumi:"class,optional"`
	Reference                         *string               `pulumi:"reference,optional"`
	IsDefault                         *bool                 `pulumi:"isDefault,optional"`
	Name                              string                `pulumi:"name"`
	Kind                              string                `pulumi:"kind"`
	DeploymentID                      *string               `pulumi:"deploymentId,optional"`
	DeploymentURL                     *string               `pulumi:"deploymentUrl,optional"`
	CreateTime                        *float64              `pulumi:"createTime,optional"`
	MetadataComplete                  bool                  `pulumi:"metadataComplete"`
	LastDeployTime                    *float64              `pulumi:"lastDeployTime,optional"`
	ExpiresAt                         *float64              `pulumi:"expiresAt,optional"`
	CreatorID                         *string               `pulumi:"creatorId,optional"`
	PreviewIdentifier                 *string               `pulumi:"previewIdentifier,optional"`
	DashboardEditConfirmationOverride *bool                 `pulumi:"dashboardEditConfirmationOverride,optional"`
	SendLogsToClientOverride          *bool                 `pulumi:"sendLogsToClientOverride,optional"`
	DashboardEditConfirmation         *BooleanSetting       `pulumi:"dashboardEditConfirmation,optional"`
	SendLogsToClient                  *BooleanSetting       `pulumi:"sendLogsToClient,optional"`
	Expiration                        *DeploymentExpiration `pulumi:"expiration,optional"`
}

func (deployment *Deployment) Annotate(a infer.Annotator) {
	a.SetToken("index", "Deployment")
	a.Describe(&deployment, "A separately owned Convex cloud deployment. Local deployment records are discovery-only. Import by server-generated cloud deployment name. Deletion removes the backend and its data; code-release receipts do not own this lifecycle.")
}

func (args *DeploymentArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.AllowProjectTransfer, "Explicit consent for an in-place projectId transfer within the same team. Defaults to false; never authorizes a cross-team move or backend replacement.")
	a.Describe(&args.ProjectID, "Owning project ID as a canonical decimal string. No implicit project is created.")
	a.Describe(&args.DeploymentType, "Cloud deployment type: dev, prod, preview, or custom.")
	a.Describe(&args.Region, "Optional hosting region (for example aws-eu-west-1). Omission uses the team's API default. Region changes require replacement.")
	a.Describe(&args.Class, "Optional deployment class. Omission uses the team's default at creation and leaves existing class unmanaged.")
	a.Describe(&args.Reference, "Optional project-unique deployment reference. Omission preserves API-generated reference behavior.")
	a.Describe(&args.IsDefault, "Optional default status for dev/prod only. Without a reference, the API defaults dev/prod creation to a default deployment.")
	a.Describe(&args.DashboardEditConfirmation, "Optional managed override: enabled, disabled, or default (explicit API null reset). Omission preserves the remote setting.")
	a.Describe(&args.SendLogsToClient, "Optional managed override: enabled, disabled, or default (explicit API null reset). Omission preserves the remote setting.")
	a.Describe(&args.Expiration, "Optional managed expiration: at with a timestamp, or never to explicitly clear it. Omission preserves expiration, including the API preview default.")
}

func (state *DeploymentState) Annotate(a infer.Annotator) {
	a.Describe(&state.Name, "Authoritative server-generated deployment name; also the Pulumi resource ID.")
	a.Describe(&state.Kind, "Always cloud for a managed Deployment. Local records cannot be adopted.")
	a.Describe(&state.DeploymentID, "Numeric API metadata ID as a decimal string; not the Pulumi import ID.")
	a.Describe(&state.DeploymentURL, "Exact API-returned backend URL, including its regional hostname. Never constructed from the deployment name.")
	a.Describe(&state.CreateTime, "Authoritative creation timestamp in milliseconds.")
	a.Describe(&state.MetadataComplete, "Whether the available management metadata was fully validated. This is not deployed-code, health, or readiness evidence.")
	a.Describe(&state.LastDeployTime, "Optional advisory last-deploy timestamp; not proof of matching source code.")
	a.Describe(&state.ExpiresAt, "Authoritative expiration timestamp when set.")
	a.Describe(&state.CreatorID, "Creating member's metadata ID when available.")
	a.Describe(&state.PreviewIdentifier, "Preview identifier returned by the API when present.")
	a.Describe(&state.DashboardEditConfirmationOverride, "Explicit remote confirmation override; absent when the deployment-type default is used.")
	a.Describe(&state.SendLogsToClientOverride, "Explicit remote logging override; absent when the deployment-type default is used.")
}

func (*Deployment) WireDependencies(f infer.FieldSelector, args *DeploymentArgs, state *DeploymentState) {
	f.OutputField(&state.AllowProjectTransfer).DependsOn(f.InputField(&args.AllowProjectTransfer))
	project, kind, region := f.InputField(&args.ProjectID), f.InputField(&args.DeploymentType), f.InputField(&args.Region)
	class, reference, isDefault := f.InputField(&args.Class), f.InputField(&args.Reference), f.InputField(&args.IsDefault)
	f.OutputField(&state.ProjectID).DependsOn(project)
	f.OutputField(&state.DeploymentType).DependsOn(kind)
	f.OutputField(&state.Region).DependsOn(project, region)
	f.OutputField(&state.Class).DependsOn(project, class)
	f.OutputField(&state.Reference).DependsOn(project, kind, reference)
	f.OutputField(&state.IsDefault).DependsOn(project, kind, reference, isDefault)
	f.OutputField(&state.Name).DependsOn(project, kind)
	f.OutputField(&state.DeploymentID).DependsOn(project, kind)
	f.OutputField(&state.DeploymentID).NeverSecret()
	f.OutputField(&state.DeploymentURL).DependsOn(project, kind, region)
	f.OutputField(&state.CreateTime).DependsOn(project, kind)
	f.OutputField(&state.MetadataComplete).DependsOn(project, kind)
	f.OutputField(&state.LastDeployTime).DependsOn(project)
	f.OutputField(&state.ExpiresAt).DependsOn(project, kind, f.InputField(&args.Expiration))
	f.OutputField(&state.CreatorID).DependsOn(project)
	f.OutputField(&state.PreviewIdentifier).DependsOn(project, kind, reference)
	f.OutputField(&state.DashboardEditConfirmationOverride).DependsOn(project, kind, f.InputField(&args.DashboardEditConfirmation))
	f.OutputField(&state.SendLogsToClientOverride).DependsOn(project, kind, f.InputField(&args.SendLogsToClient))
	f.OutputField(&state.DashboardEditConfirmation).DependsOn(project, kind, f.InputField(&args.DashboardEditConfirmation))
	f.OutputField(&state.SendLogsToClient).DependsOn(project, kind, f.InputField(&args.SendLogsToClient))
	f.OutputField(&state.Expiration).DependsOn(project, kind, f.InputField(&args.Expiration))
	f.OutputField(&state.Kind).AlwaysKnown()
	f.OutputField(&state.Kind).NeverSecret()
}

func (*Deployment) Check(ctx context.Context, request infer.CheckRequest) (infer.CheckResponse[DeploymentArgs], error) {
	args, failures, err := infer.DefaultCheck[DeploymentArgs](ctx, request.NewInputs)
	if err != nil || len(failures) != 0 {
		return infer.CheckResponse[DeploymentArgs]{Inputs: args, Failures: failures}, err
	}
	if !request.NewInputs.Get("projectId").IsComputed() {
		if _, err := identity.ParseInteger(args.ProjectID); err != nil {
			failures = append(failures, p.CheckFailure{Property: "projectId", Reason: err.Error()})
		}
	}
	oldProject, newProject := request.OldInputs.Get("projectId"), request.NewInputs.Get("projectId")
	consent := request.NewInputs.Get("allowProjectTransfer")
	if !oldProject.IsNull() && !oldProject.IsComputed() && !newProject.IsComputed() &&
		oldProject.AsString() != args.ProjectID && !consent.IsComputed() && !args.AllowProjectTransfer {
		failures = append(failures, p.CheckFailure{Property: "allowProjectTransfer", Reason: "changing projectId requires explicit transfer consent; no replacement fallback is attempted"})
	}
	if !request.NewInputs.Get("deploymentType").IsComputed() && !api.DeploymentType(args.DeploymentType).Valid() {
		failures = append(failures, p.CheckFailure{Property: "deploymentType", Reason: "must be dev, prod, preview, or custom"})
	}
	for _, field := range []struct {
		name  string
		value *string
	}{
		{"region", args.Region}, {"class", args.Class}, {"reference", args.Reference},
	} {
		if !request.NewInputs.Get(field.name).IsComputed() && field.value != nil && strings.TrimSpace(*field.value) == "" {
			failures = append(failures, p.CheckFailure{Property: field.name, Reason: "must be nonempty when specified"})
		}
	}
	if !request.NewInputs.Get("region").IsComputed() && args.Region != nil && !api.RegionName(*args.Region).Valid() {
		failures = append(failures, p.CheckFailure{Property: "region", Reason: "must be a region in the pinned Management API"})
	}
	if !request.NewInputs.Get("reference").IsComputed() && args.Reference != nil {
		if err := validateReference(*args.Reference); err != nil {
			failures = append(failures, p.CheckFailure{Property: "reference", Reason: err.Error()})
		}
	}
	if !request.NewInputs.Get("deploymentType").IsComputed() && !request.NewInputs.Get("isDefault").IsComputed() &&
		args.IsDefault != nil && args.DeploymentType != Development && args.DeploymentType != Production {
		creating := request.OldInputs.Get("projectId").IsNull()
		if creating || *args.IsDefault {
			failures = append(failures, p.CheckFailure{Property: "isDefault", Reason: "creation only accepts isDefault for dev/prod; preview/custom updates may set false only"})
		}
	}
	for _, field := range []struct {
		name string
		mode *BooleanSetting
	}{
		{"dashboardEditConfirmation", args.DashboardEditConfirmation}, {"sendLogsToClient", args.SendLogsToClient},
	} {
		if !request.NewInputs.Get(field.name).IsComputed() && field.mode != nil && !validBooleanSetting(*field.mode) {
			failures = append(failures, p.CheckFailure{Property: field.name, Reason: "must be default, enabled, or disabled"})
		}
	}
	expiration := request.NewInputs.Get("expiration")
	if !expiration.IsNull() && !expiration.IsComputed() && !expiration.AsMap().Get("mode").IsComputed() {
		// A known never mode conflicts with any specified timestamp even if the
		// timestamp is unknown. For at, defer only validation of an unknown at.
		if args.Expiration.Mode != ExpirationAt || !expiration.AsMap().Get("at").IsComputed() {
			if err := validateExpiration(args.Expiration); err != nil {
				failures = append(failures, p.CheckFailure{Property: "expiration", Reason: err.Error()})
			}
		}
	}
	return infer.CheckResponse[DeploymentArgs]{Inputs: args, Failures: failures}, nil
}

func (*Deployment) Create(ctx context.Context, request infer.CreateRequest[DeploymentArgs]) (infer.CreateResponse[DeploymentState], error) {
	if request.DryRun {
		return infer.CreateResponse[DeploymentState]{Output: plannedDeploymentState(request.Inputs, DeploymentState{
			ProjectID: request.Inputs.ProjectID, DeploymentType: request.Inputs.DeploymentType, Kind: "cloud",
			Region: new(string), Class: new(string), Reference: new(string), IsDefault: new(bool),
			DeploymentID: new(string), DeploymentURL: new(string), CreateTime: new(float64),
			DashboardEditConfirmation: new(BooleanSetting), SendLogsToClient: new(BooleanSetting),
			Expiration: &DeploymentExpiration{Mode: "", At: new(float64)}, ExpiresAt: new(float64),
			DashboardEditConfirmationOverride: new(bool), SendLogsToClientOverride: new(bool),
		})}, nil
	}
	projectID, err := identity.ParseInteger(request.Inputs.ProjectID)
	if err != nil {
		return infer.CreateResponse[DeploymentState]{}, err
	}
	if !api.CreateDeploymentType(request.Inputs.DeploymentType).Valid() {
		return infer.CreateResponse[DeploymentState]{}, errors.New("deployment type must be dev, prod, preview, or custom")
	}
	if err := validateDeploymentSettings(request.Inputs); err != nil {
		return infer.CreateResponse[DeploymentState]{}, err
	}
	if request.Inputs.IsDefault != nil && request.Inputs.DeploymentType != Development && request.Inputs.DeploymentType != Production {
		return infer.CreateResponse[DeploymentState]{}, errors.New("isDefault can only be specified for dev/prod creation")
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.CreateResponse[DeploymentState]{}, err
	}
	if err := checkDeploymentUniqueness(ctx, client, projectID, request.Inputs, ""); err != nil {
		return infer.CreateResponse[DeploymentState]{}, err
	}
	body := api.PlatformCreateDeploymentArgs{Type: api.CreateDeploymentType(request.Inputs.DeploymentType)}
	body.ExpiresAt = expirationOverride(request.Inputs.Expiration)
	if request.Inputs.Region != nil {
		body.Region = nullable.NewNullableWithValue(api.RegionName(*request.Inputs.Region))
	}
	if request.Inputs.Class != nil {
		body.Class = nullable.NewNullableWithValue(*request.Inputs.Class)
	}
	if request.Inputs.Reference != nil {
		body.Reference = nullable.NewNullableWithValue(*request.Inputs.Reference)
	}
	if request.Inputs.IsDefault != nil {
		body.IsDefault = nullable.NewNullableWithValue(*request.Inputs.IsDefault)
	}
	wire, err := management.Call[api.PlatformDeploymentResponse](ctx, client, "POST /projects/{project_id}/create_deployment",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.CreateDeployment(ctx, projectID, body)
		})
	if err != nil {
		return infer.CreateResponse[DeploymentState]{}, err
	}
	cloud, err := asCloud(wire)
	if err != nil {
		return infer.CreateResponse[DeploymentState]{}, errors.New("deployment creation returned a local or invalid result; inspect remote state before explicitly retrying")
	}
	state, err := deploymentState(cloud)
	state.AllowProjectTransfer = request.Inputs.AllowProjectTransfer
	response := infer.CreateResponse[DeploymentState]{ID: state.Name, Output: state}
	if err != nil {
		if state.Name == "" {
			return infer.CreateResponse[DeploymentState]{}, errors.New("deployment creation returned no usable cloud identity; inspect remote state before explicitly retrying")
		}
		if response.Output.ProjectID == "" {
			response.Output.ProjectID = request.Inputs.ProjectID
		}
		return response, infer.ResourceInitFailedError{Reasons: []string{err.Error(), "Known cloud deployment name retained; reconcile metadata instead of creating another deployment."}}
	}
	if cloud.ProjectID != projectID {
		return response, infer.ResourceInitFailedError{Reasons: []string{"Created deployment identity retained, but its returned project association does not match the requested project. Inspect remote state."}}
	}
	if patch := deploymentPatch(request.Inputs, state); hasDeploymentPatch(patch) {
		if err := patchDeployment(ctx, client, state.Name, patch); err != nil {
			response.Output.MetadataComplete = false
			return response, partialDeployment(err)
		}
		response.Output = plannedDeploymentState(request.Inputs, state)
		response.Output.MetadataComplete = false
		cloud, err = getCloudDeployment(ctx, client, state.Name)
		if err != nil {
			return response, partialDeployment(err)
		}
		state, err = deploymentState(cloud)
		if err != nil {
			return response, partialDeployment(err)
		}
		state.AllowProjectTransfer = request.Inputs.AllowProjectTransfer
		response.Output = state
	}
	return response, nil
}

func (*Deployment) Read(ctx context.Context, request infer.ReadRequest[DeploymentArgs, DeploymentState]) (infer.ReadResponse[DeploymentArgs, DeploymentState], error) {
	if err := validateDeploymentName(request.ID); err != nil {
		return infer.ReadResponse[DeploymentArgs, DeploymentState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.ReadResponse[DeploymentArgs, DeploymentState]{}, err
	}
	cloud, err := getCloudDeployment(ctx, client, request.ID)
	if isMissing(err) {
		return infer.ReadResponse[DeploymentArgs, DeploymentState]{}, nil
	}
	if err != nil {
		return infer.ReadResponse[DeploymentArgs, DeploymentState]{}, err
	}
	state, err := deploymentState(cloud)
	if err != nil {
		return infer.ReadResponse[DeploymentArgs, DeploymentState]{}, err
	}
	state.AllowProjectTransfer = request.Inputs.AllowProjectTransfer
	// Import reconstructs the required identity/type only. Refresh reconstructs
	// authoritative optional values only where the prior inputs owned them;
	// outputs still describe all remote metadata regardless of ownership.
	inputs := DeploymentArgs{ProjectID: state.ProjectID, DeploymentType: state.DeploymentType, AllowProjectTransfer: request.Inputs.AllowProjectTransfer}
	if request.Inputs.Region != nil {
		inputs.Region = state.Region
	}
	if request.Inputs.Class != nil {
		inputs.Class = state.Class
	}
	if request.Inputs.Reference != nil {
		inputs.Reference = state.Reference
	}
	if request.Inputs.IsDefault != nil {
		inputs.IsDefault = state.IsDefault
	}
	if request.Inputs.DashboardEditConfirmation != nil {
		inputs.DashboardEditConfirmation = state.DashboardEditConfirmation
	}
	if request.Inputs.SendLogsToClient != nil {
		inputs.SendLogsToClient = state.SendLogsToClient
	}
	if request.Inputs.Expiration != nil {
		inputs.Expiration = state.Expiration
	}
	return infer.ReadResponse[DeploymentArgs, DeploymentState]{ID: request.ID, Inputs: inputs, State: state}, nil
}

func (*Deployment) Delete(ctx context.Context, request infer.DeleteRequest[DeploymentState]) (infer.DeleteResponse, error) {
	if err := validateDeploymentName(request.ID); err != nil {
		return infer.DeleteResponse{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	// A name may resolve to a local record. Verify cloud kind authoritatively
	// before issuing a deletion, not merely from historical state.
	if _, err := getCloudDeployment(ctx, client, request.ID); err != nil {
		if isMissing(err) {
			return infer.DeleteResponse{}, nil
		}
		return infer.DeleteResponse{}, err
	}
	_, err = management.Call[struct{}](ctx, client, "POST /deployments/{deployment_name}/delete",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.DeleteDeployment(ctx, request.ID)
		})
	if isMissing(err) {
		err = nil
	}
	return infer.DeleteResponse{}, err
}

func (*Deployment) Diff(ctx context.Context, request infer.DiffRequest[DeploymentArgs, DeploymentState]) (infer.DiffResponse, error) {
	transferPlanned := request.Inputs.ProjectID != "" && request.Inputs.ProjectID != request.State.ProjectID
	raw, hasRaw := infer.GetRawRequest[p.DiffRequest](ctx)
	consentUnknown := hasRaw && raw.Inputs.Get("allowProjectTransfer").IsComputed()
	if transferPlanned && !request.Inputs.AllowProjectTransfer && !consentUnknown {
		return infer.DiffResponse{}, errors.New("project transfer requires explicit allowProjectTransfer consent; it is not a replacement fallback")
	}
	diff := make(map[string]p.PropertyDiff)
	if request.Inputs.ProjectID != request.State.ProjectID {
		diff["projectId"] = p.PropertyDiff{Kind: p.Update, InputDiff: true}
	}
	if request.Inputs.AllowProjectTransfer != request.State.AllowProjectTransfer {
		diff["allowProjectTransfer"] = p.PropertyDiff{Kind: p.Update, InputDiff: true}
	}
	if err := validateTypeChange(request.Inputs, request.State); err != nil {
		return infer.DiffResponse{}, err
	}
	if request.Inputs.DeploymentType != request.State.DeploymentType {
		diff["deploymentType"] = p.PropertyDiff{Kind: p.Update, InputDiff: true}
	}
	for _, field := range []struct {
		name    string
		desired *string
		actual  *string
	}{
		{"region", request.Inputs.Region, request.State.Region},
		{"class", request.Inputs.Class, request.State.Class},
		{"reference", request.Inputs.Reference, request.State.Reference},
	} {
		if field.desired != nil && !equalOptional(field.desired, field.actual) {
			kind := p.Update
			if field.name == "region" && field.actual != nil {
				kind = p.UpdateReplace
			}
			diff[field.name] = p.PropertyDiff{Kind: kind, InputDiff: true}
		}
	}
	if request.Inputs.IsDefault != nil && !equalOptional(request.Inputs.IsDefault, request.State.IsDefault) {
		diff["isDefault"] = p.PropertyDiff{Kind: p.Update, InputDiff: true}
	}
	for _, field := range []struct {
		name            string
		desired, actual *BooleanSetting
	}{
		{"dashboardEditConfirmation", request.Inputs.DashboardEditConfirmation, request.State.DashboardEditConfirmation},
		{"sendLogsToClient", request.Inputs.SendLogsToClient, request.State.SendLogsToClient},
	} {
		if field.desired != nil && !equalOptional(field.desired, field.actual) {
			diff[field.name] = p.PropertyDiff{Kind: p.Update, InputDiff: true}
		}
	}
	if request.Inputs.Expiration != nil && !equalExpiration(request.Inputs.Expiration, request.State.Expiration) {
		diff["expiration"] = p.PropertyDiff{Kind: p.Update, InputDiff: true}
	}
	if !completeDeploymentMetadata(request.State) {
		diff["deploymentUrl"] = p.PropertyDiff{Kind: p.Update, InputDiff: false}
	}
	regionDiff, changedRegion := diff["region"]
	regionReplacement := changedRegion && regionDiff.Kind == p.UpdateReplace
	if transferPlanned {
		if regionReplacement {
			return infer.DiffResponse{}, errors.New("project transfer and region replacement must use separate applies; a transfer never replaces the backend")
		}
		client, err := clientFromContext(ctx)
		if err != nil {
			return infer.DiffResponse{}, err
		}
		if _, err := verifyTransferTeam(ctx, client, request.State.ProjectID, request.Inputs.ProjectID); err != nil {
			return infer.DiffResponse{}, err
		}
	}
	_, referenceChanged := diff["reference"]
	_, defaultChanged := diff["isDefault"]
	_, typeChanged := diff["deploymentType"]
	if regionReplacement || referenceChanged || defaultChanged || typeChanged {
		if projectID, err := identity.ParseInteger(request.Inputs.ProjectID); err == nil {
			client, err := clientFromContext(ctx)
			if err != nil {
				return infer.DiffResponse{}, err
			}
			constraints := request.Inputs
			if !regionReplacement && constraints.IsDefault == nil {
				constraints.IsDefault = request.State.IsDefault
			}
			if err := checkDeploymentUniqueness(ctx, client, projectID, constraints, request.State.Name); err != nil {
				return infer.DiffResponse{}, err
			}
		}
	}
	return infer.DiffResponse{HasChanges: len(diff) != 0, DetailedDiff: diff,
		DeleteBeforeReplace: regionReplacement && requiresDeleteBeforeReplace(request.Inputs, request.State)}, nil
}

func getCloudDeployment(ctx context.Context, client *management.Client, name string) (api.PlatformDeploymentResponse0, error) {
	wire, err := management.Call[api.PlatformDeploymentResponse](ctx, client, "GET /deployments/{deployment_name}",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.PlatformGetDeployment(ctx, name)
		})
	if err != nil {
		return api.PlatformDeploymentResponse0{}, err
	}
	cloud, err := asCloud(wire)
	if err == nil && cloud.Name != name {
		return api.PlatformDeploymentResponse0{}, errors.New("deployment read returned a different identity")
	}
	return cloud, err
}

func asCloud(wire api.PlatformDeploymentResponse) (api.PlatformDeploymentResponse0, error) {
	cloud, err := wire.AsPlatformDeploymentResponse0()
	if err != nil {
		return api.PlatformDeploymentResponse0{}, errors.New("cannot decode cloud deployment metadata")
	}
	if string(cloud.Kind) != "cloud" {
		return api.PlatformDeploymentResponse0{}, errors.New("local deployments are discovery-only and cannot be managed or imported as cloud deployments")
	}
	return cloud, nil
}

func validateDeploymentName(name string) error {
	if name == "" || len(name) > 256 || name == "." || name == ".." ||
		strings.ContainsAny(name, "/\\?#%|:") || url.PathEscape(name) != name {
		return errors.New("deployment ID must be a non-secret, unescaped cloud deployment name")
	}
	return nil
}

func deploymentState(cloud api.PlatformDeploymentResponse0) (DeploymentState, error) {
	if string(cloud.Kind) != "cloud" {
		return DeploymentState{}, errors.New("only cloud deployments can be managed")
	}
	if err := validateDeploymentName(cloud.Name); err != nil {
		return DeploymentState{}, err
	}
	region := string(cloud.Region)
	state := DeploymentState{
		DeploymentType: DeploymentType(cloud.DeploymentType), Region: &region,
		Class: &cloud.Class, Reference: &cloud.Reference, IsDefault: &cloud.IsDefault,
		Name: cloud.Name, Kind: "cloud",
		DashboardEditConfirmationOverride: management.OptionalQuery(cloud.DashboardEditConfirmation),
		SendLogsToClientOverride:          management.OptionalQuery(cloud.SendLogsToClient),
		PreviewIdentifier:                 management.OptionalQuery(cloud.PreviewIdentifier),
	}
	state.DashboardEditConfirmation = booleanSetting(state.DashboardEditConfirmationOverride)
	state.SendLogsToClient = booleanSetting(state.SendLogsToClientOverride)
	deploymentID, err := identity.FormatInteger(cloud.ID)
	if err != nil {
		return state, err
	}
	state.DeploymentID = &deploymentID
	projectID, err := identity.FormatInteger(cloud.ProjectID)
	if err != nil {
		return state, err
	}
	state.ProjectID = projectID
	backend, err := url.Parse(cloud.DeploymentURL)
	if err != nil || backend.Scheme != "https" || backend.Hostname() == "" || backend.User != nil ||
		backend.RawQuery != "" || backend.ForceQuery || backend.Fragment != "" || backend.RawPath != "" ||
		backend.Path != "" && backend.Path != "/" {
		return state, errors.New("cloud deployment response has no usable HTTPS backend URL")
	}
	state.DeploymentURL = &cloud.DeploymentURL
	createTime, err := identity.SafeTimestamp(cloud.CreateTime)
	if err != nil {
		return state, err
	}
	state.CreateTime = &createTime
	if value, err := cloud.Creator.Get(); err == nil {
		creator, err := identity.FormatInteger(value)
		if err != nil {
			return state, err
		}
		state.CreatorID = &creator
	}
	for _, field := range []struct {
		source      nullable.Nullable[int64]
		destination **float64
	}{
		{cloud.LastDeployTime, &state.LastDeployTime}, {cloud.ExpiresAt, &state.ExpiresAt},
	} {
		if value, err := field.source.Get(); err == nil {
			timestamp, err := identity.SafeTimestamp(value)
			if err != nil {
				return state, err
			}
			*field.destination = &timestamp
		}
	}
	state.Expiration = &DeploymentExpiration{Mode: ExpirationNever}
	if state.ExpiresAt != nil {
		state.Expiration = &DeploymentExpiration{Mode: ExpirationAt, At: state.ExpiresAt}
	}
	state.MetadataComplete = true
	return state, nil
}

func completeDeploymentMetadata(state DeploymentState) bool {
	return state.MetadataComplete && state.Name != "" && state.ProjectID != "" && state.Region != nil && state.Class != nil &&
		state.Reference != nil && state.IsDefault != nil && state.DeploymentID != nil &&
		state.DeploymentURL != nil && state.CreateTime != nil
}

func (*Deployment) Update(ctx context.Context, request infer.UpdateRequest[DeploymentArgs, DeploymentState]) (infer.UpdateResponse[DeploymentState], error) {
	if request.DryRun {
		return infer.UpdateResponse[DeploymentState]{Output: plannedDeploymentState(request.Inputs, request.State)}, nil
	}
	if err := validateDeploymentName(request.ID); err != nil {
		return infer.UpdateResponse[DeploymentState]{}, err
	}
	if err := validateDeploymentSettings(request.Inputs); err != nil {
		return infer.UpdateResponse[DeploymentState]{}, err
	}
	if err := validateTypeChange(request.Inputs, request.State); err != nil {
		return infer.UpdateResponse[DeploymentState]{}, err
	}
	if _, err := identity.ParseInteger(request.Inputs.ProjectID); err != nil {
		return infer.UpdateResponse[DeploymentState]{}, err
	}
	transferPlanned := request.Inputs.ProjectID != request.State.ProjectID
	if transferPlanned && !request.Inputs.AllowProjectTransfer {
		return infer.UpdateResponse[DeploymentState]{}, errors.New("project transfer requires explicit allowProjectTransfer consent; it is not a replacement fallback")
	}
	if request.Inputs.Region != nil && request.State.Region != nil && !equalOptional(request.Inputs.Region, request.State.Region) {
		return infer.UpdateResponse[DeploymentState]{}, errors.New("deployment region changes require replacement")
	}
	body := deploymentPatch(request.Inputs, request.State)
	if !transferPlanned && !hasDeploymentPatch(body) && completeDeploymentMetadata(request.State) {
		output := request.State
		output.AllowProjectTransfer = request.Inputs.AllowProjectTransfer
		return infer.UpdateResponse[DeploymentState]{Output: output}, nil
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.UpdateResponse[DeploymentState]{}, err
	}
	cloud, err := getCloudDeployment(ctx, client, request.ID)
	if err != nil {
		return infer.UpdateResponse[DeploymentState]{Output: request.State}, err
	}
	state, err := deploymentState(cloud)
	if err != nil {
		return infer.UpdateResponse[DeploymentState]{Output: request.State}, err
	}
	state.AllowProjectTransfer = request.Inputs.AllowProjectTransfer
	transferred := false
	if state.ProjectID != request.Inputs.ProjectID {
		if !transferPlanned || !request.Inputs.AllowProjectTransfer {
			return infer.UpdateResponse[DeploymentState]{Output: state}, errors.New("deployment project changed remotely; refresh before applying settings")
		}
		destination, err := verifyTransferTeam(ctx, client, state.ProjectID, request.Inputs.ProjectID)
		if err != nil {
			return infer.UpdateResponse[DeploymentState]{Output: state}, err
		}
		if err := transferDeployment(ctx, client, request.ID, destination); err != nil {
			state.MetadataComplete = false
			return infer.UpdateResponse[DeploymentState]{Output: state}, partialDeployment(err)
		}
		transferred = true
		state.ProjectID, state.MetadataComplete = request.Inputs.ProjectID, false
		cloud, err = getCloudDeployment(ctx, client, request.ID)
		if err != nil {
			return infer.UpdateResponse[DeploymentState]{Output: state}, partialDeployment(err)
		}
		observed, err := deploymentState(cloud)
		if err != nil {
			return infer.UpdateResponse[DeploymentState]{Output: state}, partialDeployment(err)
		}
		if observed.ProjectID != request.Inputs.ProjectID {
			return infer.UpdateResponse[DeploymentState]{Output: state}, partialDeployment(errors.New("transfer succeeded but the follow-up read did not confirm the destination project"))
		}
		state = observed
		state.AllowProjectTransfer = request.Inputs.AllowProjectTransfer
	}
	if err := validateTypeChange(request.Inputs, state); err != nil {
		if transferred {
			return infer.UpdateResponse[DeploymentState]{Output: state}, partialDeployment(err)
		}
		return infer.UpdateResponse[DeploymentState]{Output: state}, err
	}
	body = deploymentPatch(request.Inputs, state)
	if !hasDeploymentPatch(body) {
		return infer.UpdateResponse[DeploymentState]{Output: state}, nil
	}
	constraints := request.Inputs
	if constraints.IsDefault == nil {
		constraints.IsDefault = state.IsDefault
	}
	if err := checkDeploymentUniqueness(ctx, client, cloud.ProjectID, constraints, request.ID); err != nil {
		if transferred {
			return infer.UpdateResponse[DeploymentState]{Output: state}, partialDeployment(err)
		}
		return infer.UpdateResponse[DeploymentState]{Output: state}, err
	}
	if err := patchDeployment(ctx, client, request.ID, body); err != nil {
		state.MetadataComplete = false
		return infer.UpdateResponse[DeploymentState]{Output: state}, partialDeployment(err)
	}
	state = plannedDeploymentState(request.Inputs, state)
	state.MetadataComplete = false
	cloud, err = getCloudDeployment(ctx, client, request.ID)
	if err != nil {
		return infer.UpdateResponse[DeploymentState]{Output: state}, partialDeployment(err)
	}
	observed, err := deploymentState(cloud)
	if err != nil {
		return infer.UpdateResponse[DeploymentState]{Output: state}, partialDeployment(err)
	}
	observed.AllowProjectTransfer = request.Inputs.AllowProjectTransfer
	return infer.UpdateResponse[DeploymentState]{Output: observed}, nil
}

func patchDeployment(ctx context.Context, client *management.Client, name string, body api.PlatformUpdateDeploymentArgs) error {
	_, err := management.Call[struct{}](ctx, client, "PATCH /deployments/{deployment_name}",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.UpdateDeployment(ctx, name, body)
		})
	return err
}

func partialDeployment(err error) error {
	return infer.ResourceInitFailedError{Reasons: []string{err.Error(), "Known deployment identity retained; inspect and reconcile remote metadata before explicitly retrying. No mutation was replayed automatically."}}
}
