//go:build engine

package engine

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/oapi-codegen/nullable"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type engineKeyService struct {
	mu               sync.Mutex
	records          []api.PlatformDeployKeyResponse
	secrets          map[string]int64
	creates, deletes int
	events           []string
	failCreateAt     int
}

func keyEngineFixture(t *testing.T, preview bool) (*testutil.API, *engineKeyService) {
	t.Helper()
	fixture := testutil.NewAPI(t)
	return fixture, attachKeyEngineFixture(t, fixture, preview)
}

func attachKeyEngineFixture(t *testing.T, fixture *testutil.API, preview bool) *engineKeyService {
	t.Helper()
	service := &engineKeyService{records: []api.PlatformDeployKeyResponse{}, secrets: map[string]int64{}}
	base, list, create, remove := "/v1/deployments/cloud/", "list_deploy_keys", "create_deploy_key", "delete_deploy_key"
	if preview {
		base, list, create, remove = "/v1/projects/1/", "list_preview_deploy_keys", "create_preview_deploy_key", "delete_preview_deploy_key"
	}
	reply := func(w http.ResponseWriter, value any) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(value); err != nil {
			t.Error(err)
		}
	}
	fixture.Handle(http.MethodGet, base+list, func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		if preview {
			if r.URL.Query().Get("includeManaged") != "true" {
				t.Error("engine key lookup excluded managed metadata")
			}
			reply(w, api.PlatformListPreviewDeployKeysResponse{Items: service.records})
		} else {
			reply(w, service.records)
		}
	})
	fixture.Handle(http.MethodPost, base+create, func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		var body api.PlatformCreateDeployKeyArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		for _, record := range service.records {
			if record.Name == body.Name {
				t.Error("engine key replacement created a conflicting fixed name")
				w.WriteHeader(http.StatusConflict)
				return
			}
		}
		service.creates++
		id := int64(service.creates)
		secret := fmt.Sprintf("prod:cloud|engine-key-secret-%d", service.creates)
		field := "deployKey"
		if preview {
			secret = fmt.Sprintf("preview:team:project|engine-key-secret-%d", service.creates)
			field = "previewDeployKey"
		}
		service.records = append(service.records, api.PlatformDeployKeyResponse{ID: id, Name: body.Name, CreationTime: 100,
			ExpiresAt: body.ExpiresAt, AllowedActions: []api.PlatformDeployKeyResponseAllowedActions{api.PlatformDeployKeyResponseAllowedActionsDeploymentDeploy}})
		service.secrets[secret] = id
		service.events = append(service.events, fmt.Sprintf("create/%d", id))
		if service.failCreateAt == service.creates {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		reply(w, map[string]string{field: secret})
	})
	fixture.Handle(http.MethodPost, base+remove, func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		var body api.PlatformDeleteDeployKeyArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		index := -1
		if id, found := service.secrets[body.ID]; found {
			index = slices.IndexFunc(service.records, func(record api.PlatformDeployKeyResponse) bool { return record.ID == id })
		} else {
			for position, record := range service.records {
				if record.Name == body.ID {
					if index >= 0 {
						t.Error("engine submitted an ambiguous imported-key selector")
						w.WriteHeader(http.StatusConflict)
						return
					}
					index = position
				}
			}
		}
		if index < 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		service.events = append(service.events, fmt.Sprintf("delete/%d", service.records[index].ID))
		service.records = slices.Delete(service.records, index, index+1)
		service.deletes++
		w.WriteHeader(http.StatusOK)
	})
	return service
}

type fixtureKey struct {
	pulumi.CustomResourceState
	DeployKey        pulumi.StringPtrOutput `pulumi:"deployKey"`
	PreviewDeployKey pulumi.StringPtrOutput `pulumi:"previewDeployKey"`
}

func keyProgram(endpoint string, preview bool, args pulumi.Map, options ...pulumi.ResourceOption) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "fixture-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint),
			"credentialContext": pulumi.String("personalAccessToken"), "insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(0),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		token := "convex:index:DeployKey"
		if preview {
			token = "convex:index:PreviewDeployKey"
		}
		var key fixtureKey
		opts := append([]pulumi.ResourceOption{pulumi.Provider(&provider), pulumi.Version(version.Version)}, options...)
		if err := ctx.RegisterResource(token, "fixture-key", args, &key, opts...); err != nil {
			return err
		}
		ctx.Export("keyId", key.ID())
		if preview {
			ctx.Export("key", key.PreviewDeployKey)
		} else {
			ctx.Export("key", key.DeployKey)
		}
		return nil
	}
}

