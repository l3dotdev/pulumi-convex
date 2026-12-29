package management

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func ptr[T any](value T) *T { return &value }

func TestConfigurationPrecedence(t *testing.T) {
	t.Parallel()
	lookup := func(key string) string {
		return map[string]string{
			"CONVEX_ACCESS_TOKEN": "environment-sentinel",
			"CONVEX_ENDPOINT":     "https://environment.invalid/v1",
		}[key]
	}
	explicit, err := ResolveConfig(Options{
		AccessToken: ptr("explicit-sentinel"), Endpoint: ptr("https://explicit.invalid/api"),
	}, lookup)
	if err != nil || explicit.accessToken != "explicit-sentinel" || explicit.endpoint.Host != "explicit.invalid" {
		t.Fatalf("explicit configuration not selected: %v", err)
	}
	environment, err := ResolveConfig(Options{}, lookup)
	if err != nil || environment.accessToken != "environment-sentinel" || environment.endpoint.Host != "environment.invalid" {
		t.Fatalf("environment configuration not selected: %v", err)
	}
	defaults, err := ResolveConfig(Options{AccessToken: ptr("token")}, func(string) string { return "" })
	if err != nil || defaults.endpoint.String() != DefaultEndpoint || defaults.timeout != time.Minute {
		t.Fatalf("incorrect defaults: %v", err)
	}
	if _, err := ResolveConfig(Options{AccessToken: ptr("")}, lookup); err == nil {
		t.Fatal("explicit empty token fell back to environment")
	}
	if _, err := ResolveConfig(Options{Endpoint: ptr("")}, lookup); err == nil {
		t.Fatal("explicit empty endpoint fell back to environment")
	}
}

func TestConfigurationRejections(t *testing.T) {
	t.Parallel()
	for _, endpoint := range []string{
		"", "/v1", "ftp://host/v1", "http://host/v1", "https://user:secret@host/v1",
		"https://host/v1?token=secret", "https://host/v1?", "https://host/v1#",
		"https://host/v1/../secret", "https://host/v1//other", "https://host/%2fother",
		"https://host:invalid/v1", "https://host/path with spaces", "https://host\\evil/v1",
	} {
		if _, err := ResolveConfig(Options{AccessToken: ptr("token"), Endpoint: ptr(endpoint)}, func(string) string { return "" }); err == nil {
			t.Errorf("accepted invalid endpoint %q", endpoint)
		}
	}
	for _, token := range []string{"", "has space", "has\nnewline", "has\tcontrol"} {
		if _, err := ResolveConfig(Options{AccessToken: ptr(token)}, func(string) string { return "" }); err == nil {
			t.Error("accepted empty/unsafe token")
		}
	}
	for _, timeout := range []time.Duration{-1, time.Nanosecond, time.Hour} {
		if _, err := ResolveConfig(Options{AccessToken: ptr("token"), Timeout: timeout}, func(string) string { return "" }); err == nil {
			t.Error("accepted unsafe timeout")
		}
	}
	for _, options := range []Options{
		{MaxRetries: ptr(-1)}, {MaxRetries: ptr(11)},
		{RetryMinDelay: -time.Second}, {RetryMaxDelay: time.Hour},
		{RetryMinDelay: time.Second, RetryMaxDelay: time.Millisecond},
	} {
		options.AccessToken = ptr("token")
		if _, err := ResolveConfig(options, func(string) string { return "" }); err == nil {
			t.Fatal("unsafe retry settings accepted")
		}
	}
}

