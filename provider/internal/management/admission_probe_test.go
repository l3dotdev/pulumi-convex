package management_test

import (
	"context"
	"io"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
)

type probeRoundTripper func(*http.Request) (*http.Response, error)

func (f probeRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAdmissionProbeBulkLimitsAndCanceledQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		probe := &testutil.RequestProbe{Transport: probeRoundTripper(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(http.NoBody)}, nil
		})}
		token, endpoint, concurrent, rate := "fixture", "https://fixture.invalid/v1", 3, float64(100)
		client, err := management.New(management.Options{
			AccessToken: &token, Endpoint: &endpoint, MaxConcurrentRequests: &concurrent,
			RequestsPerSecond: &rate, Transport: probe,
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
				time.Sleep(40 * time.Millisecond)
				_ = response.Body.Close()
			})
		}
		synctest.Wait()
		ctx, cancel := context.WithCancel(context.Background())
		canceled := make(chan error, 1)
		go func() {
			response, err := client.API.GetProjectByID(ctx, 2)
			if response != nil {
				_ = response.Body.Close()
			}
			canceled <- err
		}()
		synctest.Wait()
		cancel()
		if err := <-canceled; err == nil {
			t.Fatal("queued cancellation was not reported")
		}
		wg.Wait()
		phases, open, peak := probe.Snapshot()
		if len(phases) != 120 || open != 0 || peak != 3 {
			t.Fatalf("bulk instrumentation found wrong limits/dispatch count: requests=%d open=%d peak=%d", len(phases), open, peak)
		}
		for index, phase := range phases {
			if phase.Closed.IsZero() || phase.Closed.Sub(phase.Started) != 40*time.Millisecond {
				t.Fatal("open-body instrumentation lost a response phase")
			}
			if index > 0 && phase.Started.Sub(phases[index-1].Started) < 10*time.Millisecond {
				t.Fatal("instrumented burst exceeded its paced request rate")
			}
		}
	})
}
