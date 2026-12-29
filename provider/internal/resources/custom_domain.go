package resources

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type RequestDestination string

const (
	CloudDestination RequestDestination = "convexCloud"
	SiteDestination  RequestDestination = "convexSite"
)

func (RequestDestination) Values() []infer.EnumValue[RequestDestination] {
	return []infer.EnumValue[RequestDestination]{
		{Name: "ConvexCloud", Value: CloudDestination}, {Name: "ConvexSite", Value: SiteDestination},
	}
}

type CustomDomain struct{}

type CustomDomainArgs struct {
	DeploymentName     string             `pulumi:"deploymentName"`
	RequestDestination RequestDestination `pulumi:"requestDestination"`
	Domain             string             `pulumi:"domain"`
}

type CustomDomainState struct {
	CustomDomainArgs
	CreationTime     *float64 `pulumi:"creationTime,optional"`
	VerificationTime *float64 `pulumi:"verificationTime,optional"`
	Verified         *bool    `pulumi:"verified,optional"`
}

func (domain *CustomDomain) Annotate(a infer.Annotator) {
	a.SetToken("index", "CustomDomain")
	a.Describe(&domain, "One custom domain attachment, not DNS ownership. Verification is asynchronous; reads never trigger revalidation. Import with v1/domain/<deployment>/<convexCloud-or-convexSite>/<domain>. Identity changes replace; moving the same hostname requires delete-before-create.")
}

func (args *CustomDomainArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.DeploymentName, "Existing deployment name. No backend or DNS records are provisioned implicitly.")
	a.Describe(&args.RequestDestination, "convexCloud routes API traffic; convexSite routes HTTP actions.")
	a.Describe(&args.Domain, "DNS hostname, normalized to lowercase without a trailing dot. Use ASCII/punycode form, not a URL, port, wildcard, or credential.")
}

func (state *CustomDomainState) Annotate(a infer.Annotator) {
	a.Describe(&state.CreationTime, "Authoritative attachment creation time in milliseconds, when known.")
	a.Describe(&state.VerificationTime, "Authoritative verification time, absent while verification is pending.")
	a.Describe(&state.Verified, "Whether the API returned a verification timestamp. This does not provision DNS or guarantee endpoint readiness.")
}

func (*CustomDomain) WireDependencies(f infer.FieldSelector, args *CustomDomainArgs, state *CustomDomainState) {
	deployment, destination, domain := f.InputField(&args.DeploymentName), f.InputField(&args.RequestDestination), f.InputField(&args.Domain)
	f.OutputField(&state.DeploymentName).DependsOn(deployment)
	f.OutputField(&state.RequestDestination).DependsOn(destination)
	f.OutputField(&state.Domain).DependsOn(domain)
	f.OutputField(&state.CreationTime).DependsOn(deployment, destination, domain)
	f.OutputField(&state.VerificationTime).DependsOn(deployment, destination, domain)
	f.OutputField(&state.Verified).DependsOn(deployment, destination, domain)
}

func (*CustomDomain) Check(ctx context.Context, request infer.CheckRequest) (infer.CheckResponse[CustomDomainArgs], error) {
	args, failures, err := infer.DefaultCheck[CustomDomainArgs](ctx, request.NewInputs)
	if err != nil || len(failures) != 0 {
		return infer.CheckResponse[CustomDomainArgs]{Inputs: args, Failures: failures}, err
	}
	if !request.NewInputs.Get("deploymentName").IsComputed() {
		if err := validateDeploymentName(args.DeploymentName); err != nil {
			failures = append(failures, p.CheckFailure{Property: "deploymentName", Reason: err.Error()})
		}
	}
	if !request.NewInputs.Get("requestDestination").IsComputed() && !api.RequestDestination(args.RequestDestination).Valid() {
		failures = append(failures, p.CheckFailure{Property: "requestDestination", Reason: "must be convexCloud or convexSite"})
	}
	if !request.NewInputs.Get("domain").IsComputed() {
		normalized, err := canonicalDomain(args.Domain)
		if err != nil {
			failures = append(failures, p.CheckFailure{Property: "domain", Reason: err.Error()})
		} else {
			args.Domain = normalized
		}
	}
	return infer.CheckResponse[CustomDomainArgs]{Inputs: args, Failures: failures}, nil
}

