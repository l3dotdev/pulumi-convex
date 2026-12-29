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
	"github.com/pulumi/pulumi/sdk/v3/go/common/apitype"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type engineTokenService struct {
	mu               sync.Mutex
	items            []api.PersonalAccessTokenResponse
	secrets          map[string]int64
	creates, deletes int
	events           []string
	failCreateAt     int
}

func accessTokenEngineFixture(t *testing.T, team bool) (*testutil.API, *engineTokenService) {
	t.Helper()
	fixture := testutil.NewAPI(t)
	return fixture, attachAccessTokenEngineFixture(t, fixture, team)
}

func attachAccessTokenEngineFixture(t *testing.T, fixture *testutil.API, team bool) *engineTokenService {
	t.Helper()
	service := &engineTokenService{items: []api.PersonalAccessTokenResponse{}, secrets: map[string]int64{}}
	list, create, remove := "/v1/list_personal_access_tokens", "/v1/create_personal_access_token", "/v1/delete_personal_access_token"
	if team {
		list, create, remove = "/v1/teams/1/list_access_tokens", "/v1/teams/1/create_access_token", "/v1/teams/1/delete_access_token"
	}
	reply := func(w http.ResponseWriter, value any, status int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if err := json.NewEncoder(w).Encode(value); err != nil {
			t.Error(err)
		}
	}
	fixture.Handle(http.MethodGet, list, func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		if r.URL.Query().Get("limit") != "100" || r.URL.Query().Has("cursor") {
			t.Error("engine token listing changed its bounded single-page fixture request")
		}
		if team {
			items := []api.TeamAccessTokenResponse{}
			for _, item := range service.items {
				items = append(items, api.TeamAccessTokenResponse{ID: item.ID, Name: item.Name, CreationTime: item.CreationTime, ExpiresAt: item.ExpiresAt})
			}
			reply(w, api.ListTeamAccessTokensResponse{Items: items, Pagination: api.PaginationMetadata{HasMore: false}}, http.StatusOK)
		} else {
			reply(w, api.PaginatedPersonalAccessTokensResponse{Items: service.items, Pagination: api.PaginationMetadata{HasMore: false}}, http.StatusOK)
		}
	})
	fixture.Handle(http.MethodPost, create, func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		var body api.CreatePersonalAccessTokenArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		for _, item := range service.items {
			if item.Name == body.Name {
				t.Error("engine attempted to replace a fixed-name token before deleting its old identity")
				w.WriteHeader(http.StatusConflict)
				return
			}
		}
		service.creates++
		id := int64(service.creates)
		secret := fmt.Sprintf("engine-token-secret-%d", id)
		service.items = append(service.items, api.PersonalAccessTokenResponse{ID: id, Name: body.Name, CreationTime: 100, ExpiresAt: body.ExpiresAt})
		service.secrets[secret] = id
		service.events = append(service.events, fmt.Sprintf("create/%d", id))
		status := http.StatusOK
		if team {
			status = http.StatusCreated
		}
		if service.failCreateAt == service.creates {
			status = http.StatusServiceUnavailable
		}
		if team {
			reply(w, api.CreateTeamAccessTokenResponse{AccessToken: secret, TokenType: "Bearer"}, status)
		} else {
			reply(w, api.CreatePersonalAccessTokenResponse{AccessToken: secret}, status)
		}
	})
	fixture.Handle(http.MethodPost, remove, func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		var body api.DeletePersonalAccessTokenArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		index := -1
		if id, found := service.secrets[body.ID]; found {
			index = slices.IndexFunc(service.items, func(item api.PersonalAccessTokenResponse) bool { return item.ID == id })
		} else {
			for position, item := range service.items {
				if item.Name == body.ID {
					if index >= 0 {
						t.Error("engine attempted ambiguous imported-token deletion")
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
		service.events = append(service.events, fmt.Sprintf("delete/%d", service.items[index].ID))
		service.items = slices.Delete(service.items, index, index+1)
		service.deletes++
		w.WriteHeader(http.StatusOK)
	})
	return service
}

type fixtureAccessToken struct {
	pulumi.CustomResourceState
	AccessToken pulumi.StringPtrOutput `pulumi:"accessToken"`
}

func accessTokenProgram(endpoint string, team bool, args pulumi.Map, options ...pulumi.ResourceOption) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "fixture-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint), "credentialContext": pulumi.String("personalAccessToken"),
			"insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(0),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		token := "convex:index:PersonalAccessToken"
		if team {
			token = "convex:index:TeamAccessToken"
		}
		var resource fixtureAccessToken
		opts := append([]pulumi.ResourceOption{pulumi.Provider(&provider), pulumi.Version(version.Version)}, options...)
		if err := ctx.RegisterResource(token, "fixture-token", args, &resource, opts...); err != nil {
			return err
		}
		ctx.Export("tokenId", resource.ID())
		ctx.Export("token", resource.AccessToken)
		return nil
	}
}

func assertEncryptedCredential(t *testing.T, harness *harness, token, id, field, sentinel string) {
	t.Helper()
	ws := harness.stack.Workspace()
	environment := []string{}
	for key, value := range ws.GetEnvVars() {
		environment = append(environment, key+"="+value)
	}
	output, _, _, err := installedPulumi(t).Run(t.Context(), ws.WorkDir(), nil, nil, nil, environment, "stack", "export", "--stack", harness.stack.Name())
	if err != nil {
		t.Fatal("could not export an encrypted credential checkpoint")
	}
	if strings.Contains(output, sentinel) {
		t.Fatal("checkpoint exposed plaintext credential material")
	}
	var deployment apitype.UntypedDeployment
	if err := json.Unmarshal([]byte(output), &deployment); err != nil {
		t.Fatal(err)
	}
	var checkpoint apitype.DeploymentV3
	if err := json.Unmarshal(deployment.Deployment, &checkpoint); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, resource := range checkpoint.Resources {
		if string(resource.Type) != token || string(resource.ID) != id {
			continue
		}
		found = true
		envelope, ok := resource.Outputs[field].(map[string]any)
		if !ok || envelope["ciphertext"] == nil {
			t.Fatal("credential output did not retain an encrypted secret envelope")
		}
	}
	if !found {
		t.Fatal("credential identity missing from encrypted checkpoint")
	}
}