func TestOwnedKeysEngineLifecycleRotationAndMetadataImport(t *testing.T) {
	for _, test := range []struct{ preview, fixed bool }{{false, false}, {false, true}, {true, false}, {true, true}} {
		preview, fixed := test.preview, test.fixed
		label, token, field := "deploy", "convex:index:DeployKey", "deployKey"
		if preview {
			label, token, field = "preview", "convex:index:PreviewDeployKey", "previewDeployKey"
		}
		if fixed {
			label += "/fixed"
		} else {
			label += "/generated"
		}
		t.Run(label, func(t *testing.T) {
			fixture, remote := keyEngineFixture(t, preview)
			args := pulumi.Map{"deploymentName": pulumi.String("cloud")}
			scope := "v1/deploy-key/cloud/"
			if preview {
				args = pulumi.Map{"projectId": pulumi.String("1")}
				scope = "v1/preview-key/1/"
			}
			args["expiration"] = pulumi.Map{"mode": pulumi.String("at"), "at": pulumi.Float64(4102444800000)}
			if fixed {
				args["name"] = pulumi.String("fixed-name")
			}
			harness := newHarness(t, fixture, keyProgram(fixture.URL(), preview, args))
			planned, err := harness.stack.Preview(t.Context())
			if err != nil || fixture.WriteCount() != 0 {
				t.Fatalf("engine key preview failed or mutated API: %v", err)
			}
			created, err := harness.stack.Up(t.Context())
			if err != nil || created.Outputs["keyId"].Value != scope+"1" || !created.Outputs["key"].Secret {
				t.Fatalf("engine key create lost identity/secrecy: %v", err)
			}
			assertEncryptedCredential(t, harness, token, scope+"1", field, "engine-key-secret-")
			before := fixture.WriteCount()
			if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
				t.Fatal("unchanged key apply minted another credential")
			}
			if _, err := harness.stack.Refresh(t.Context()); err != nil || fixture.WriteCount() != before {
				t.Fatal("key refresh mutated API")
			}
			refreshed, err := harness.stack.Up(t.Context())
			if err != nil || fixture.WriteCount() != before || refreshed.Outputs["key"].Value != created.Outputs["key"].Value || !refreshed.Outputs["key"].Secret {
				t.Fatal("key refresh lost retained secret or convergence")
			}
			args["rotationTrigger"] = pulumi.String("rotate")
			args["expiration"] = pulumi.Map{"mode": pulumi.String("never")}
			harness.stack.Workspace().SetProgram(keyProgram(fixture.URL(), preview, args))
			if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != before {
				t.Fatal("key rotation preview mutated API")
			}
			rotated, err := harness.stack.Up(t.Context())
			if err != nil || rotated.Outputs["keyId"].Value != scope+"2" || !rotated.Outputs["key"].Secret {
				t.Fatalf("engine key rotation failed: %v", err)
			}
			remote.mu.Lock()
			createAt, deleteAt := slices.Index(remote.events, "create/2"), slices.Index(remote.events, "delete/1")
			if len(remote.records) != 1 || !remote.records[0].ExpiresAt.IsNull() {
				t.Error("key expiration replacement did not clear expiry explicitly")
			}
			remote.mu.Unlock()
			if createAt < 0 || deleteAt < 0 || fixed && deleteAt > createAt || !fixed && createAt > deleteAt {
				t.Fatal("key replacement ordering did not respect fixed/generated names")
			}
			assertEncryptedCredential(t, harness, token, scope+"2", field, "engine-key-secret-")
			before = fixture.WriteCount()
			if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
				t.Fatal("unchanged rotation trigger reminted a key")
			}
			if _, err := harness.stack.Destroy(t.Context()); err != nil {
				t.Fatal(err)
			}
			remote.mu.Lock()
			if len(remote.records) != 0 {
				t.Error("engine key destroy retained owned credentials")
			}
			remote.records = []api.PlatformDeployKeyResponse{{ID: 9, Name: "imported", CreationTime: 100, ExpiresAt: nullable.NewNullableWithValue(int64(1)), AllowedActions: []api.PlatformDeployKeyResponseAllowedActions{}}}
			remote.mu.Unlock()
			args["name"] = pulumi.String("imported")
			delete(args, "rotationTrigger")
			delete(args, "expiration")
			before = fixture.WriteCount()
			harness.stack.Workspace().SetProgram(keyProgram(fixture.URL(), preview, args, pulumi.Import(pulumi.ID(scope+"9")), pulumi.Protect(false)))
			imported, err := harness.stack.Up(t.Context())
			if err != nil || fixture.WriteCount() != before || imported.Outputs["key"].Value != nil {
				t.Fatalf("engine metadata-only import minted or fabricated a key: %v", err)
			}
			harness.stack.Workspace().SetProgram(keyProgram(fixture.URL(), preview, args))
			if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
				t.Fatal("imported key apply did not converge")
			}
			if _, err := harness.stack.Destroy(t.Context()); err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{planned.StdOut, planned.StdErr, created.StdOut, created.StdErr, refreshed.StdOut, refreshed.StdErr, rotated.StdOut, rotated.StdErr, imported.StdOut, imported.StdErr} {
				if strings.Contains(text, "engine-key-secret-") {
					t.Fatal("engine key diagnostics exposed credential material")
				}
			}
		})
	}
}
