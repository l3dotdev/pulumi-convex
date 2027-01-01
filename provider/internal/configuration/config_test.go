package configuration

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"testing"

	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	pschema "github.com/pulumi/pulumi/pkg/v3/codegen/schema"
	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func noEnvironment(string) string { return "" }

func fields(values map[string]property.Value) property.Map { return property.NewMap(values) }

func baseInputs() property.Map {
	return fields(map[string]property.Value{
		"accessToken": property.New("explicit-token-sentinel"),
		"endpoint":    property.New("https://fixture.invalid/v1"),
	})
}

func TestCheckConfigDefaultsAndPrecedence(t *testing.T) {
	t.Parallel()
	environment := map[string]string{
		"CONVEX_ACCESS_TOKEN": "environment-token-sentinel",
		"CONVEX_ENDPOINT":     "https://environment.invalid/v1",
		"CONVEX_TEAM_ID":      "9223372036854775807",
	}
	runtime := New(func(key string) string { return environment[key] })
	environment["CONVEX_ACCESS_TOKEN"] = "changed-after-provider-construction"
	provider := runtime.Wrap(p.Provider{})
	defaults, err := provider.CheckConfig(context.Background(), p.CheckRequest{})
	if err != nil || len(defaults.Failures) != 0 {
		t.Fatalf("default configuration: %v %v", err, defaults.Failures)
	}
	if defaults.Inputs.Get("accessToken").AsString() != "environment-token-sentinel" ||
		!defaults.Inputs.Get("accessToken").IsSecret() ||
		defaults.Inputs.Get("teamId").AsString() != "9223372036854775807" {
		t.Fatal("environment snapshot or secret classification lost")
	}
	explicit, err := provider.CheckConfig(context.Background(), p.CheckRequest{Inputs: baseInputs()})
	if err != nil || len(explicit.Failures) != 0 {
		t.Fatalf("explicit configuration: %v %v", err, explicit.Failures)
	}
	if explicit.Inputs.Get("accessToken").AsString() != "explicit-token-sentinel" ||
		explicit.Inputs.Get("endpoint").AsString() != "https://fixture.invalid/v1" {
		t.Fatal("explicit configuration did not override environment")
	}
	for key, expected := range map[string]float64{
		"requestTimeoutSeconds": 60, "maxRetries": 3,
		"retryMinDelayMilliseconds": 100, "retryMaxDelayMilliseconds": 5000,
		"maxConcurrentRequests": 5, "requestsPerSecond": 5, "defaultVariableBatchSize": 20,
	} {
		if explicit.Inputs.Get(key).AsNumber() != expected {
			t.Fatalf("incorrect default for %s", key)
		}
	}
	if explicit.Inputs.Get("insecureDevelopment").AsBool() ||
		explicit.Inputs.Get("credentialContext").AsString() != "unknown" {
		t.Fatal("unsafe configuration default")
	}
}

func TestConfigUnknownsNeverUseEnvironmentOrOldClient(t *testing.T) {
	t.Parallel()
	runtime := New(func(key string) string {
		if key == "CONVEX_ACCESS_TOKEN" {
			return "ambient-secret"
		}
		return ""
	})
	provider := runtime.Wrap(p.Provider{})
	if err := provider.Configure(context.Background(), p.ConfigureRequest{Args: baseInputs()}); err != nil {
		t.Fatal(err)
	}
	known, err := runtime.Client()
	if err != nil || known == nil {
		t.Fatal("known configuration did not construct a client")
	}
	for _, field := range []string{
		"accessToken", "endpoint", "teamId", "credentialContext", "requestTimeoutSeconds",
		"insecureDevelopment", "maxRetries", "retryMinDelayMilliseconds", "retryMaxDelayMilliseconds",
		"maxConcurrentRequests", "requestsPerSecond", "defaultVariableBatchSize",
	} {
		inputs := baseInputs().Set(field, property.New(property.Computed))
		checked, err := provider.CheckConfig(context.Background(), p.CheckRequest{Inputs: inputs})
		if err != nil || len(checked.Failures) != 0 {
			t.Fatalf("unknown %s rejected: %v %v", field, err, checked.Failures)
		}
		if !checked.Inputs.Get(field).IsComputed() {
			t.Fatalf("unknown %s was replaced with a known default", field)
		}
		if field == "accessToken" && !checked.Inputs.Get(field).IsSecret() {
			t.Fatal("unknown token lost secret classification")
		}
		if err := provider.Configure(context.Background(), p.ConfigureRequest{Args: checked.Inputs}); err != nil {
			t.Fatalf("unknown configuration rejected: %v", err)
		}
		if client, err := runtime.Client(); err == nil || client != nil {
			t.Fatal("unknown configuration used a fallback or stale client")
		}
	}
}