func TestAccessTokensEngineLifecycleExpirationRotationOrderingAndImport(t *testing.T) {
	for _, team := range []bool{false, true} {
		token, prefix := "PersonalAccessToken", ""
		if team {
			token, prefix = "TeamAccessToken", "v1/team-token/1/"
		}
		for _, fixed := range []bool{false, true} {
			label := token + "/generated"
			if fixed {
				label = token + "/fixed"
			}
			t.Run(label, func(t *testing.T) {
				fixture, remote := accessTokenEngineFixture(t, team)
				args := pulumi.Map{"expiration": pulumi.Map{"mode": pulumi.String("at"), "at": pulumi.Float64(4102444800000)}}
				if team {
					args["teamId"] = pulumi.String("1")
				}
				if fixed {
					args["name"] = pulumi.String("fixed-name")
				}
				harness := newHarness(t, fixture, accessTokenProgram(fixture.URL(), team, args))
				planned, err := harness.stack.Preview(t.Context())
				if err != nil || fixture.WriteCount() != 0 {
					t.Fatalf("token engine preview failed or mutated API: %v", err)
				}
				created, err := harness.stack.Up(t.Context())
				if err != nil || created.Outputs["tokenId"].Value != prefix+"1" || !created.Outputs["token"].Secret {
					t.Fatalf("token engine creation lost identity/secrecy: %v", err)
				}
				assertEncryptedCredential(t, harness, "convex:index:"+token, prefix+"1", "accessToken", "engine-token-secret-")
				before := fixture.WriteCount()
				if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
					t.Fatal("unchanged token trigger minted another credential")
				}
				if _, err := harness.stack.Refresh(t.Context()); err != nil || fixture.WriteCount() != before {
					t.Fatal("token refresh minted or revoked a credential")
				}
				refreshed, err := harness.stack.Up(t.Context())
				if err != nil || fixture.WriteCount() != before || refreshed.Outputs["token"].Value != created.Outputs["token"].Value || !refreshed.Outputs["token"].Secret {
					t.Fatal("token refresh lost its retained secret or convergent inputs")
				}
				args["rotationTrigger"] = pulumi.String("rotate")
				args["expiration"] = pulumi.Map{"mode": pulumi.String("never")}
				harness.stack.Workspace().SetProgram(accessTokenProgram(fixture.URL(), team, args))
				if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != before {
					t.Fatal("token rotation/expiration preview mutated API")
				}
				rotated, err := harness.stack.Up(t.Context())
				if err != nil || rotated.Outputs["tokenId"].Value != prefix+"2" || !rotated.Outputs["token"].Secret {
					t.Fatalf("token rotation failed: %v", err)
				}
				remote.mu.Lock()
				createAt, deleteAt := slices.Index(remote.events, "create/2"), slices.Index(remote.events, "delete/1")
				if len(remote.items) != 1 || !remote.items[0].ExpiresAt.IsNull() {
					t.Error("token expiration replacement did not explicitly clear expiry")
				}
				remote.mu.Unlock()
				if createAt < 0 || deleteAt < 0 || fixed && deleteAt > createAt || !fixed && createAt > deleteAt {
					t.Fatal("token replacement ordering did not respect fixed/generated name coexistence")
				}
				assertEncryptedCredential(t, harness, "convex:index:"+token, prefix+"2", "accessToken", "engine-token-secret-")
				before = fixture.WriteCount()
				if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
					t.Fatal("unchanged token rotation trigger reminted again")
				}
				if _, err := harness.stack.Destroy(t.Context()); err != nil {
					t.Fatal(err)
				}
				remote.mu.Lock()
				if len(remote.items) != 0 {
					t.Error("token destroy retained owned metadata")
				}
				remote.items = []api.PersonalAccessTokenResponse{{ID: 9, Name: "imported", CreationTime: 100, ExpiresAt: nullable.NewNullableWithValue(int64(1))}}
				remote.mu.Unlock()
				args["name"] = pulumi.String("imported")
				delete(args, "expiration")
				delete(args, "rotationTrigger")
				before = fixture.WriteCount()
				harness.stack.Workspace().SetProgram(accessTokenProgram(fixture.URL(), team, args, pulumi.Import(pulumi.ID(prefix+"9")), pulumi.Protect(false)))
				imported, err := harness.stack.Up(t.Context())
				if err != nil || fixture.WriteCount() != before || imported.Outputs["token"].Value != nil {
					t.Fatalf("expired metadata-only token import minted/fabricated a secret: %v", err)
				}
				harness.stack.Workspace().SetProgram(accessTokenProgram(fixture.URL(), team, args))
				if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
					t.Fatal("imported token did not converge")
				}
				if _, err := harness.stack.Destroy(t.Context()); err != nil {
					t.Fatal(err)
				}
				for _, text := range []string{planned.StdOut, planned.StdErr, created.StdOut, created.StdErr, refreshed.StdOut, refreshed.StdErr, rotated.StdOut, rotated.StdErr, imported.StdOut, imported.StdErr} {
					if strings.Contains(text, "engine-token-secret-") {
						t.Fatal("token engine diagnostics exposed credential material")
					}
				}
			})
		}
	}
}
