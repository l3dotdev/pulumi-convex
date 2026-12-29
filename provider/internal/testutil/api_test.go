package testutil

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/management"
)

func TestStrictAPIRecordsRequests(t *testing.T) {
	t.Parallel()
	fixture := NewAPI(t)
	fixture.Handle(http.MethodPost, "/v1/projects/{id}/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "123" || r.Header.Get("Authorization") != "Bearer fixture-sentinel" {
			t.Error("request routing or credential mismatch")
		}
		w.WriteHeader(http.StatusOK)
	})
	client, err := management.New(fixture.Options("fixture-sentinel"))
	if err != nil {
		t.Fatal(err)
	}
	response, requestErr := client.API.DeleteProject(context.Background(), 123)
	_, err = management.Decode[struct{}]("POST /projects/{project_id}/delete", response, requestErr)
	if response != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	records := fixture.Records()
	if len(records) != 1 || records[0].Path != "/v1/projects/123/delete" ||
		records[0].Header.Get("Authorization") != "[redacted]" || fixture.WriteCount() != 1 {
		t.Fatal("fixture did not record/redact the request")
	}
	records[0].Header.Set("Authorization", "tampered")
	if fixture.Records()[0].Header.Get("Authorization") != "[redacted]" {
		t.Fatal("record snapshots were mutable")
	}
}

func TestUnregisteredRoutesFailInsteadOfSucceeding(t *testing.T) {
	t.Parallel()
	var failures atomic.Int32
	fixture := newAPI(t.Cleanup, func(string, ...any) { failures.Add(1) })
	fixture.Handle(http.MethodGet, "/v1/registered", func(w http.ResponseWriter, r *http.Request) {})
	for _, target := range []string{"/v1/unregistered", "/v1/registered/"} {
		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, fixture.server.URL+target, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := fixture.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != 500 {
			t.Fatal("unregistered request was not rejected")
		}
	}
	if failures.Load() != 2 || len(fixture.Records()) != 2 {
		t.Fatal("unregistered calls did not fail the fixture owner")
	}
}

func TestExternalHostsAreBlockedBeforeNetwork(t *testing.T) {
	t.Parallel()
	var failures, contacted atomic.Int32
	fixture := newAPI(t.Cleanup, func(string, ...any) { failures.Add(1) })
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { contacted.Add(1) }))
	defer external.Close()
	for _, target := range []string{external.URL, "https://api.convex.dev/v1/token_details"} {
		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := fixture.Client().Do(request)
		if response != nil {
			_ = response.Body.Close()
		}
		if err == nil {
			t.Fatal("external host was not blocked")
		}
	}
	if contacted.Load() != 0 || failures.Load() != 2 {
		t.Fatal("fixture transport contacted an external destination")
	}
}

func TestRedirectDoesNotContactDestination(t *testing.T) {
	t.Parallel()
	var failures, contacted atomic.Int32
	fixture := newAPI(t.Cleanup, func(string, ...any) { failures.Add(1) })
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { contacted.Add(1) }))
	defer external.Close()
	fixture.Handle(http.MethodGet, "/v1/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, external.URL+"/unregistered", http.StatusTemporaryRedirect)
	})
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, fixture.URL()+"/redirect", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := fixture.Client().Do(request)
	if response != nil {
		_ = response.Body.Close()
	}
	if err == nil || failures.Load() != 1 || contacted.Load() != 0 {
		t.Fatal("fixture redirect was not stopped")
	}
}

func TestBodyRecordingAndBounds(t *testing.T) {
	t.Parallel()
	var failures atomic.Int32
	fixture := newAPI(t.Cleanup, func(string, ...any) { failures.Add(1) })
	fixture.Handle(http.MethodPatch, "/v1/body", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != `{"name":"fixture"}` {
			t.Error("recording consumed the handler body")
		}
	})
	for _, body := range []string{`{"name":"fixture"}`, strings.Repeat("x", maximumRequestBytes+1)} {
		request, err := http.NewRequestWithContext(context.Background(), http.MethodPatch, fixture.URL()+"/body?q=1&q=2", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		response, err := fixture.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
	}
	records := fixture.Records()
	if failures.Load() != 1 || len(records) != 1 || records[0].RawQuery != "q=1&q=2" ||
		string(records[0].Body) != `{"name":"fixture"}` {
		t.Fatal("request body bound/recording failed")
	}
	records[0].Body[0] = 'x'
	if fixture.Records()[0].Body[0] != '{' {
		t.Fatal("body snapshots were mutable")
	}
}
