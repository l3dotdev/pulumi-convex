package management

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
)

func TestAdmissionBurstPacingAndOpenBodies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		var starts []time.Time
		client, err := New(Options{
			AccessToken: ptr("fixture"), Endpoint: ptr("https://fixture.invalid/v1"),
			MaxConcurrentRequests: ptr(3), RequestsPerSecond: ptr(float64(100)),
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				mu.Lock()
				starts = append(starts, time.Now())
				mu.Unlock()
				return &http.Response{StatusCode: 200, Body: io.NopCloser(http.NoBody)}, nil
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range 120 {
			wg.Go(func() {
				response, err := client.API.GetProjectByID(context.Background(), 1)
				if err != nil {
					t.Error(err)
					return
				}
				client.admission.mu.Lock()
				if client.admission.active > 3 {
					t.Error("open response bodies exceeded concurrency")
				}
				client.admission.mu.Unlock()
				time.Sleep(50 * time.Millisecond)
				_ = response.Body.Close()
				_ = response.Body.Close()
			})
		}
		wg.Wait()
		if len(starts) != 120 || client.admission.active != 0 || len(client.admission.queue) != 0 {
			t.Fatal("admission lost callers or leaked permits")
		}
		for i := 1; i < len(starts); i++ {
			if starts[i].Sub(starts[i-1]) < 10*time.Millisecond {
				t.Fatal("request starts were not paced")
			}
		}
	})
}

func TestAdmissionFIFOAndCanceledWaiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := newAdmission(1, 100)
		release, err := gate.acquire(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		canceled := make(chan error, 1)
		go func() { _, err := gate.acquire(ctx); canceled <- err }()
		synctest.Wait()
		order := make(chan int, 2)
		for i := range 2 {
			go func() {
				free, err := gate.acquire(context.Background())
				if err != nil {
					t.Error(err)
					return
				}
				order <- i
				free()
			}()
			synctest.Wait()
		}
		cancel()
		if !errors.Is(<-canceled, context.Canceled) {
			t.Fatal("queued cancellation was not preserved")
		}
		release()
		if <-order != 0 || <-order != 1 {
			t.Fatal("ready waiters were reordered")
		}
	})
}

func TestAdmissionBodylessErrorsAndIsolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, fail := range []bool{false, true} {
			client, err := New(Options{
				AccessToken: ptr("fixture"), MaxConcurrentRequests: ptr(1),
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if fail {
						return nil, errors.New("private transport")
					}
					return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			for range 3 {
				response, _ := client.API.GetProjectByID(context.Background(), 1)
				if response != nil {
					_ = response.Body.Close()
				}
			}
			if client.admission.active != 0 {
				t.Fatal("bodyless or failed request leaked a permit")
			}
			other, _ := New(Options{AccessToken: ptr("other")})
			if client.admission == other.admission {
				t.Fatal("providers share admission state")
			}
		}
	})
}

func TestAdmissionReleasedDuringReadBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		client, err := New(Options{
			AccessToken: ptr("fixture"), MaxConcurrentRequests: ptr(1),
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return &http.Response{StatusCode: 503, Body: io.NopCloser(http.NoBody)}, nil
				}
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}},
					Body: io.NopCloser(strings.NewReader(`{"id":1,"teamId":4,"teamSlug":"fixture","tags":[],"name":"fixture","slug":"fixture","createTime":100}`))}, nil
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		client.wait = func(ctx context.Context, delay time.Duration) error {
			if client.admission.active != 0 {
				t.Fatal("retry retained an active permit")
			}
			response, err := client.API.GetProjectByID(ctx, 2)
			if response != nil {
				_ = response.Body.Close()
			}
			return err
		}
		_, err = Call[api.ProjectResponse](context.Background(), client, "GET /projects/{project_id}",
			func(ctx context.Context, wire *api.Client) (*http.Response, error) {
				return wire.GetProjectByID(ctx, 1)
			})
		if err != nil || calls != 3 || client.admission.active != 0 {
			t.Fatalf("retry admission failed: calls=%d error=%v", calls, err)
		}
	})
}

func TestAdmissionSharedCooldownGuidance(t *testing.T) {
	for _, guidance := range []string{"2", "date", "", "invalid", "-1"} {
		t.Run(guidance, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				header := guidance
				minimum := 50 * time.Millisecond
				switch guidance {
				case "date":
					header = time.Now().Add(3 * time.Second).Format(http.TimeFormat)
					minimum = 3 * time.Second
				case "2":
					minimum = 2 * time.Second
				}
				var starts []time.Time
				client, err := New(Options{
					AccessToken: ptr("fixture"), RequestsPerSecond: ptr(float64(100)),
					Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
						starts = append(starts, time.Now())
						if len(starts) == 1 {
							return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {header}}, Body: http.NoBody}, nil
						}
						return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
					}),
				})
				if err != nil {
					t.Fatal(err)
				}
				for range 2 {
					response, err := client.API.GetProjectByID(context.Background(), 1)
					if err != nil {
						t.Fatal(err)
					}
					_ = response.Body.Close()
				}
				if starts[1].Sub(starts[0]) < minimum {
					t.Fatal("another request bypassed shared cooldown")
				}
			})
		})
	}
}