func TestInvalidConfigIsSafeAndDoesNotFallBack(t *testing.T) {
	t.Parallel()
	runtime := New(func(key string) string {
		if key == "CONVEX_ACCESS_TOKEN" {
			return "valid-environment-token"
		}
		return ""
	})
	provider := runtime.Wrap(p.Provider{})
	for _, fixture := range []struct {
		key   string
		value property.Value
	}{
		{"accessToken", property.New("")}, {"accessToken", property.New("sentinel secret")},
		{"accessToken", property.New(true)}, {"endpoint", property.New("https://user:sentinel-secret@host/v1")},
		{"endpoint", property.New("http://fixture.invalid/v1")}, {"endpoint", property.New("")},
		{"teamId", property.New("9223372036854775808")}, {"teamId", property.New("01")},
		{"teamId", property.New(float64(1))}, {"credentialContext", property.New("sentinel-secret")},
		{"maxRetries", property.New(float64(11))}, {"maxRetries", property.New(0.5)},
		{"requestTimeoutSeconds", property.New(float64(0))}, {"requestTimeoutSeconds", property.New("sentinel-secret")},
		{"retryMinDelayMilliseconds", property.New(float64(0))}, {"retryMaxDelayMilliseconds", property.New(float64(1))},
		{"insecureDevelopment", property.New("sentinel-secret")}, {"insecureDevelopment", property.New(float64(1))},
		{"maxConcurrentRequests", property.New(float64(0))}, {"maxConcurrentRequests", property.New(1.5)},
		{"maxConcurrentRequests", property.New(float64(65))}, {"requestsPerSecond", property.New(0.01)},
		{"requestsPerSecond", property.New(math.Inf(1))}, {"requestsPerSecond", property.New(math.NaN())},
		{"requestsPerSecond", property.New(float64(101))}, {"defaultVariableBatchSize", property.New(float64(0))},
		{"defaultVariableBatchSize", property.New(float64(51))}, {"defaultVariableBatchSize", property.New(1.5)},
	} {
		checked, err := provider.CheckConfig(context.Background(), p.CheckRequest{Inputs: baseInputs().Set(fixture.key, fixture.value)})
		if err != nil || len(checked.Failures) == 0 {
			t.Fatalf("invalid %s accepted: %v", fixture.key, err)
		}
		for _, failure := range checked.Failures {
			if strings.Contains(failure.Reason, "sentinel-secret") || strings.Contains(failure.Reason, "sentinel secret") {
				t.Fatal("configuration failure exposed input value")
			}
		}
		if err := provider.Configure(context.Background(), p.ConfigureRequest{Args: checked.Inputs}); err == nil ||
			strings.Contains(err.Error(), "sentinel-secret") {
			t.Fatalf("invalid configuration not rejected safely: %v", err)
		}
	}
	missing := New(noEnvironment)
	checked, err := missing.Check(context.Background(), p.CheckRequest{})
	if err != nil || len(checked.Failures) == 0 {
		t.Fatal("missing credentials were accepted")
	}
}

func TestLegacyConfigScalarStrings(t *testing.T) {
	t.Parallel()
	runtime := New(noEnvironment)
	inputs := baseInputs().
		Set("maxRetries", property.New("0")).
		Set("requestTimeoutSeconds", property.New("12.5")).
		Set("maxConcurrentRequests", property.New("2")).
		Set("requestsPerSecond", property.New("1.5")).
		Set("defaultVariableBatchSize", property.New("1")).
		Set("insecureDevelopment", property.New("true"))
	checked, err := runtime.Check(context.Background(), p.CheckRequest{Inputs: inputs})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("insecureDevelopment").IsBool() ||
		checked.Inputs.Get("maxRetries").AsNumber() != 0 || checked.Inputs.Get("requestTimeoutSeconds").AsNumber() != 12.5 {
		t.Fatalf("legacy scalar decoding: %v %v", err, checked.Failures)
	}
	if err := runtime.Configure(context.Background(), p.ConfigureRequest{Args: inputs}); err != nil {
		t.Fatal(err)
	}
	config := runtime.Config()
	if config.MaxRetries != 0 || config.RequestTimeoutSeconds != 12.5 ||
		config.MaxConcurrentRequests != 2 || config.RequestsPerSecond != 1.5 || config.DefaultVariableBatchSize != 1 {
		t.Fatal("checked runtime configuration was not retained")
	}
}

