package resources_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	convex "github.com/l3dev/pulumi-convex/provider/internal/provider"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/integration"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

type keyProtocolFixture struct {
	mu                                     sync.Mutex
	records                                []api.PlatformDeployKeyResponse
	creates, deletes, reads                int
	readStatus, createStatus, deleteStatus int
	failAfterCreate, ambiguousAfterCreate  bool
	createBody                             map[string]json.RawMessage
	deleteSelector                         string
	secret                                 string
}

type keyCase struct {
	token, scopeField, scope, secretField, listPath, createPath, deletePath, id string
}

var keyCases = []keyCase{
	{"DeployKey", "deploymentName", "happy-cloud", "deployKey", "/v1/deployments/happy-cloud/list_deploy_keys", "/v1/deployments/happy-cloud/create_deploy_key", "/v1/deployments/happy-cloud/delete_deploy_key", "v1/deploy-key/happy-cloud/0"},
	{"PreviewDeployKey", "projectId", "9007199254740993", "previewDeployKey", "/v1/projects/9007199254740993/list_preview_deploy_keys", "/v1/projects/9007199254740993/create_preview_deploy_key", "/v1/projects/9007199254740993/delete_preview_deploy_key", "v1/preview-key/9007199254740993/0"},
}

func (test keyCase) urn() resource.URN {
	return resource.URN("urn:pulumi:test::fixtures::convex:index:" + test.token + "::key")
}
func (test keyCase) inputs() property.Map {
	return property.NewMap(map[string]property.Value{test.scopeField: property.New(test.scope)})
}

func newKeyProtocol(t *testing.T, test keyCase, context, token string) (integration.Server, *testutil.API, *keyProtocolFixture) {
	t.Helper()
	fixture := testutil.NewAPI(t)
	remote := &keyProtocolFixture{records: []api.PlatformDeployKeyResponse{}, secret: "prod:happy-cloud|key-secret-sentinel"}
	if test.token == "PreviewDeployKey" {
		remote.secret = "preview:team:project|key-secret-sentinel"
	}
	provider, err := convex.New()
	if err != nil {
		t.Fatal(err)
	}
	server := testutil.Protocol(t, provider)
	if err := server.Configure(p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New(token), "endpoint": property.New(fixture.URL()), "insecureDevelopment": property.New(true),
		"credentialContext": property.New(context), "maxRetries": property.New(float64(0)),
	})}); err != nil {
		t.Fatal(err)
	}
	respond := func(w http.ResponseWriter, value any) {
		t.Helper()
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(value); err != nil {
			t.Error(err)
		}
	}
	fixture.Handle(http.MethodGet, test.listPath, func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		remote.reads++
		if test.token == "PreviewDeployKey" {
			if r.URL.Query().Get("includeManaged") != "true" || len(r.URL.Query()) != 1 {
				t.Error("preview key resource omitted managed-key ownership check")
			}
		} else if r.URL.RawQuery != "" {
			t.Error("deploy key resource added unsupported list controls")
		}
		status := remote.readStatus
		if remote.failAfterCreate && remote.creates > 0 {
			status = http.StatusServiceUnavailable
		}
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		records := slices.Clone(remote.records)
		if remote.ambiguousAfterCreate && remote.creates > 0 && len(records) > 0 {
			duplicate := records[0]
			duplicate.ID = 2
			records = append(records, duplicate)
		}
		if test.token == "DeployKey" {
			respond(w, records)
		} else {
			respond(w, api.PlatformListPreviewDeployKeysResponse{Items: records})
		}
	})
	fixture.Handle(http.MethodPost, test.createPath, func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		remote.creates++
		if err := json.NewDecoder(r.Body).Decode(&remote.createBody); err != nil {
			t.Error(err)
		}
		if remote.createStatus != 0 {
			w.WriteHeader(remote.createStatus)
			respond(w, map[string]string{"unexpected": "key-secret-sentinel"})
			return
		}
		var name string
		if err := json.Unmarshal(remote.createBody["name"], &name); err != nil {
			t.Error(err)
		}
		actions := []api.PlatformDeployKeyResponseAllowedActions{api.PlatformDeployKeyResponseAllowedActionsDeploymentDeploy}
		if raw, ok := remote.createBody["allowedActions"]; ok {
			if err := json.Unmarshal(raw, &actions); err != nil {
				t.Error(err)
			}
		}
		record := api.PlatformDeployKeyResponse{ID: 0, Name: name, CreationTime: 100, AllowedActions: actions}
		if raw, ok := remote.createBody["expiresAt"]; ok {
			if err := json.Unmarshal(raw, &record.ExpiresAt); err != nil {
				t.Error(err)
			}
		}
		remote.records = append(remote.records, record)
		respond(w, map[string]string{test.secretField: remote.secret})
	})
	fixture.Handle(http.MethodPost, test.deletePath, func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		remote.deletes++
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		remote.deleteSelector = body.ID
		if remote.deleteStatus != 0 {
			w.WriteHeader(remote.deleteStatus)
			return
		}
		remote.records = []api.PlatformDeployKeyResponse{}
		w.WriteHeader(http.StatusOK)
	})
	return server, fixture, remote
}