func TestConcurrentProviderIsolation(t *testing.T) {
	t.Parallel()
	var requests atomic.Int32
	var wait sync.WaitGroup
	for _, token := range []string{"first-token", "second-token"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			if r.Header.Get("Authorization") != "Bearer "+token || r.URL.Path != "/v1/projects/123" {
				t.Error("wrong provider credential or endpoint")
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()
		client, err := New(Options{AccessToken: ptr(token), Endpoint: ptr(server.URL + "/v1"), InsecureDevelopment: true})
		if err != nil {
			t.Fatal(err)
		}
		for range 10 {
			wait.Go(func() {
				response, err := client.API.GetProjectByID(context.Background(), 123)
				if err != nil {
					t.Error(err)
					return
				}
				_ = response.Body.Close()
			})
		}
	}
	wait.Wait()
	if requests.Load() != 20 {
		t.Fatalf("got %d requests", requests.Load())
	}
}

func TestRedirectNeverForwardsCredentials(t *testing.T) {
	t.Parallel()
	var received atomic.Int32
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
	}))
	defer destination.Close()
	for _, status := range []int{301, 302, 303, 307, 308} {
		source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, destination.URL+"/stolen", status)
		}))
		client, err := New(Options{AccessToken: ptr("redirect-sentinel"), Endpoint: ptr(source.URL), InsecureDevelopment: true})
		if err != nil {
			t.Fatal(err)
		}
		response, err := client.API.GetProjectByID(context.Background(), 1)
		if response != nil {
			_ = response.Body.Close()
		}
		source.Close()
		if err == nil || strings.Contains(err.Error(), "redirect-sentinel") {
			t.Fatalf("redirect not rejected safely: %v", err)
		}
	}
	if received.Load() != 0 {
		t.Fatal("cross-origin redirect destination contacted")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRequestBoundaryAndSecretSafeTransport(t *testing.T) {
	t.Parallel()
	var calls int
	client, err := New(Options{
		AccessToken: ptr("secret"), Endpoint: ptr("https://fixture.invalid/v1"),
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Header.Get("Authorization") != "Bearer secret" {
				t.Error("authentication was not overwritten by the provider")
			}
			return nil, errors.New("transport-secret")
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"https://other.invalid/v1/projects", "http://fixture.invalid/v1/projects",
		"https://fixture.invalid:444/v1/projects", "https://fixture.invalid/v10/projects",
		"https://fixture.invalid/v1/../private", "https://fixture.invalid/v1/%2e%2e/private",
		"https://fixture.invalid/v1/%2fprivate", "https://user:secret@fixture.invalid/v1/projects",
	} {
		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := client.Do(request)
		if response != nil {
			_ = response.Body.Close()
		}
		if err == nil {
			t.Errorf("boundary accepted %q", target)
		}
	}
	response, err := client.Do(nil)
	if response != nil {
		_ = response.Body.Close()
	}
	if err == nil || calls != 0 {
		t.Fatalf("boundary guard failed, calls=%d", calls)
	}
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://fixture.invalid/v1/projects?secret=query-sentinel", nil)
	request.Header.Set("Authorization", "untrusted-editor")
	response, err = client.Do(request)
	if response != nil {
		_ = response.Body.Close()
	}
	if err == nil || strings.Contains(err.Error(), "transport-secret") || strings.Contains(err.Error(), "query-sentinel") {
		t.Fatalf("raw transport error exposed: %v", err)
	}
	if request.Header.Get("Authorization") != "untrusted-editor" {
		t.Fatal("caller request was mutated")
	}
	request.Host = "untrusted.invalid"
	response, err = client.Do(request)
	if response != nil {
		_ = response.Body.Close()
	}
	if err == nil || calls != 1 {
		t.Fatal("Host override reached the transport")
	}
}

func TestTLSAndCancellation(t *testing.T) {
	t.Parallel()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "{}")
	}))
	defer server.Close()
	client, err := New(Options{AccessToken: ptr("tls-token"), Endpoint: ptr(server.URL + "/v1"), Transport: server.Client().Transport})
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.API.GetProjectByID(context.Background(), 123)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	response, err = client.API.GetProjectByID(ctx, 123)
	if response != nil {
		_ = response.Body.Close()
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation not preserved: %v", err)
	}
}
