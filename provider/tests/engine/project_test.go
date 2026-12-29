//go:build engine

package engine

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
)

func TestProjectEngineLifecycle(t *testing.T) {
	fixture := testutil.NewAPI(t)
	var exists atomic.Bool
	reply := func(w http.ResponseWriter, value any) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(value); err != nil {
			t.Error(err)
		}
	}
	fixture.Handle(http.MethodPost, "/v1/teams/1/create_project", func(w http.ResponseWriter, r *http.Request) {
		exists.Store(true)
		reply(w, map[string]any{"id": 123, "projectId": 123, "slug": "fixture"})
	})
	fixture.Handle(http.MethodGet, "/v1/projects/123", func(w http.ResponseWriter, r *http.Request) {
		if !exists.Load() {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		reply(w, map[string]any{"id": 123, "teamId": 1, "teamSlug": "team", "name": "Fixture", "slug": "fixture", "tags": []string{}, "createTime": 100})
	})
	fixture.Handle(http.MethodPost, "/v1/projects/123/delete", func(w http.ResponseWriter, r *http.Request) {
		if !exists.Swap(false) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	harness := newHarness(t, fixture, projectProgram(fixture.URL(), "Fixture"))
	if _, err := harness.stack.Preview(t.Context()); err != nil {
		t.Fatalf("preview: %v", err)
	}
	if fixture.WriteCount() != 0 {
		t.Fatal("engine preview mutated Management API")
	}
	up, err := harness.stack.Up(t.Context())
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	assertNoSecret(t, up.StdOut, up.StdErr)
	if up.Outputs["projectId"].Value != "123" || !exists.Load() {
		t.Fatal("engine update did not persist the authoritative project ID")
	}
	if _, err := harness.stack.Refresh(t.Context()); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if _, err := harness.stack.Destroy(t.Context()); err != nil {
		t.Fatalf("destroy: %v", err)
	}
	if exists.Load() {
		t.Fatal("engine destroy did not delete the project")
	}
}

func TestEngineDoesNotAcquireMissingPlugin(t *testing.T) {
	fixture := testutil.NewAPI(t)
	harness := newHarness(t, fixture, projectProgram(fixture.URL(), "Fixture"))
	held := filepath.Join(harness.root, "held local plugin")
	if err := os.Rename(harness.pluginDirectory, held); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Rename(held, harness.pluginDirectory); err != nil {
			t.Error(err)
		}
	})
	if _, err := harness.stack.Preview(t.Context()); err == nil {
		t.Fatal("preview unexpectedly found/acquired a plugin outside the private fixture home")
	}
	if len(fixture.Records()) != 0 {
		t.Fatal("missing plugin triggered network lookup or management requests")
	}
}
