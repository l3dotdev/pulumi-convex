// Package configuration owns per-provider checked configuration and clients.
package configuration

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	mcontext "github.com/pulumi/pulumi-go-provider/middleware/context"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

type CredentialContext string

const (
	Unknown             CredentialContext = "unknown"
	PersonalAccessToken CredentialContext = "personalAccessToken"
	TeamAccessToken     CredentialContext = "teamAccessToken"
	ProjectAccessToken  CredentialContext = "projectAccessToken"
	OAuth               CredentialContext = "oauth"
)

func (CredentialContext) Values() []infer.EnumValue[CredentialContext] {
	return []infer.EnumValue[CredentialContext]{
		{Name: "Unknown", Value: Unknown}, {Name: "PersonalAccessToken", Value: PersonalAccessToken},
		{Name: "TeamAccessToken", Value: TeamAccessToken}, {Name: "ProjectAccessToken", Value: ProjectAccessToken},
		{Name: "OAuth", Value: OAuth},
	}
}

type Config struct {
	AccessToken               string             `pulumi:"accessToken,optional" provider:"secret"`
	Endpoint                  string             `pulumi:"endpoint,optional"`
	TeamID                    *string            `pulumi:"teamId,optional"`
	InsecureDevelopment       bool               `pulumi:"insecureDevelopment,optional"`
	RequestTimeoutSeconds     float64            `pulumi:"requestTimeoutSeconds,optional"`
	MaxRetries                int                `pulumi:"maxRetries,optional"`
	RetryMinDelayMilliseconds float64            `pulumi:"retryMinDelayMilliseconds,optional"`
	RetryMaxDelayMilliseconds float64            `pulumi:"retryMaxDelayMilliseconds,optional"`
	MaxConcurrentRequests     int                `pulumi:"maxConcurrentRequests,optional"`
	RequestsPerSecond         float64            `pulumi:"requestsPerSecond,optional"`
	DefaultVariableBatchSize  int                `pulumi:"defaultVariableBatchSize,optional"`
	CredentialContext         *CredentialContext `pulumi:"credentialContext,optional"`
}

func (c *Config) Annotate(a infer.Annotator) {
	a.Describe(&c, "Convex Management API provider configuration. Configuration performs no credential discovery requests.")
	a.Describe(&c.AccessToken, "Secret bearer token. Explicit values override CONVEX_ACCESS_TOKEN. Use an independently managed bootstrap credential.")
	a.Describe(&c.Endpoint, "Management API base URL. Defaults to CONVEX_ENDPOINT or https://api.convex.dev/v1.")
	a.Describe(&c.TeamID, "Optional convenience team ID, defaulting to CONVEX_TEAM_ID. Resource-specific team inputs take precedence.")
	a.Describe(&c.InsecureDevelopment, "Allow an HTTP fixture/development endpoint. Defaults to false; does not disable HTTPS certificate verification.")
	a.Describe(&c.RequestTimeoutSeconds, "Logical operation timeout including retries, in seconds (0.001–900). Defaults to 60.")
	a.Describe(&c.MaxRetries, "Maximum retries for individually catalogued safe reads (0–10). Defaults to 3. Mutations are never automatically replayed.")
	a.Describe(&c.RetryMinDelayMilliseconds, "Exponential retry base in milliseconds (1–60000). Defaults to 100; equal jitter is applied.")
	a.Describe(&c.RetryMaxDelayMilliseconds, "Maximum retry delay in milliseconds (1–60000). Defaults to 5000 and must be at least the base.")
	a.Describe(&c.CredentialContext, "Explicit credential-family declaration. Defaults to unknown. This is not proof of remote authorization or OAuth-independent key ownership.")
	a.Describe(&c.MaxConcurrentRequests, "Maximum outstanding Management API requests, including open response bodies (integer 1–64). Defaults to 5 per provider.")
	a.Describe(&c.RequestsPerSecond, "Paced Management API request starts per second (0.1–100). Defaults to 5 per provider; not an upstream quota.")
	a.Describe(&c.DefaultVariableBatchSize, "Maximum default-only upserts aggregated per project request (integer 1–50). Defaults to 20; 1 disables aggregation. Propagation and deletes stay individual.")
}

