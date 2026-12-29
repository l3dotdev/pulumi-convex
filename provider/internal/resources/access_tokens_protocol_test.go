package resources_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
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

const personalTokenURN = resource.URN("urn:pulumi:test::fixtures::convex:index:PersonalAccessToken::token")
const firstTokenID = "9007199254740993"

type accessTokenFixture struct {
	mu                                     sync.Mutex
	items                                  []api.PersonalAccessTokenResponse
	secrets                                map[string]int64
	nextID                                 int64
	secret                                 string
	creates, deletes, reads                int
	readStatus, createStatus, deleteStatus int
	failFollowup, duplicateCreated         bool
	responseOverride                       map[string]string
	body                                   map[string]json.RawMessage
	selector                               string
	details                                any
	detailStatus                           int
}

func tokenProtocolServer(t *testing.T, fixture *testutil.API, context, token string) integration.Server {
	t.Helper()
	provider, err := convex.New()
	if err != nil {
		t.Fatal(err)
	}
	server := testutil.Protocol(t, provider)
	configureTokenServer(t, server, fixture, context, token)
	return server
}

func configureTokenServer(t *testing.T, server integration.Server, fixture *testutil.API, context, token string) {
	t.Helper()
	if err := server.Configure(p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New(token), "endpoint": property.New(fixture.URL()), "insecureDevelopment": property.New(true),
		"credentialContext": property.New(context), "maxRetries": property.New(float64(0)),
	})}); err != nil {
		t.Fatal(err)
	}
}

func personalTokenFixture(t *testing.T) (*testutil.API, *accessTokenFixture) {
	t.Helper()
	return accessTokenAPIFixture(t, false)
}