func (*CustomDomain) Create(ctx context.Context, request infer.CreateRequest[CustomDomainArgs]) (infer.CreateResponse[CustomDomainState], error) {
	state := CustomDomainState{CustomDomainArgs: request.Inputs}
	if request.DryRun {
		state.CreationTime, state.Verified = new(float64), new(bool)
		return infer.CreateResponse[CustomDomainState]{Output: state}, nil
	}
	id, args, err := customDomainIdentity(request.Inputs)
	if err != nil {
		return infer.CreateResponse[CustomDomainState]{}, err
	}
	state.CustomDomainArgs = args
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.CreateResponse[CustomDomainState]{}, err
	}
	domains, err := listCustomDomains(ctx, client, args.DeploymentName)
	if err != nil {
		return infer.CreateResponse[CustomDomainState]{}, err
	}
	if err := rejectDomainConflict(domains, args.Domain); err != nil {
		return infer.CreateResponse[CustomDomainState]{}, err
	}
	_, err = management.Call[struct{}](ctx, client, "POST /deployments/{deployment_name}/create_custom_domain",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.CreateCustomDomain(ctx, args.DeploymentName, api.PlatformDeleteCustomDomainArgs{
				Domain: args.Domain, RequestDestination: api.RequestDestination(args.RequestDestination),
			})
		})
	if err != nil {
		return infer.CreateResponse[CustomDomainState]{}, err
	}
	response := infer.CreateResponse[CustomDomainState]{ID: id, Output: state}
	observed, exists, err := readCustomDomain(ctx, client, args)
	if err != nil {
		return response, partialCustomDomain(err)
	}
	if !exists {
		return response, partialCustomDomain(errors.New("accepted domain attachment is not yet visible; reconcile by its known identity"))
	}
	response.Output = observed
	return response, nil
}

func (*CustomDomain) Read(ctx context.Context, request infer.ReadRequest[CustomDomainArgs, CustomDomainState]) (infer.ReadResponse[CustomDomainArgs, CustomDomainState], error) {
	args, err := decodeCustomDomainIdentity(request.ID)
	if err != nil {
		return infer.ReadResponse[CustomDomainArgs, CustomDomainState]{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.ReadResponse[CustomDomainArgs, CustomDomainState]{}, err
	}
	state, exists, err := readCustomDomain(ctx, client, args)
	if isMissing(err) || err == nil && !exists {
		return infer.ReadResponse[CustomDomainArgs, CustomDomainState]{}, nil
	}
	if err != nil {
		return infer.ReadResponse[CustomDomainArgs, CustomDomainState]{}, err
	}
	return infer.ReadResponse[CustomDomainArgs, CustomDomainState]{ID: request.ID, Inputs: args, State: state}, nil
}

func (*CustomDomain) Delete(ctx context.Context, request infer.DeleteRequest[CustomDomainState]) (infer.DeleteResponse, error) {
	args, err := decodeCustomDomainIdentity(request.ID)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	_, exists, err := readCustomDomain(ctx, client, args)
	if isMissing(err) || err == nil && !exists {
		return infer.DeleteResponse{}, nil
	}
	if err != nil {
		return infer.DeleteResponse{}, err
	}
	_, err = management.Call[struct{}](ctx, client, "POST /deployments/{deployment_name}/delete_custom_domain",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.DeleteCustomDomain(ctx, args.DeploymentName, api.PlatformDeleteCustomDomainArgs{
				Domain: args.Domain, RequestDestination: api.RequestDestination(args.RequestDestination),
			})
		})
	if isMissing(err) {
		err = nil
	}
	return infer.DeleteResponse{}, err
}