func TestAdmissionCooldownNeverShortensAndDeadlineWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := newAdmission(5, 100)
		gate.throttle("20", time.Millisecond, time.Second)
		initial := gate.cooldown
		gate.throttle("1", time.Millisecond, time.Second)
		if !gate.cooldown.Equal(initial) {
			t.Fatal("shorter response shortened shared guidance")
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		start := time.Now()
		_, err := gate.acquire(ctx)
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != time.Second || len(gate.queue) != 0 {
			t.Fatal("guidance was shortened or queue deadline was reset")
		}
		for _, guidance := range []string{"99999999999999999999999999", "9223372036854775807"} {
			delay, ok := serverRetryDelay(guidance, time.Now())
			if !ok || delay < time.Hour {
				t.Fatal("overflow guidance became permission for an early retry")
			}
		}
	})
}

func TestAdmissionCooldownWakesAndExtendsWaiters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := newAdmission(5, 100)
		start := time.Now()
		gate.throttle("3", time.Millisecond, time.Second)
		done := make(chan time.Time, 1)
		go func() {
			release, _ := gate.acquire(context.Background())
			done <- time.Now()
			release()
		}()
		synctest.Wait()
		time.Sleep(time.Second)
		gate.throttle("5", time.Millisecond, time.Second)
		if (<-done).Sub(start) != 6*time.Second {
			t.Fatal("waiting request did not observe extended cooldown")
		}
	})
}

func TestAdmissionRawRequestTimeoutIncludesQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		client, _ := New(Options{
			AccessToken: ptr("fixture"), Timeout: 10 * time.Millisecond,
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
			}),
		})
		first, err := client.API.GetProjectByID(context.Background(), 1)
		if err != nil {
			t.Fatal(err)
		}
		_ = first.Body.Close()
		response, err := client.API.GetProjectByID(context.Background(), 2)
		if response != nil {
			_ = response.Body.Close()
		}
		if !errors.Is(err, context.DeadlineExceeded) || calls != 1 || client.admission.active != 0 {
			t.Fatal("raw request timeout excluded queue admission")
		}
	})
}

func TestAdmissionMutationCancellationDispatchEvidence(t *testing.T) {
	for _, phase := range []string{"before", "queued", "dispatched"} {
		t.Run(phase, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				client, _ := New(Options{
					AccessToken: ptr("secret"), MaxConcurrentRequests: ptr(1),
					Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
						calls++
						cancel()
						return nil, context.Canceled
					}),
				})
				if phase == "before" {
					cancel()
				}
				if phase == "queued" {
					release, _ := client.admission.acquire(context.Background())
					defer release()
					go func() { time.Sleep(time.Millisecond); cancel() }()
				}
				_, err := Call[struct{}](ctx, client, "POST /projects/{project_id}/delete",
					func(ctx context.Context, wire *api.Client) (*http.Response, error) {
						return wire.DeleteProject(ctx, 1)
					})
				var failure *Failure
				sent := phase == "dispatched"
				if !errors.As(err, &failure) || !errors.Is(err, context.Canceled) ||
					failure.Uncertain != sent || calls != map[bool]int{false: 0, true: 1}[sent] ||
					strings.Contains(err.Error(), "secret") {
					t.Fatalf("wrong dispatch evidence: calls=%d error=%v", calls, err)
				}
				synctest.Wait()
				if phase != "queued" && client.admission.active != 0 {
					t.Fatal("cancellation leaked a permit")
				}
			})
		})
	}
}

func TestAdmissionThrottledMutationNeverReplays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		client, _ := New(Options{
			AccessToken: ptr("fixture"),
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"20"}}, Body: http.NoBody}, nil
			}),
		})
		_, err := Call[struct{}](context.Background(), client, "POST /projects/{project_id}/delete",
			func(ctx context.Context, wire *api.Client) (*http.Response, error) { return wire.DeleteProject(ctx, 1) })
		var failure *Failure
		if !errors.As(err, &failure) || failure.Kind != Throttled || calls != 1 || !client.admission.cooldown.After(time.Now()) {
			t.Fatal("throttled mutation replayed or failed to cool down shared admissions")
		}
	})
}