func TestKeyProtocolCreateRefreshImportNoopSecretsAndDelete(t *testing.T) {
	for _, test := range keyCases {
		t.Run(test.token, func(t *testing.T) {
			server, fixture, remote := newKeyProtocol(t, test, "personalAccessToken", "independent-bootstrap")
			args := test.inputs()
			if test.token == "DeployKey" {
				args = args.Set("allowedActions", property.New([]property.Value{property.New("deployment:deploy"), property.New("deployment:deploy")}))
			}
			checked, err := server.Check(p.CheckRequest{Urn: test.urn(), Inputs: args})
			if err != nil || len(checked.Failures) != 0 {
				t.Fatalf("key inputs rejected: %v", err)
			}
			preview, err := server.Create(p.CreateRequest{Urn: test.urn(), Properties: checked.Inputs, DryRun: true})
			if err != nil || !preview.Properties.Get(test.secretField).IsComputed() || !preview.Properties.Get(test.secretField).IsSecret() || len(fixture.Records()) != 0 {
				t.Fatalf("key preview lost secret unknowns or contacted API: %v", err)
			}
			created, err := server.Create(p.CreateRequest{Urn: test.urn(), Properties: checked.Inputs})
			if err != nil || created.ID != test.id || !created.Properties.Get(test.secretField).IsSecret() || created.Properties.Get("metadataId").AsString() != "0" {
				t.Fatalf("key creation lost scoped identity/secret: %v", err)
			}
			if created.Properties.Get("name").IsString() || !strings.HasPrefix(created.Properties.Get("observedName").AsString(), "pulumi-") {
				t.Fatal("generated name became explicit input ownership or was not generated")
			}
			remote.mu.Lock()
			if remote.creates != 1 || len(remote.createBody) != 1 && test.token == "PreviewDeployKey" {
				t.Error("key creation added unsupported flags or replayed")
			}
			if test.token == "DeployKey" {
				var actions []string
				if err := json.Unmarshal(remote.createBody["allowedActions"], &actions); err != nil || len(actions) != 1 {
					t.Error("allowedActions were not canonically deduplicated")
				}
			}
			if _, exists := remote.createBody["expiresAt"]; exists {
				t.Error("unmanaged expiration was sent")
			}
			remote.mu.Unlock()
			refreshed, err := server.Read(p.ReadRequest{Urn: test.urn(), ID: created.ID, Properties: created.Properties, Inputs: checked.Inputs})
			if err != nil || !refreshed.Properties.Get(test.secretField).IsSecret() || refreshed.Properties.Get(test.secretField).AsString() != remote.secret {
				t.Fatalf("refresh lost one-time secret: %v", err)
			}
			noop, err := server.Diff(p.DiffRequest{Urn: test.urn(), ID: created.ID, State: refreshed.Properties, OldInputs: refreshed.Inputs, Inputs: checked.Inputs})
			if err != nil || noop.HasChanges || fixture.WriteCount() != 1 {
				t.Fatal("key refresh/reapply did not converge without minting")
			}
			if test.token == "DeployKey" {
				diff, err := server.Diff(p.DiffRequest{Urn: test.urn(), ID: created.ID, State: refreshed.Properties, OldInputs: refreshed.Inputs, Inputs: checked.Inputs.Delete("allowedActions")})
				if err != nil || diff.DetailedDiff["allowedActions"].Kind != p.UpdateReplace || diff.DeleteBeforeReplace || fixture.WriteCount() != 1 {
					t.Fatal("removing an explicit permission restriction did not plan a fresh inherited-permission key")
				}
			}
			imported, err := server.Read(p.ReadRequest{Urn: test.urn(), ID: created.ID})
			if err != nil || !imported.Properties.Get(test.secretField).IsNull() || !imported.Inputs.Get("name").IsString() {
				t.Fatalf("metadata import fabricated a secret or lost public inputs: %v", err)
			}
			noop, err = server.Diff(p.DiffRequest{Urn: test.urn(), ID: created.ID, State: imported.Properties, OldInputs: imported.Inputs, Inputs: imported.Inputs})
			if err != nil || noop.HasChanges {
				t.Fatal("metadata-only key import did not converge")
			}
			// The imported resource must resolve a name, never blindly use "0".
			if err := server.Delete(p.DeleteRequest{Urn: test.urn(), ID: created.ID, Properties: imported.Properties}); err != nil {
				t.Fatal(err)
			}
			remote.mu.Lock()
			if remote.deleteSelector != imported.Properties.Get("observedName").AsString() {
				t.Error("import delete did not use exact verified name")
			}
			remote.mu.Unlock()
			if err := server.Delete(p.DeleteRequest{Urn: test.urn(), ID: created.ID, Properties: imported.Properties}); err != nil || fixture.WriteCount() != 2 {
				t.Fatal("absent key deletion was not idempotent")
			}
		})
	}
}