func TestConfigDiffAndContextRouting(t *testing.T) {
	t.Parallel()
	runtime := New(noEnvironment)
	provider := runtime.Wrap(p.Provider{Invoke: func(ctx context.Context, request p.InvokeRequest) (p.InvokeResponse, error) {
		if FromContext(ctx) != runtime {
			return p.InvokeResponse{}, errors.New("wrong runtime")
		}
		return p.InvokeResponse{}, nil
	}})
	checked, err := provider.CheckConfig(context.Background(), p.CheckRequest{Inputs: baseInputs()})
	if err != nil {
		t.Fatal(err)
	}
	diff, err := provider.DiffConfig(context.Background(), p.DiffRequest{State: checked.Inputs, Inputs: checked.Inputs})
	if err != nil || diff.HasChanges {
		t.Fatalf("no-op config diff: %v", err)
	}
	for _, fixture := range []struct {
		key   string
		value property.Value
		kind  p.DiffKind
	}{
		{"accessToken", property.New("rotated").WithSecret(true), p.UpdateReplace},
		{"endpoint", property.New("https://other.invalid/v1"), p.UpdateReplace},
		{"version", property.New("2.0.0"), p.Update},
		{"teamId", property.New("2"), p.AddReplace},
	} {
		diff, err := provider.DiffConfig(context.Background(), p.DiffRequest{State: checked.Inputs, Inputs: checked.Inputs.Set(fixture.key, fixture.value)})
		if err != nil || !diff.HasChanges || diff.DetailedDiff[fixture.key].Kind != fixture.kind {
			t.Fatalf("config diff for %s: %v", fixture.key, err)
		}
	}
	if _, err := provider.Invoke(context.Background(), p.InvokeRequest{}); err != nil {
		t.Fatal(err)
	}
	if FromContext(context.Background()) != nil {
		t.Fatal("runtime escaped its provider context")
	}
}

type recordingTransport struct{ calls int }

func (r *recordingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	r.calls++
	return nil, errors.New("unexpected request")
}

func TestConfigureDoesNotDiscoverCredentials(t *testing.T) {
	t.Parallel()
	runtime := New(noEnvironment)
	spy := &recordingTransport{}
	runtime.transport = spy
	for _, context := range []CredentialContext{Unknown, PersonalAccessToken, TeamAccessToken, ProjectAccessToken, OAuth} {
		inputs := baseInputs().Set("credentialContext", property.New(string(context)))
		if err := runtime.Configure(t.Context(), p.ConfigureRequest{Args: inputs}); err != nil {
			t.Fatal(err)
		}
	}
	if spy.calls != 0 {
		t.Fatal("configuration made a token-details or other network call")
	}
}

func TestConfigurationSchemaAndCredentialEnum(t *testing.T) {
	t.Parallel()
	var enumRegistered bool
	schema, err := infer.Config(&Config{}).GetSchema(func(_ tokens.Type, schema pschema.ComplexTypeSpec) bool {
		enumRegistered = enumRegistered || len(schema.Enum) == 5
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if !schema.InputProperties["accessToken"].Secret || schema.InputProperties["accessToken"].Description == "" ||
		!enumRegistered {
		t.Fatal("configuration schema lacks token secrecy, documentation, or credential context enum")
	}
	for _, field := range []string{"maxConcurrentRequests", "requestsPerSecond", "defaultVariableBatchSize"} {
		if schema.InputProperties[field].Description == "" {
			t.Fatalf("missing scheduling configuration schema: %s", field)
		}
	}
	runtime := New(noEnvironment)
	if _, err := runtime.Client(); err == nil {
		t.Fatal("unconfigured runtime returned a client")
	}
	inputs := baseInputs().Set("teamId", property.New("123"))
	if err := runtime.Configure(context.Background(), p.ConfigureRequest{Args: inputs}); err != nil {
		t.Fatal(err)
	}
	config := runtime.Config()
	*config.TeamID = "modified-copy"
	if *runtime.Config().TeamID != "123" {
		t.Fatal("caller could modify runtime configuration")
	}
	diff, err := runtime.Diff(context.Background(), p.DiffRequest{State: inputs, Inputs: inputs.Delete("teamId")})
	if err != nil || diff.DetailedDiff["teamId"].Kind != p.DeleteReplace {
		t.Fatal("removed team default did not replace provider configuration")
	}
}

func TestReconfigurationUsesIndependentClientSnapshot(t *testing.T) {
	t.Parallel()
	runtime := New(noEnvironment)
	if err := runtime.Configure(t.Context(), p.ConfigureRequest{Args: baseInputs()}); err != nil {
		t.Fatal(err)
	}
	first, err := runtime.Client()
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Configure(t.Context(), p.ConfigureRequest{
		Args: baseInputs().Set("accessToken", property.New("other-token")).Set("requestsPerSecond", property.New(float64(10))),
	}); err != nil {
		t.Fatal(err)
	}
	second, err := runtime.Client()
	if err != nil || first == second || runtime.Config().RequestsPerSecond != 10 {
		t.Fatal("reconfiguration reused the previous client's credentials or scheduling state")
	}
}