type Runtime struct {
	mu        sync.RWMutex
	defaults  property.Map
	config    Config
	inputs    property.Map
	client    *management.Client
	unknown   bool
	transport http.RoundTripper
}

// New snapshots environment defaults once per provider instance.
func New(lookup func(string) string) *Runtime {
	batchSize := float64(20)
	if !management.DefaultVariableBatchingVerified {
		batchSize = 1
	}
	defaults := property.NewMap(map[string]property.Value{
		"endpoint":                  property.New(management.DefaultEndpoint),
		"insecureDevelopment":       property.New(false),
		"requestTimeoutSeconds":     property.New(float64(60)),
		"maxRetries":                property.New(float64(3)),
		"retryMinDelayMilliseconds": property.New(float64(100)),
		"retryMaxDelayMilliseconds": property.New(float64(5000)),
		"credentialContext":         property.New(string(Unknown)),
		"maxConcurrentRequests":     property.New(float64(5)),
		"requestsPerSecond":         property.New(float64(5)),
		"defaultVariableBatchSize":  property.New(batchSize),
	})
	for field, environment := range map[string]string{
		"accessToken": "CONVEX_ACCESS_TOKEN", "endpoint": "CONVEX_ENDPOINT", "teamId": "CONVEX_TEAM_ID",
	} {
		if value := lookup(environment); value != "" {
			defaults = defaults.Set(field, property.New(value))
		}
	}
	return &Runtime{defaults: defaults}
}

// NewWithTransport preserves production authentication and origin checks while
// supplying a controlled fixture/TLS transport to each newly configured client.
func NewWithTransport(lookup func(string) string, transport http.RoundTripper) *Runtime {
	runtime := New(lookup)
	runtime.transport = transport
	return runtime
}

type contextKey struct{}

func (r *Runtime) Wrap(provider p.Provider) p.Provider {
	provider.CheckConfig = r.Check
	provider.DiffConfig = r.Diff
	provider.Configure = r.Configure
	return mcontext.Wrap(provider, func(ctx context.Context) context.Context {
		return r.Context(ctx)
	})
}

func (r *Runtime) Context(ctx context.Context) context.Context {
	return context.WithValue(ctx, contextKey{}, r)
}

func (r *Runtime) TeamIDValue() property.Value {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.inputs.Len() != 0 {
		return r.inputs.Get("teamId")
	}
	return r.defaults.Get("teamId")
}

func FromContext(ctx context.Context) *Runtime {
	value, _ := ctx.Value(contextKey{}).(*Runtime)
	return value
}

func (r *Runtime) Client() (*management.Client, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.unknown {
		return nil, errors.New("provider configuration is unresolved during preview; no fallback credential will be used")
	}
	if r.client == nil {
		return nil, errors.New("provider has not been configured")
	}
	return r.client, nil
}

func (r *Runtime) Config() Config {
	r.mu.RLock()
	defer r.mu.RUnlock()
	config := r.config
	if config.TeamID != nil {
		copy := *config.TeamID
		config.TeamID = &copy
	}
	if config.CredentialContext != nil {
		copy := *config.CredentialContext
		config.CredentialContext = &copy
	}
	return config
}

func (r *Runtime) Check(_ context.Context, request p.CheckRequest) (p.CheckResponse, error) {
	inputs := request.Inputs
	for key, value := range r.defaults.All() {
		if inputs.Get(key).IsNull() {
			inputs = inputs.Set(key, value)
		}
	}
	if value := inputs.Get("accessToken"); !value.IsNull() {
		inputs = inputs.Set("accessToken", value.WithSecret(true))
	}
	_, normalized, failures := decode(inputs)
	return p.CheckResponse{Inputs: normalized, Failures: failures}, nil
}

