package management

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
)

func TestThrottledReadRetriesWithGuidance(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) <= 2 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":1,"teamId":4,"teamSlug":"fixture","tags":[],"name":"fixture","slug":"fixture","createTime":100}`)
	}))
	defer server.Close()
	client, err := New(Options{AccessToken: ptr("bootstrap"), Endpoint: ptr(server.URL + "/v1"), InsecureDevelopment: true})
	if err != nil {
		t.Fatal(err)
	}
	var waits []time.Duration
	client.wait = func(_ context.Context, delay time.Duration) error {
		waits = append(waits, delay)
		return nil
	}
	project, err := Call[api.ProjectResponse](context.Background(), client, "GET /projects/{project_id}",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.GetProjectByID(ctx, 1)
		})
	if err != nil || project.ID != 1 || calls.Load() != 3 || len(waits) != 2 {
		t.Fatalf("throttled read: calls=%d waits=%d error=%v", calls.Load(), len(waits), err)
	}
	for _, delay := range waits {
		if delay < 2*time.Second || delay > client.config.retryMax {
			t.Fatalf("invalid guided delay: %v", delay)
		}
	}
}

func TestAmbiguousMutationsNeverReplay(t *testing.T) {
	t.Parallel()
	for _, key := range []string{
		"POST /teams/{team_id}/create_project",
		"POST /deployments/{deployment_name}/mint_ai_gateway_jwt",
		"POST /teams/{team_id}/create_access_token",
		"POST /projects/{project_id}/delete",
	} {
		for _, transportFailure := range []bool{true, false} {
			var calls int
			client, err := New(Options{
				AccessToken: ptr("bootstrap"), Endpoint: ptr("https://fixture.invalid/v1"),
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					if r.Header.Get("Idempotency-Key") != "" {
						t.Error("mutation replay header reached transport")
					}
					if transportFailure {
						return nil, errors.New("lost response sentinel-secret")
					}
					return &http.Response{StatusCode: 503, Body: io.NopCloser(http.NoBody)}, nil
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			operation, err := lookupOperation(key)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Call[struct{}](context.Background(), client, key,
				func(ctx context.Context, wire *api.Client) (*http.Response, error) {
					// Use a matching concrete fixture path for each catalog key.
					path := operation.Path
					for _, pair := range [][2]string{{"{team_id}", "1"}, {"{project_id}", "2"}, {"{deployment_name}", "fixture-cloud"}} {
						path = strings.ReplaceAll(path, pair[0], pair[1])
					}
					request, err := http.NewRequestWithContext(ctx, operation.Method, strings.TrimRight(wire.Server, "/")+path, nil)
					if err != nil {
						return nil, err
					}
					request.Header.Set("Idempotency-Key", "must-not-enable-replay")
					return wire.Client.Do(request)
				})
			var failure *Failure
			if calls != 1 || !errors.As(err, &failure) || !failure.Uncertain {
				t.Fatalf("mutation replay/uncertainty: calls=%d error=%v", calls, err)
			}
		}
	}
}

func TestReadRetryBoundsAndCancellation(t *testing.T) {
	t.Parallel()
	for _, retries := range []int{0, 2} {
		var calls int
		client, err := New(Options{
			AccessToken: ptr("bootstrap"), Endpoint: ptr("https://fixture.invalid/v1"), MaxRetries: ptr(retries),
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				return nil, errors.New("temporary network failure")
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		client.wait = func(context.Context, time.Duration) error { return nil }
		_, err = Call[api.ProjectResponse](context.Background(), client, "GET /projects/{project_id}",
			func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.GetProjectByID(ctx, 1)
			})
		if err == nil || calls != retries+1 {
			t.Fatalf("retry bound: calls=%d expected=%d error=%v", calls, retries+1, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	client, err := New(Options{
		AccessToken: ptr("bootstrap"), Endpoint: ptr("https://fixture.invalid/v1"),
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return nil, errors.New("temporary network failure")
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	var waits int
	client.wait = func(ctx context.Context, delay time.Duration) error {
		waits++
		cancel()
		return waitForRetry(ctx, time.Hour)
	}
	_, err = Call[api.ProjectResponse](ctx, client, "GET /projects/{project_id}",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.GetProjectByID(ctx, 1)
		})
	if !errors.Is(err, context.Canceled) || waits != 1 {
		t.Fatalf("backoff cancellation: waits=%d error=%v", waits, err)
	}
}

func TestLogicalDeadlineStopsRequest(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	client, err := New(Options{
		AccessToken: ptr("bootstrap"), Endpoint: ptr("https://fixture.invalid/v1"), Timeout: 10 * time.Millisecond,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			<-r.Context().Done()
			return nil, r.Context().Err()
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Call[api.ProjectResponse](context.Background(), client, "GET /projects/{project_id}",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.GetProjectByID(ctx, 1)
		})
	if !errors.Is(err, context.DeadlineExceeded) || calls.Load() != 1 {
		t.Fatalf("deadline: calls=%d error=%v", calls.Load(), err)
	}
}

func TestRetryDelayBounds(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC().Truncate(time.Second)
	for _, guidance := range []string{"", "invalid", "-1", "0", "2", now.Add(3 * time.Second).Format(http.TimeFormat)} {
		delay, allowed := retryDelay(3, guidance, now, 100*time.Millisecond, 5*time.Second)
		if !allowed || delay < 400*time.Millisecond || delay > 5*time.Second {
			t.Fatalf("bad delay for %q: %v", guidance, delay)
		}
	}
	for _, guidance := range []string{"1000", "99999999999999999999999999", now.Add(time.Hour).Format(http.TimeFormat)} {
		if _, allowed := retryDelay(0, guidance, now, time.Millisecond, time.Second); allowed {
			t.Fatal("server guidance shortened to local maximum")
		}
	}
}

func TestTerminalReadsAndPreCanceledCalls(t *testing.T) {
	t.Parallel()
	for _, status := range []int{400, 401, 403, 404, 409, 501} {
		var calls int
		client, err := New(Options{
			AccessToken: ptr("bootstrap"), Endpoint: ptr("https://fixture.invalid/v1"),
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: status, Body: http.NoBody}, nil
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		send := func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.GetProjectByID(ctx, 1)
		}
		if _, err := Call[api.ProjectResponse](context.Background(), client, "GET /projects/{project_id}", send); err == nil || calls != 1 {
			t.Fatalf("terminal status %d replayed: calls=%d error=%v", status, calls, err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := Call[api.ProjectResponse](ctx, client, "GET /projects/{project_id}", send); !errors.Is(err, context.Canceled) || calls != 1 {
			t.Fatalf("pre-canceled call sent: calls=%d error=%v", calls, err)
		}
	}
}

func TestRetryPolicyCannotReplayDifferentOperation(t *testing.T) {
	t.Parallel()
	var calls int
	client, err := New(Options{
		AccessToken: ptr("bootstrap"), Endpoint: ptr("https://fixture.invalid/v1"),
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			return nil, errors.New("must never reach transport")
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Call[struct{}](context.Background(), client, "GET /projects/{project_id}",
		func(ctx context.Context, wire *api.Client) (*http.Response, error) { return wire.DeleteProject(ctx, 1) })
	if err == nil || calls != 0 {
		t.Fatalf("wrong operation reached transport: calls=%d error=%v", calls, err)
	}
}
