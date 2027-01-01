package testutil

import (
	"context"
	"io"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

type probeTransport func(*http.Request) (*http.Response, error)

func (f probeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRequestProbeControlledPhases(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		probe := &RequestProbe{Transport: probeTransport(func(r *http.Request) (*http.Response, error) {
			time.Sleep(time.Second)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(http.NoBody)}, nil
		})}
		request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://fixture.invalid", nil)
		first, _ := probe.RoundTrip(request)
		second, _ := probe.RoundTrip(request)
		phases, open, peak := probe.Snapshot()
		if open != 2 || peak != 2 || phases[1].Started.Sub(phases[0].Started) != time.Second ||
			phases[0].Headers.Sub(phases[0].Started) != time.Second || !phases[0].Closed.IsZero() {
			t.Fatal("instrumentation lost request pacing or open response bodies")
		}
		_ = first.Body.Close()
		_ = first.Body.Close()
		_ = second.Body.Close()
		_, open, _ = probe.Snapshot()
		if open != 0 {
			t.Fatal("instrumentation did not release bodies exactly once")
		}
	})
}

func TestRequestProbeDispatchCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		probe := &RequestProbe{Transport: probeTransport(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})}
		ctx, cancel := context.WithCancel(context.Background())
		// Canceled queued work must not call the transport at all.
		cancel()
		phases, _, _ := probe.Snapshot()
		if ctx.Err() == nil || len(phases) != 0 {
			t.Fatal("unsent phase is not distinguishable")
		}
		ctx, cancel = context.WithCancel(context.Background())
		request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://fixture.invalid", nil)
		done := make(chan struct{})
		go func() {
			response, _ := probe.RoundTrip(request)
			if response != nil {
				_ = response.Body.Close()
			}
			close(done)
		}()
		synctest.Wait()
		phases, open, _ := probe.Snapshot()
		if len(phases) != 1 || open != 1 || !phases[0].Headers.IsZero() {
			t.Fatal("in-flight phase was not observed")
		}
		cancel()
		<-done
		_, open, _ = probe.Snapshot()
		if open != 0 {
			t.Fatal("canceled transport did not complete its phase")
		}
	})
}