func TestKeyProtocolRejectsOAuthAndUnknownBeforeCreationOrRevocation(t *testing.T) {
	for _, test := range keyCases {
		for _, context := range []string{"oauth", "unknown"} {
			t.Run(test.token+"/"+context, func(t *testing.T) {
				server, fixture, _ := newKeyProtocol(t, test, context, "independent-bootstrap")
				checked, err := server.Check(p.CheckRequest{Urn: test.urn(), Inputs: test.inputs()})
				if err != nil || len(checked.Failures) == 0 {
					t.Fatal("incompatible key context passed Check")
				}
				if _, err := server.Create(p.CreateRequest{Urn: test.urn(), Properties: test.inputs()}); err == nil {
					t.Fatal("incompatible context minted a key")
				}
				state := test.inputs().Set("metadataId", property.New("0")).Set("observedName", property.New("owned")).Set("managed", property.New(false))
				if err := server.Delete(p.DeleteRequest{Urn: test.urn(), ID: test.id, Properties: state}); err == nil {
					t.Fatal("incompatible context revoked a key")
				}
				if len(fixture.Records()) != 0 {
					t.Fatal("context rejection happened after an API call")
				}
			})
		}
	}
}

func TestKeyProtocolValidationAndUnknownPreview(t *testing.T) {
	for _, test := range keyCases {
		t.Run(test.token, func(t *testing.T) {
			server, fixture, _ := newKeyProtocol(t, test, "teamAccessToken", "bootstrap")
			for _, args := range []property.Map{
				test.inputs().Set(test.scopeField, property.New("bad/scope")),
				test.inputs().Set("name", property.New("")),
				test.inputs().Set("expiration", property.New(property.NewMap(map[string]property.Value{"mode": property.New("at")}))),
				test.inputs().Set("expiration", property.New(property.NewMap(map[string]property.Value{"mode": property.New("never"), "at": property.New(float64(100))}))),
			} {
				result, err := server.Check(p.CheckRequest{Urn: test.urn(), Inputs: args})
				if err != nil || len(result.Failures) == 0 {
					t.Fatal("invalid key scope/options passed validation")
				}
			}
			if test.token == "DeployKey" {
				for _, actions := range [][]property.Value{{}, {property.New("*")}, {property.New("deployment:invented")}} {
					result, err := server.Check(p.CheckRequest{Urn: test.urn(), Inputs: test.inputs().Set("allowedActions", property.New(actions))})
					if err != nil || len(result.Failures) == 0 {
						t.Fatal("invalid key permissions passed validation")
					}
				}
			}
			args := test.inputs().Set(test.scopeField, property.New(property.Computed)).
				Set("name", property.New(property.Computed)).
				Set("expiration", property.New(property.Computed))
			checked, err := server.Check(p.CheckRequest{Urn: test.urn(), Inputs: args})
			if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get(test.scopeField).IsComputed() {
				t.Fatalf("dependent key unknowns rejected: %v", err)
			}
			preview, err := server.Create(p.CreateRequest{Urn: test.urn(), Properties: checked.Inputs, DryRun: true})
			if err != nil || !preview.Properties.Get(test.secretField).IsComputed() || !preview.Properties.Get(test.secretField).IsSecret() || len(fixture.Records()) != 0 {
				t.Fatal("unknown key preview substituted a secret or contacted API")
			}
		})
	}
}