func accessTokenAPIFixture(t *testing.T, team bool) (*testutil.API, *accessTokenFixture) {
	t.Helper()
	fixture := testutil.NewAPI(t)
	remote := &accessTokenFixture{items: []api.PersonalAccessTokenResponse{}, secrets: map[string]int64{}, nextID: 9007199254740993, secret: "personal-token-secret-sentinel"}
	listPath, createPath, deletePath := "/v1/list_personal_access_tokens", "/v1/create_personal_access_token", "/v1/delete_personal_access_token"
	if team {
		listPath, createPath, deletePath = "/v1/teams/9007199254740993/list_access_tokens", "/v1/teams/9007199254740993/create_access_token", "/v1/teams/9007199254740993/delete_access_token"
		remote.secret = "team-token-secret-sentinel"
		remote.details = api.PlatformTokenDetailsResponse0{Type: api.TeamToken, TeamID: 9007199254740993, ID: 7, Name: "bootstrap", CreateTime: 100}
	}
	reply := func(w http.ResponseWriter, value any) {
		t.Helper()
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(value); err != nil {
			t.Error(err)
		}
	}
	if team {
		fixture.Handle(http.MethodGet, "/v1/token_details", func(w http.ResponseWriter, _ *http.Request) {
			remote.mu.Lock()
			defer remote.mu.Unlock()
			if remote.detailStatus != 0 {
				w.WriteHeader(remote.detailStatus)
				return
			}
			reply(w, remote.details)
		})
	}
	fixture.Handle(http.MethodGet, listPath, func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		remote.reads++
		status := remote.readStatus
		if remote.failFollowup && remote.creates > 0 {
			status = http.StatusServiceUnavailable
		}
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		query := r.URL.Query()
		if query.Get("limit") != "100" {
			t.Error("token lookup omitted bounded page size")
		}
		start := 0
		if query.Has("cursor") {
			var err error
			start, err = strconv.Atoi(strings.TrimPrefix(query.Get("cursor"), "cursor-"))
			if err != nil || len(query) != 2 {
				t.Error("token continuation did not use exact cursor serialization")
			}
		} else if len(query) != 1 {
			t.Error("token first-page query invented a selector")
		}
		if start < 0 || start > len(remote.items) {
			t.Error("invalid token fixture cursor")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		end := min(start+1, len(remote.items)) // Deliberately force exhaustive lookup.
		items := slices.Clone(remote.items[start:end])
		if items == nil {
			items = []api.PersonalAccessTokenResponse{}
		}
		pagination := api.PaginationMetadata{}
		if end < len(remote.items) {
			pagination = api.PaginationMetadata{HasMore: true, NextCursor: nullable.NewNullableWithValue("cursor-" + strconv.Itoa(end))}
		}
		if team {
			teamItems := []api.TeamAccessTokenResponse{}
			for _, item := range items {
				teamItems = append(teamItems, api.TeamAccessTokenResponse{ID: item.ID, Name: item.Name, CreationTime: item.CreationTime,
					ExpiresAt: item.ExpiresAt, LastUsedTime: item.LastUsedTime, Creator: nullable.NewNullableWithValue(int64(9223372036854775807))})
			}
			reply(w, api.ListTeamAccessTokensResponse{Items: teamItems, Pagination: pagination})
		} else {
			reply(w, api.PaginatedPersonalAccessTokensResponse{Items: items, Pagination: pagination})
		}
	})
	fixture.Handle(http.MethodPost, createPath, func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		remote.creates++
		if err := json.NewDecoder(r.Body).Decode(&remote.body); err != nil {
			t.Error(err)
		}
		if remote.createStatus == http.StatusForbidden {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var name string
		if err := json.Unmarshal(remote.body["name"], &name); err != nil {
			t.Error(err)
		}
		record := api.PersonalAccessTokenResponse{ID: remote.nextID, Name: name, CreationTime: 100}
		remote.nextID++
		if raw, exists := remote.body["expiresAt"]; exists {
			if err := json.Unmarshal(raw, &record.ExpiresAt); err != nil {
				t.Error(err)
			}
		}
		remote.items = append(remote.items, record)
		remote.secrets[remote.secret] = record.ID
		if remote.duplicateCreated {
			other := record
			other.ID = remote.nextID
			remote.nextID++
			remote.items = append(remote.items, other)
		}
		w.Header().Set("Content-Type", "application/json")
		if remote.createStatus != 0 {
			w.WriteHeader(remote.createStatus)
			if remote.createStatus == http.StatusNoContent {
				return
			}
		} else if team {
			w.WriteHeader(http.StatusCreated)
		}
		if remote.responseOverride != nil {
			reply(w, remote.responseOverride)
		} else if team {
			reply(w, api.CreateTeamAccessTokenResponse{AccessToken: remote.secret, TokenType: "Bearer"})
		} else {
			reply(w, api.CreatePersonalAccessTokenResponse{AccessToken: remote.secret})
		}
	})
	fixture.Handle(http.MethodPost, deletePath, func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		remote.deletes++
		var body api.DeletePersonalAccessTokenArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		remote.selector = body.ID
		if remote.deleteStatus != 0 {
			w.WriteHeader(remote.deleteStatus)
			return
		}
		index := -1
		if id, known := remote.secrets[body.ID]; known {
			index = slices.IndexFunc(remote.items, func(item api.PersonalAccessTokenResponse) bool { return item.ID == id })
		} else {
			for position, item := range remote.items {
				if item.Name == body.ID {
					if index >= 0 {
						t.Error("provider submitted an ambiguous token-name deletion")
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
		remote.items = slices.Delete(remote.items, index, index+1)
		w.WriteHeader(http.StatusOK)
	})
	return fixture, remote
}

func TestPersonalTokenProtocolLifecycleSecretsAndUsageMetadata(t *testing.T) {
	fixture, remote := personalTokenFixture(t)
	server := tokenProtocolServer(t, fixture, "personalAccessToken", "independent-bootstrap")
	args := property.NewMap(nil)
	checked, err := server.Check(p.CheckRequest{Urn: personalTokenURN, Inputs: args})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatalf("personal-token inputs rejected: %v", err)
	}
	preview, err := server.Create(p.CreateRequest{Urn: personalTokenURN, Properties: checked.Inputs, DryRun: true})
	if err != nil || !preview.Properties.Get("accessToken").IsComputed() || !preview.Properties.Get("accessToken").IsSecret() || len(fixture.Records()) != 0 {
		t.Fatal("personal-token preview exposed a credential or contacted API")
	}
	created, err := server.Create(p.CreateRequest{Urn: personalTokenURN, Properties: checked.Inputs})
	if err != nil || created.ID != firstTokenID || !created.Properties.Get("accessToken").IsSecret() || created.Properties.Get("accessToken").AsString() != remote.secret {
		t.Fatalf("personal-token create lost exact metadata identity/secrecy: %v", err)
	}
	if !strings.HasPrefix(created.Properties.Get("observedName").AsString(), "pulumi-") || !created.Properties.Get("name").IsNull() {
		t.Fatal("personal-token generated name became explicit input ownership")
	}
	remote.mu.Lock()
	if len(remote.body) != 1 {
		t.Error("personal-token creation sent unmanaged fields")
	}
	remote.items[0].LastUsedTime = nullable.NewNullableWithValue(int64(200))
	remote.items[0].SsoTeamID = nullable.NewNullableWithValue(int64(9223372036854775807))
	remote.mu.Unlock()
	read, err := server.Read(p.ReadRequest{Urn: personalTokenURN, ID: created.ID, Properties: created.Properties, Inputs: checked.Inputs})
	if err != nil || read.Properties.Get("accessToken").AsString() != remote.secret || !read.Properties.Get("accessToken").IsSecret() ||
		read.Properties.Get("lastUsedTime").AsNumber() != 200 || read.Properties.Get("ssoTeamId").AsString() != "9223372036854775807" {
		t.Fatalf("personal-token refresh lost prior secret or read-only metadata: %v", err)
	}
	diff, err := server.Diff(p.DiffRequest{Urn: personalTokenURN, ID: created.ID, State: read.Properties, OldInputs: read.Inputs, Inputs: checked.Inputs})
	if err != nil || diff.HasChanges || fixture.WriteCount() != 1 {
		t.Fatal("personal-token metadata/unchanged inputs caused rotation")
	}
	imported, err := server.Read(p.ReadRequest{Urn: personalTokenURN, ID: created.ID})
	if err != nil || !imported.Properties.Get("accessToken").IsNull() || !imported.Inputs.Get("name").IsString() {
		t.Fatal("personal-token metadata import fabricated or lost inputs")
	}
	diff, err = server.Diff(p.DiffRequest{Urn: personalTokenURN, ID: created.ID, State: imported.Properties, OldInputs: imported.Inputs, Inputs: imported.Inputs})
	if err != nil || diff.HasChanges {
		t.Fatal("personal-token metadata-only import failed to converge")
	}
	if err := server.Delete(p.DeleteRequest{Urn: personalTokenURN, ID: created.ID, Properties: created.Properties}); err != nil {
		t.Fatal(err)
	}
	if remote.selector != remote.secret || len(remote.items) != 0 {
		t.Fatal("owned personal-token delete did not use its exact retained secret")
	}
	if err := server.Delete(p.DeleteRequest{Urn: personalTokenURN, ID: created.ID, Properties: created.Properties}); err != nil {
		t.Fatal("exact owned-secret deletion of an already-absent token failed")
	}
	if remote.creates != 1 {
		t.Fatal("personal token was unexpectedly reminted")
	}
}

func TestPersonalTokenProtocolPATRequirementsAndUnknownPreview(t *testing.T) {
	for _, context := range []string{"unknown", "oauth", "teamAccessToken", "projectAccessToken"} {
		t.Run(context, func(t *testing.T) {
			fixture, _ := personalTokenFixture(t)
			server := tokenProtocolServer(t, fixture, context, "bootstrap")
			args := property.NewMap(nil)
			checked, err := server.Check(p.CheckRequest{Urn: personalTokenURN, Inputs: args})
			if err != nil || len(checked.Failures) == 0 {
				t.Fatal("incompatible personal-token context passed Check")
			}
			if _, err := server.Create(p.CreateRequest{Urn: personalTokenURN, Properties: args}); err == nil {
				t.Fatal("incompatible context minted a personal token")
			}
			if _, err := server.Read(p.ReadRequest{Urn: personalTokenURN, ID: firstTokenID}); err == nil {
				t.Fatal("incompatible context read personal token scope")
			}
			state := property.NewMap(map[string]property.Value{"metadataId": property.New(firstTokenID), "observedName": property.New("owned")})
			if err := server.Delete(p.DeleteRequest{Urn: personalTokenURN, ID: firstTokenID, Properties: state}); err == nil {
				t.Fatal("incompatible context revoked a personal token")
			}
			if len(fixture.Records()) != 0 {
				t.Fatal("PAT context restriction was enforced after an API request")
			}
		})
	}
	fixture, _ := personalTokenFixture(t)
	server := tokenProtocolServer(t, fixture, "personalAccessToken", "bootstrap")
	args := property.NewMap(map[string]property.Value{"name": property.New(property.Computed), "expiration": property.New(property.Computed), "rotationTrigger": property.New(property.Computed)})
	checked, err := server.Check(p.CheckRequest{Urn: personalTokenURN, Inputs: args})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("expiration").IsComputed() {
		t.Fatal("personal-token unknown options did not survive Check")
	}
	preview, err := server.Create(p.CreateRequest{Urn: personalTokenURN, Properties: checked.Inputs, DryRun: true})
	if err != nil || !preview.Properties.Get("accessToken").IsSecret() || !preview.Properties.Get("accessToken").IsComputed() || len(fixture.Records()) != 0 {
		t.Fatal("personal-token unknown preview fabricated a usable secret")
	}
}

func TestPersonalTokenProtocolMemberVisibilityAndDuplicateNames(t *testing.T) {
	fixture, remote := personalTokenFixture(t)
	server := tokenProtocolServer(t, fixture, "personalAccessToken", "bootstrap")
	remote.items = []api.PersonalAccessTokenResponse{{ID: 1, Name: "same-name", CreationTime: 100}, {ID: 9007199254740993, Name: "same-name", CreationTime: 100}}
	imported, err := server.Read(p.ReadRequest{Urn: personalTokenURN, ID: firstTokenID})
	if err != nil || remote.reads != 2 || !imported.Properties.Get("accessToken").IsNull() {
		t.Fatal("later-page token metadata import failed")
	}
	if err := server.Delete(p.DeleteRequest{Urn: personalTokenURN, ID: firstTokenID, Properties: imported.Properties}); err == nil || fixture.WriteCount() != 0 {
		t.Fatal("duplicate imported token name allowed guessed revocation")
	}
	remote.items = remote.items[:1] // Another member's same-named visible token.
	if _, err := server.Read(p.ReadRequest{Urn: personalTokenURN, ID: firstTokenID, Properties: imported.Properties, Inputs: imported.Inputs}); err == nil {
		t.Fatal("invisible personal-token identity became global absence")
	}
	if err := server.Delete(p.DeleteRequest{Urn: personalTokenURN, ID: firstTokenID, Properties: imported.Properties}); err == nil || fixture.WriteCount() != 0 {
		t.Fatal("invisible metadata allowed same-name token takeover")
	}
	remote.items = []api.PersonalAccessTokenResponse{{ID: 9007199254740993, Name: "unique-current-name", CreationTime: 100}}
	if err := server.Delete(p.DeleteRequest{Urn: personalTokenURN, ID: firstTokenID, Properties: imported.Properties}); err != nil {
		t.Fatal(err)
	}
	if remote.selector != "unique-current-name" {
		t.Fatal("metadata-only deletion used stale name or numeric metadata ID")
	}
}

func TestPersonalTokenProtocolUncertaintyBootstrapAndReadErrors(t *testing.T) {
	for _, failure := range []string{"status", "body", "followup", "duplicate", "empty-secret"} {
		t.Run(failure, func(t *testing.T) {
			fixture, remote := personalTokenFixture(t)
			server := tokenProtocolServer(t, fixture, "personalAccessToken", "bootstrap")
			switch failure {
			case "status":
				remote.createStatus = http.StatusCreated
			case "body":
				remote.responseOverride = map[string]string{"notTheToken": "personal-token-secret-sentinel"}
			case "followup":
				remote.failFollowup = true
			case "duplicate":
				remote.duplicateCreated = true
			case "empty-secret":
				remote.secret = ""
			}
			response, err := server.Create(p.CreateRequest{Urn: personalTokenURN, Properties: property.NewMap(nil)})
			if err == nil || strings.Contains(err.Error(), "personal-token-secret-sentinel") || remote.creates != 1 || remote.deletes != 0 || fixture.WriteCount() != 1 {
				t.Fatal("uncertain personal-token creation leaked, replayed, or guessed revocation")
			}
			if failure == "empty-secret" && (response.ID != firstTokenID || response.PartialState == nil || !response.Properties.Get("accessToken").IsNull()) {
				t.Fatal("known personal-token metadata was lost or secret fabricated after unusable response")
			}
		})
	}
	fixture, remote := personalTokenFixture(t)
	server := tokenProtocolServer(t, fixture, "personalAccessToken", remote.secret)
	created, err := server.Create(p.CreateRequest{Urn: personalTokenURN, Properties: property.NewMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Delete(p.DeleteRequest{Urn: personalTokenURN, ID: created.ID, Properties: created.Properties}); err == nil || strings.Contains(err.Error(), remote.secret) || fixture.WriteCount() != 1 {
		t.Fatal("active provider PAT was revoked or leaked")
	}
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusServiceUnavailable} {
		remote.readStatus = status
		if _, err := server.Read(p.ReadRequest{Urn: personalTokenURN, ID: created.ID, Properties: created.Properties}); err == nil {
			t.Fatal("failed user-token listing was treated as global absence")
		}
		if err := server.Delete(p.DeleteRequest{Urn: personalTokenURN, ID: created.ID, Properties: created.Properties}); err == nil || fixture.WriteCount() != 1 {
			t.Fatal("failed personal-token ownership read allowed deletion")
		}
	}
}

func TestPersonalTokenProtocolExpirationValidationAndImmutableDiff(t *testing.T) {
	for _, mode := range []string{"at", "never"} {
		t.Run(mode, func(t *testing.T) {
			fixture, remote := personalTokenFixture(t)
			server := tokenProtocolServer(t, fixture, "personalAccessToken", "bootstrap")
			expiration := property.NewMap(map[string]property.Value{"mode": property.New(mode)})
			if mode == "at" {
				expiration = expiration.Set("at", property.New(float64(4102444800000)))
			}
			args := property.NewMap(map[string]property.Value{"name": property.New("fixed"), "expiration": property.New(expiration), "rotationTrigger": property.New("same")})
			created, err := server.Create(p.CreateRequest{Urn: personalTokenURN, Properties: args})
			if err != nil {
				t.Fatal(err)
			}
			raw := string(remote.body["expiresAt"])
			if mode == "at" && raw != "4102444800000" || mode == "never" && raw != "null" {
				t.Fatal("personal-token expiration mode did not use exact API value/null")
			}
			noop, err := server.Diff(p.DiffRequest{Urn: personalTokenURN, ID: created.ID, State: created.Properties, OldInputs: args, Inputs: args})
			if err != nil || noop.HasChanges || remote.creates != 1 {
				t.Fatal("unchanged personal-token trigger/expiry reminted")
			}
			diff, err := server.Diff(p.DiffRequest{Urn: personalTokenURN, ID: created.ID, State: created.Properties, OldInputs: args, Inputs: args.Set("rotationTrigger", property.New("rotate"))})
			if err != nil || diff.DetailedDiff["rotationTrigger"].Kind != p.UpdateReplace || !diff.DeleteBeforeReplace {
				t.Fatal("personal-token same-name rotation did not report destructive replacement")
			}
		})
	}
	fixture, _ := personalTokenFixture(t)
	server := tokenProtocolServer(t, fixture, "personalAccessToken", "bootstrap")
	for _, args := range []property.Map{
		property.NewMap(map[string]property.Value{"name": property.New("")}),
		property.NewMap(map[string]property.Value{"expiration": property.New(property.NewMap(map[string]property.Value{"mode": property.New("at")}))}),
		property.NewMap(map[string]property.Value{"expiration": property.New(property.NewMap(map[string]property.Value{"mode": property.New("never"), "at": property.New(float64(1))}))}),
	} {
		checked, err := server.Check(p.CheckRequest{Urn: personalTokenURN, Inputs: args})
		if err != nil || len(checked.Failures) == 0 || len(fixture.Records()) != 0 {
			t.Fatal("invalid personal-token options were accepted or contacted API")
		}
	}
}