func (*CustomDomain) Diff(ctx context.Context, request infer.DiffRequest[CustomDomainArgs, CustomDomainState]) (infer.DiffResponse, error) {
	diff := map[string]p.PropertyDiff{}
	for _, field := range []struct{ name, desired, actual string }{
		{"deploymentName", request.Inputs.DeploymentName, request.State.DeploymentName},
		{"requestDestination", string(request.Inputs.RequestDestination), string(request.State.RequestDestination)},
		{"domain", request.Inputs.Domain, request.State.Domain},
	} {
		if field.desired != field.actual {
			diff[field.name] = p.PropertyDiff{Kind: p.UpdateReplace, InputDiff: true}
		}
	}
	if len(diff) == 0 && request.State.CreationTime == nil {
		diff["creationTime"] = p.PropertyDiff{Kind: p.Update, InputDiff: false}
	}
	replace := false
	for _, value := range diff {
		replace = replace || value.Kind == p.UpdateReplace
	}
	if replace && request.Inputs.DeploymentName != "" && request.Inputs.Domain != "" && request.Inputs.RequestDestination != "" {
		_, args, err := customDomainIdentity(request.Inputs)
		if err != nil {
			return infer.DiffResponse{}, err
		}
		client, err := clientFromContext(ctx)
		if err != nil {
			return infer.DiffResponse{}, err
		}
		domains, err := listCustomDomains(ctx, client, args.DeploymentName)
		if err != nil {
			return infer.DiffResponse{}, err
		}
		remaining := make([]api.PlatformCustomDomainResponse, 0, len(domains))
		ownCount := 0
		for _, domain := range domains {
			if domain.DeploymentName == request.State.DeploymentName &&
				string(domain.RequestDestination) == string(request.State.RequestDestination) &&
				strings.EqualFold(strings.TrimSuffix(domain.Domain, "."), request.State.Domain) {
				ownCount++
				continue
			}
			remaining = append(remaining, domain)
		}
		if ownCount > 1 {
			return infer.DiffResponse{}, errors.New("ambiguous prior domain attachments; reconcile ownership before replacement")
		}
		if err := rejectDomainConflict(remaining, args.Domain); err != nil {
			return infer.DiffResponse{}, err
		}
	}
	return infer.DiffResponse{HasChanges: len(diff) != 0, DetailedDiff: diff,
		DeleteBeforeReplace: replace && request.Inputs.Domain == request.State.Domain}, nil
}

func (*CustomDomain) Update(ctx context.Context, request infer.UpdateRequest[CustomDomainArgs, CustomDomainState]) (infer.UpdateResponse[CustomDomainState], error) {
	if request.DryRun {
		state := request.State
		state.CustomDomainArgs = request.Inputs
		return infer.UpdateResponse[CustomDomainState]{Output: state}, nil
	}
	id, args, err := customDomainIdentity(request.Inputs)
	if err != nil {
		return infer.UpdateResponse[CustomDomainState]{}, err
	}
	if id != request.ID {
		return infer.UpdateResponse[CustomDomainState]{}, errors.New("custom domain identity changes require replacement")
	}
	client, err := clientFromContext(ctx)
	if err != nil {
		return infer.UpdateResponse[CustomDomainState]{}, err
	}
	state, exists, err := readCustomDomain(ctx, client, args)
	if err != nil {
		return infer.UpdateResponse[CustomDomainState]{Output: request.State}, partialCustomDomain(err)
	}
	if !exists {
		return infer.UpdateResponse[CustomDomainState]{Output: request.State}, partialCustomDomain(errors.New("domain attachment is absent; refresh before recreating it"))
	}
	return infer.UpdateResponse[CustomDomainState]{Output: state}, nil
}

func canonicalDomain(domain string) (string, error) {
	value := strings.ToLower(strings.TrimSuffix(domain, "."))
	invalid := errors.New("domain must be an ASCII/punycode DNS hostname, not a URL, IP address, wildcard, or credential")
	if value == "" || len(value) > 253 || net.ParseIP(value) != nil {
		return "", invalid
	}
	for _, label := range strings.Split(value, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", invalid
		}
		for _, char := range label {
			if char != '-' && (char < 'a' || char > 'z') && (char < '0' || char > '9') {
				return "", invalid
			}
		}
	}
	return value, nil
}