func (r *Runtime) Diff(_ context.Context, request p.DiffRequest) (p.DiffResponse, error) {
	keys := make(map[string]bool)
	for _, inputs := range []property.Map{request.State, request.Inputs} {
		for key := range inputs.All() {
			keys[key] = true
		}
	}
	diff := make(map[string]p.PropertyDiff)
	for key := range keys {
		before, after := request.State.Get(key), request.Inputs.Get(key)
		if before.Equals(after) || strings.HasPrefix(key, "__") {
			continue
		}
		kind := p.UpdateReplace
		if before.IsNull() {
			kind = p.AddReplace
		} else if after.IsNull() {
			kind = p.DeleteReplace
		}
		if key == "version" {
			kind = p.Update
		}
		diff[key] = p.PropertyDiff{Kind: kind, InputDiff: true}
	}
	return p.DiffResponse{HasChanges: len(diff) != 0, DetailedDiff: diff}, nil
}

func (r *Runtime) Configure(ctx context.Context, request p.ConfigureRequest) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Clear previous runtime state even for invalid/unknown reconfiguration.
	r.client, r.config, r.unknown = nil, Config{}, false
	checked, err := r.Check(ctx, p.CheckRequest{Inputs: request.Args})
	if err != nil {
		return err
	}
	r.inputs = checked.Inputs
	if len(checked.Failures) != 0 {
		var reasons []string
		for _, failure := range checked.Failures {
			reasons = append(reasons, failure.Property+": "+failure.Reason)
		}
		return errors.New("invalid provider configuration: " + strings.Join(reasons, "; "))
	}
	if checked.Inputs.HasComputed() {
		r.config, _, _ = decode(checked.Inputs)
		r.unknown = true
		return nil
	}
	config, _, _ := decode(checked.Inputs)
	options := config.options()
	options.Transport = r.transport
	client, err := management.New(options)
	if err != nil {
		return err
	}
	r.client, r.config = client, config
	return nil
}

func (c Config) options() management.Options {
	return management.Options{
		AccessToken: &c.AccessToken, Endpoint: &c.Endpoint, InsecureDevelopment: c.InsecureDevelopment,
		Timeout: time.Duration(c.RequestTimeoutSeconds * float64(time.Second)), MaxRetries: &c.MaxRetries,
		RetryMinDelay:            time.Duration(c.RetryMinDelayMilliseconds * float64(time.Millisecond)),
		RetryMaxDelay:            time.Duration(c.RetryMaxDelayMilliseconds * float64(time.Millisecond)),
		MaxConcurrentRequests:    &c.MaxConcurrentRequests,
		RequestsPerSecond:        &c.RequestsPerSecond,
		DefaultVariableBatchSize: &c.DefaultVariableBatchSize,
	}
}