func TestKeyProtocolImmutableDiffAndExpirationBody(t *testing.T) {
	for _, test := range keyCases {
		for _, mode := range []string{"never", "at"} {
			t.Run(test.token+"/"+mode, func(t *testing.T) {
				server, _, remote := newKeyProtocol(t, test, "projectAccessToken", "bootstrap")
				expiration := property.NewMap(map[string]property.Value{"mode": property.New(mode)})
				if mode == "at" {
					expiration = expiration.Set("at", property.New(float64(4102444800000)))
				}
				args := test.inputs().Set("name", property.New("fixed-name")).Set("expiration", property.New(expiration))
				created, err := server.Create(p.CreateRequest{Urn: test.urn(), Properties: args})
				if err != nil {
					t.Fatal(err)
				}
				remote.mu.Lock()
				raw := string(remote.createBody["expiresAt"])
				if mode == "never" && raw != "null" || mode == "at" && raw != "4102444800000" {
					t.Error("key expiration null/value did not match explicit mode")
				}
				remote.mu.Unlock()
				refreshed, err := server.Read(p.ReadRequest{Urn: test.urn(), ID: created.ID, Properties: created.Properties, Inputs: args})
				if err != nil {
					t.Fatal(err)
				}
				noop, err := server.Diff(p.DiffRequest{Urn: test.urn(), ID: created.ID, State: refreshed.Properties, OldInputs: refreshed.Inputs, Inputs: args})
				if err != nil || noop.HasChanges {
					t.Fatal("managed expiration did not converge")
				}
				desired := args.Set("rotationTrigger", property.New("rotate"))
				diff, err := server.Diff(p.DiffRequest{Urn: test.urn(), ID: created.ID, State: refreshed.Properties, OldInputs: args, Inputs: desired})
				if err != nil || diff.DetailedDiff["rotationTrigger"].Kind != p.UpdateReplace || !diff.DeleteBeforeReplace {
					t.Fatal("fixed-name rotation did not disclose destructive ordering")
				}
				desired = desired.Set("name", property.New("new-name"))
				diff, err = server.Diff(p.DiffRequest{Urn: test.urn(), ID: created.ID, State: refreshed.Properties, OldInputs: args, Inputs: desired})
				if err != nil || diff.DeleteBeforeReplace || diff.DetailedDiff["name"].Kind != p.UpdateReplace {
					t.Fatal("new unique name did not permit create-before-delete")
				}
			})
		}
	}
}

func TestKeyProtocolCreationUncertaintyIsNeverReplayed(t *testing.T) {
	for _, test := range keyCases {
		for _, failure := range []string{"response", "followup", "ambiguous"} {
			t.Run(test.token+"/"+failure, func(t *testing.T) {
				server, fixture, remote := newKeyProtocol(t, test, "personalAccessToken", "bootstrap")
				switch failure {
				case "response":
					remote.createStatus = http.StatusCreated // Undeclared status.
				case "followup":
					remote.failAfterCreate = true
				case "ambiguous":
					remote.ambiguousAfterCreate = true
				}
				_, err := server.Create(p.CreateRequest{Urn: test.urn(), Properties: test.inputs()})
				if err == nil || strings.Contains(err.Error(), "key-secret-sentinel") || remote.creates != 1 || remote.deletes != 0 || fixture.WriteCount() != 1 {
					t.Fatal("uncertain key creation leaked, replayed, or revoked a guessed token")
				}
			})
		}
	}
}

func TestKeyProtocolDeletionUsesStoredSecretAndProtectsBootstrap(t *testing.T) {
	for _, test := range keyCases {
		t.Run(test.token, func(t *testing.T) {
			server, fixture, remote := newKeyProtocol(t, test, "personalAccessToken", "key-secret-sentinel")
			args := test.inputs().Set("name", property.New("owned"))
			created, err := server.Create(p.CreateRequest{Urn: test.urn(), Properties: args})
			if err != nil {
				t.Fatal(err)
			}
			if err := server.Delete(p.DeleteRequest{Urn: test.urn(), ID: created.ID, Properties: created.Properties}); err == nil || strings.Contains(err.Error(), "key-secret-sentinel") || fixture.WriteCount() != 1 {
				t.Fatal("active routed token was revoked or leaked")
			}
			// Use independent authentication, then prove an owned secret remains
			// precise even if external metadata has duplicated the name.
			if err := server.Configure(p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
				"accessToken": property.New("independent-bootstrap"), "endpoint": property.New(fixture.URL()), "insecureDevelopment": property.New(true),
				"credentialContext": property.New("personalAccessToken"), "maxRetries": property.New(float64(0)),
			})}); err != nil {
				t.Fatal(err)
			}
			remote.mu.Lock()
			remote.records = append(remote.records, api.PlatformDeployKeyResponse{ID: 2, Name: "owned", CreationTime: 100, AllowedActions: []api.PlatformDeployKeyResponseAllowedActions{}})
			remote.mu.Unlock()
			imported, err := server.Read(p.ReadRequest{Urn: test.urn(), ID: created.ID})
			if err != nil {
				t.Fatal(err)
			}
			if err := server.Delete(p.DeleteRequest{Urn: test.urn(), ID: created.ID, Properties: imported.Properties}); err == nil || fixture.WriteCount() != 1 {
				t.Fatal("ambiguous metadata-only key deletion guessed a name")
			}
			if err := server.Delete(p.DeleteRequest{Urn: test.urn(), ID: created.ID, Properties: created.Properties}); err != nil {
				t.Fatal(err)
			}
			remote.mu.Lock()
			if remote.deleteSelector != remote.secret || remote.deletes != 1 {
				t.Error("known key secret was not the precise deletion selector")
			}
			remote.mu.Unlock()
		})
	}
}