func customDomainIdentity(args CustomDomainArgs) (string, CustomDomainArgs, error) {
	if err := validateDeploymentName(args.DeploymentName); err != nil {
		return "", args, err
	}
	if !api.RequestDestination(args.RequestDestination).Valid() {
		return "", args, errors.New("destination must be convexCloud or convexSite")
	}
	domain, err := canonicalDomain(args.Domain)
	if err != nil {
		return "", args, err
	}
	args.Domain = domain
	id, err := identity.Encode(identity.CustomDomain, args.DeploymentName, string(args.RequestDestination), args.Domain)
	return id, args, err
}

func decodeCustomDomainIdentity(id string) (CustomDomainArgs, error) {
	parts, err := identity.Decode(identity.CustomDomain, id)
	if err != nil {
		return CustomDomainArgs{}, err
	}
	args := CustomDomainArgs{DeploymentName: parts[0], RequestDestination: RequestDestination(parts[1]), Domain: parts[2]}
	canonical, args, err := customDomainIdentity(args)
	if err != nil {
		return CustomDomainArgs{}, err
	}
	if canonical != id {
		return CustomDomainArgs{}, errors.New("custom domain import identity must use its canonical lowercase hostname")
	}
	return args, nil
}

func listCustomDomains(ctx context.Context, client *management.Client, deployment string) ([]api.PlatformCustomDomainResponse, error) {
	result, err := management.Call[api.PlatformListCustomDomainsResponse](ctx, client, "GET /deployments/{deployment_name}/custom_domains",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.ListCustomDomains(ctx, deployment)
		})
	if err != nil {
		return nil, err
	}
	for _, domain := range result.Domains {
		if domain.DeploymentName != deployment {
			return nil, errors.New("domain listing returned an unrelated deployment association")
		}
	}
	return result.Domains, nil
}

func rejectDomainConflict(domains []api.PlatformCustomDomainResponse, desired string) error {
	for _, domain := range domains {
		if strings.EqualFold(strings.TrimSuffix(domain.Domain, "."), desired) {
			return errors.New("hostname is already attached to this deployment; import the exact attachment or explicitly remove its previous owner before creating another")
		}
	}
	return nil
}

func readCustomDomain(ctx context.Context, client *management.Client, args CustomDomainArgs) (CustomDomainState, bool, error) {
	domains, err := listCustomDomains(ctx, client, args.DeploymentName)
	if err != nil {
		return CustomDomainState{}, false, err
	}
	var matched *api.PlatformCustomDomainResponse
	for _, domain := range domains {
		if strings.EqualFold(strings.TrimSuffix(domain.Domain, "."), args.Domain) && string(domain.RequestDestination) == string(args.RequestDestination) {
			if matched != nil {
				return CustomDomainState{}, false, errors.New("ambiguous duplicate domain attachments; refusing to guess an owner or deletion selector")
			}
			matched = &domain
		}
	}
	if matched == nil {
		return CustomDomainState{}, false, nil
	}
	creation, err := identity.SafeTimestamp(matched.CreationTime)
	if err != nil {
		return CustomDomainState{}, false, err
	}
	verified := false
	state := CustomDomainState{CustomDomainArgs: args, CreationTime: &creation, Verified: &verified}
	if value, err := matched.VerificationTime.Get(); err == nil {
		timestamp, err := identity.SafeTimestamp(value)
		if err != nil {
			return CustomDomainState{}, false, err
		}
		state.VerificationTime = &timestamp
		verified = true
	}
	return state, true, nil
}

func partialCustomDomain(err error) error {
	return infer.ResourceInitFailedError{Reasons: []string{err.Error(), "Known domain attachment identity retained; reconcile metadata without creating another attachment or triggering DNS validation."}}
}