func decode(inputs property.Map) (Config, property.Map, []p.CheckFailure) {
	var config Config
	var failures []p.CheckFailure
	fail := func(key, reason string) { failures = append(failures, p.CheckFailure{Property: key, Reason: reason}) }
	readString := func(key string, target *string, required bool) {
		value := inputs.Get(key)
		if value.IsComputed() {
			return
		}
		if value.IsNull() && !required {
			return
		}
		if value.IsNull() {
			fail(key, "set this property or its documented environment default")
			return
		}
		if !value.IsString() {
			fail(key, "must be a string")
			return
		}
		*target = value.AsString()
	}
	readString("accessToken", &config.AccessToken, true)
	readString("endpoint", &config.Endpoint, true)
	var credentialContext string
	readString("credentialContext", &credentialContext, true)
	if !inputs.Get("credentialContext").IsComputed() {
		value := CredentialContext(credentialContext)
		config.CredentialContext = &value
	}
	if value := inputs.Get("teamId"); !value.IsNull() && !value.IsComputed() {
		var teamID string
		readString("teamId", &teamID, false)
		if _, err := identity.ParseInteger(teamID); err != nil {
			fail("teamId", "must be a canonical nonnegative decimal int64 string")
		} else {
			config.TeamID = &teamID
		}
	}
	if value := inputs.Get("insecureDevelopment"); !value.IsComputed() {
		if value.IsString() {
			boolean, err := strconv.ParseBool(value.AsString())
			if err != nil {
				fail("insecureDevelopment", "must be a boolean")
			} else {
				value = property.New(boolean).WithSecret(value.IsSecret()).WithDependencies(value.Dependencies())
				inputs = inputs.Set("insecureDevelopment", value)
			}
		}
		if value.IsBool() {
			config.InsecureDevelopment = value.AsBool()
		} else if !value.IsString() {
			fail("insecureDevelopment", "must be a boolean")
		}
	}
	var retries, concurrent, batchSize float64
	numbers := []struct {
		key         string
		min, max    float64
		integer     bool
		destination *float64
	}{
		{"requestTimeoutSeconds", 0.001, 900, false, &config.RequestTimeoutSeconds},
		{"retryMinDelayMilliseconds", 1, 60000, false, &config.RetryMinDelayMilliseconds},
		{"retryMaxDelayMilliseconds", 1, 60000, false, &config.RetryMaxDelayMilliseconds},
		{"maxRetries", 0, 10, true, &retries},
		{"maxConcurrentRequests", 1, 64, true, &concurrent},
		{"requestsPerSecond", 0.1, 100, false, &config.RequestsPerSecond},
		{"defaultVariableBatchSize", 1, 50, true, &batchSize},
	}
	for _, field := range numbers {
		value := inputs.Get(field.key)
		if value.IsComputed() {
			continue
		}
		if value.IsString() {
			number, err := strconv.ParseFloat(value.AsString(), 64)
			if err != nil {
				fail(field.key, "must be a finite number within the documented bounds")
				continue
			}
			value = property.New(number).WithSecret(value.IsSecret()).WithDependencies(value.Dependencies())
			inputs = inputs.Set(field.key, value)
		}
		if !value.IsNumber() || math.IsNaN(value.AsNumber()) || math.IsInf(value.AsNumber(), 0) ||
			value.AsNumber() < field.min || value.AsNumber() > field.max ||
			(field.integer && math.Trunc(value.AsNumber()) != value.AsNumber()) {
			fail(field.key, "must be a finite number within the documented bounds")
			continue
		}
		*field.destination = value.AsNumber()
	}
	config.MaxRetries = int(retries)
	config.MaxConcurrentRequests = int(concurrent)
	config.DefaultVariableBatchSize = int(batchSize)
	if !inputs.Get("credentialContext").IsComputed() {
		switch *config.CredentialContext {
		case Unknown, PersonalAccessToken, TeamAccessToken, ProjectAccessToken, OAuth:
		default:
			fail("credentialContext", "must be a documented credential-family declaration")
		}
	}
	if len(failures) == 0 {
		// Validate known fields independently; these temporary stand-ins are
		// never returned or used to construct a client for unknown config.
		validation := config
		if inputs.Get("accessToken").IsComputed() {
			validation.AccessToken = "unresolved"
		}
		if inputs.Get("endpoint").IsComputed() {
			validation.Endpoint = management.DefaultEndpoint
		}
		if inputs.Get("insecureDevelopment").IsComputed() {
			validation.InsecureDevelopment = true
		}
		if inputs.Get("requestTimeoutSeconds").IsComputed() {
			validation.RequestTimeoutSeconds = 60
		}
		if inputs.Get("retryMinDelayMilliseconds").IsComputed() {
			validation.RetryMinDelayMilliseconds = 1
		}
		if inputs.Get("retryMaxDelayMilliseconds").IsComputed() {
			validation.RetryMaxDelayMilliseconds = 60000
		}
		if inputs.Get("maxConcurrentRequests").IsComputed() {
			validation.MaxConcurrentRequests = 5
		}
		if inputs.Get("requestsPerSecond").IsComputed() {
			validation.RequestsPerSecond = 5
		}
		if inputs.Get("defaultVariableBatchSize").IsComputed() {
			validation.DefaultVariableBatchSize = 1
		}
		if _, err := management.ResolveConfig(validation.options(), func(string) string { return "" }); err != nil {
			fail("", err.Error())
		}
	}
	return config, inputs, failures
}
