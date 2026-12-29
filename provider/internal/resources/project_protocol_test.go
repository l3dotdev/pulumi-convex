package resources_test

import (
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	convex "github.com/l3dev/pulumi-convex/provider/internal/provider"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/integration"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

const projectURN = resource.URN("urn:pulumi:test::fixtures::convex:index:Project::project")

func protocolServer(t *testing.T, fixture *testutil.API) integration.Server {
	t.Helper()
	provider, err := convex.New()
	if err != nil {
		t.Fatal(err)
	}
	server := testutil.Protocol(t, provider)
	if err := server.Configure(p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New("protocol-fixture-token"), "endpoint": property.New(fixture.URL()),
		"insecureDevelopment": property.New(true), "teamId": property.New("1"), "maxRetries": property.New(float64(0)),
	})}); err != nil {
		t.Fatal(err)
	}
	return server
}

func TestProjectProtocolUnknownsSecretsAndPreview(t *testing.T) {
	t.Parallel()
	fixture := testutil.NewAPI(t)
	server := protocolServer(t, fixture)
	checked, err := server.Check(p.CheckRequest{Urn: projectURN, Inputs: property.NewMap(map[string]property.Value{
		"name": property.New("Fixture").WithSecret(true), "teamId": property.New(property.Computed),
	})})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("teamId").IsComputed() ||
		!checked.Inputs.Get("name").IsSecret() {
		t.Fatalf("protocol check lost unknowns or secrecy: %v", err)
	}
	preview, err := server.Create(p.CreateRequest{Urn: projectURN, Properties: checked.Inputs, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Properties.Get("projectId").IsComputed() || preview.Properties.Get("projectId").IsSecret() ||
		!preview.Properties.Get("name").IsSecret() || len(fixture.Records()) != 0 {
		t.Fatal("preview dependencies/secrecy or mutation safety regressed")
	}
	if err := server.Configure(p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New("protocol-fixture-token"), "endpoint": property.New(fixture.URL()),
		"insecureDevelopment": property.New(true), "teamId": property.New(property.Computed),
	})}); err != nil {
		t.Fatal(err)
	}
	checked, err = server.Check(p.CheckRequest{Urn: projectURN, Inputs: property.NewMap(map[string]property.Value{
		"name": property.New("Fixture"),
	})})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("teamId").IsComputed() {
		t.Fatal("unknown provider team default was replaced by a known or stale value")
	}
}

func TestProjectProtocolPartialStateAndImport(t *testing.T) {
	t.Parallel()
	for _, stage := range []string{"patch", "read"} {
		t.Run(stage, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			var creates atomic.Int32
			var failing atomic.Bool
			failing.Store(true)
			var mutex sync.Mutex
			slug := "generated"
			project := func() map[string]any {
				mutex.Lock()
				defer mutex.Unlock()
				return map[string]any{"id": 123, "teamId": 1, "teamSlug": "team", "name": "Fixture", "slug": slug, "tags": []string{}, "createTime": 100}
			}
			reply := func(w http.ResponseWriter, value any) {
				w.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(w).Encode(value); err != nil {
					t.Error(err)
				}
			}
			fixture.Handle(http.MethodPost, "/v1/teams/1/create_project", func(w http.ResponseWriter, r *http.Request) {
				creates.Add(1)
				reply(w, map[string]any{"id": 123, "projectId": 123, "slug": "generated"})
			})
			fixture.Handle(http.MethodPatch, "/v1/projects/123", func(w http.ResponseWriter, r *http.Request) {
				if stage == "patch" && failing.Load() {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				mutex.Lock()
				slug = "wanted"
				mutex.Unlock()
				reply(w, project())
			})
			fixture.Handle(http.MethodGet, "/v1/projects/123", func(w http.ResponseWriter, r *http.Request) {
				if stage == "read" && failing.Load() {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				reply(w, project())
			})
			server := protocolServer(t, fixture)
			inputs := property.NewMap(map[string]property.Value{"name": property.New("Fixture")})
			if stage == "patch" {
				inputs = inputs.Set("slug", property.New("wanted"))
			}
			checked, err := server.Check(p.CheckRequest{Urn: projectURN, Inputs: inputs})
			if err != nil || len(checked.Failures) != 0 {
				t.Fatalf("Check: %v", err)
			}
			created, err := server.Create(p.CreateRequest{Urn: projectURN, Properties: checked.Inputs})
			if err == nil || created.PartialState == nil || created.ID != "123" ||
				created.Properties.Get("projectId").AsString() != "123" {
				t.Fatalf("protocol did not retain partial creation identity: %v", err)
			}
			failing.Store(false)
			updated, err := server.Update(p.UpdateRequest{Urn: projectURN, ID: created.ID, State: created.Properties, Inputs: checked.Inputs, OldInputs: checked.Inputs})
			if err != nil || updated.Properties.Get("createTime").IsNull() || creates.Load() != 1 {
				t.Fatalf("partial resource did not reconcile without another create: %v", err)
			}
			imported, err := server.Read(p.ReadRequest{Urn: projectURN, ID: created.ID})
			if err != nil || imported.ID != "123" || imported.Inputs.Get("name").AsString() != "Fixture" ||
				imported.Inputs.Get("teamId").AsString() != "1" {
				t.Fatalf("protocol import did not reconstruct inputs: %v", err)
			}
		})
	}
}