func TestKeyProtocolExpiredImportDoesNotRenew(t *testing.T) {
	for _, test := range keyCases {
		t.Run(test.token, func(t *testing.T) {
			server, fixture, remote := newKeyProtocol(t, test, "personalAccessToken", "bootstrap")
			remote.records = []api.PlatformDeployKeyResponse{{ID: 0, Name: "expired", CreationTime: 0, ExpiresAt: nullable.NewNullableWithValue(int64(1)), AllowedActions: []api.PlatformDeployKeyResponseAllowedActions{}}}
			imported, err := server.Read(p.ReadRequest{Urn: test.urn(), ID: test.id})
			if err != nil || !imported.Properties.Get(test.secretField).IsNull() || imported.Properties.Get("expiresAt").AsNumber() != 1 || fixture.WriteCount() != 0 {
				t.Fatal("expired import fabricated or renewed a key")
			}
		})
	}
}

func TestKeyProtocolPreexistingNamesAccessFailuresAndPartialSecrets(t *testing.T) {
	for _, test := range keyCases {
		t.Run(test.token, func(t *testing.T) {
			server, fixture, remote := newKeyProtocol(t, test, "personalAccessToken", "bootstrap")
			remote.records = []api.PlatformDeployKeyResponse{{ID: 2, Name: "preexisting", CreationTime: 0, AllowedActions: []api.PlatformDeployKeyResponseAllowedActions{}}}
			if _, err := server.Create(p.CreateRequest{Urn: test.urn(), Properties: test.inputs().Set("name", property.New("preexisting"))}); err == nil || fixture.WriteCount() != 0 {
				t.Fatal("preexisting named key was taken over or minted again")
			}
			for _, status := range []int{http.StatusForbidden, http.StatusServiceUnavailable} {
				remote.readStatus = status
				if _, err := server.Read(p.ReadRequest{Urn: test.urn(), ID: test.id}); err == nil {
					t.Fatal("key access failure was treated as absence")
				}
				state := test.inputs().Set("metadataId", property.New("0")).Set("observedName", property.New("owned")).Set("managed", property.New(false))
				if err := server.Delete(p.DeleteRequest{Urn: test.urn(), ID: test.id, Properties: state}); err == nil || fixture.WriteCount() != 0 {
					t.Fatal("failed ownership read allowed revocation")
				}
			}
			remote.readStatus = http.StatusNotFound
			missing, err := server.Read(p.ReadRequest{Urn: test.urn(), ID: test.id})
			if err != nil || missing.ID != "" {
				t.Fatal("missing key scope did not remove refreshed state")
			}
			remote.readStatus = 0
			remote.records = []api.PlatformDeployKeyResponse{}
			remote.secret = ""
			created, err := server.Create(p.CreateRequest{Urn: test.urn(), Properties: test.inputs()})
			if err == nil || created.ID != test.id || created.PartialState == nil || !created.Properties.Get(test.secretField).IsNull() || remote.creates != 1 {
				t.Fatal("unusable create secret lost known metadata identity or fabricated material")
			}
			// Reading the known metadata repairs visibility without minting again.
			imported, err := server.Read(p.ReadRequest{Urn: test.urn(), ID: created.ID, Properties: created.Properties, Inputs: test.inputs()})
			if err != nil || !imported.Properties.Get(test.secretField).IsNull() || remote.creates != 1 {
				t.Fatal("partial key refresh reminted or fabricated a secret")
			}
		})
	}
}
