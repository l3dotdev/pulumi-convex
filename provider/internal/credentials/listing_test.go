package credentials

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/oapi-codegen/nullable"
)

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Error(err)
	}
}

func fixtureClient(t *testing.T, fixture *testutil.API) *management.Client {
	t.Helper()
	options := fixture.Options("bootstrap-token")
	retries := 0
	options.MaxRetries = &retries
	client, err := management.New(options)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestListKeyMetadataUsesExactScopeAndIncludesManagedKeys(t *testing.T) {
	for _, kind := range []Kind{Deploy, Preview} {
		t.Run(string(kind), func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			scope := Scope{kind, "9007199254740993"}
			path := "/v1/projects/{scope}/list_preview_deploy_keys"
			if kind == Deploy {
				scope.Value = "happy-cloud"
				path = "/v1/deployments/{scope}/list_deploy_keys"
			}
			fixture.Handle(http.MethodGet, path, func(w http.ResponseWriter, r *http.Request) {
				if r.PathValue("scope") != scope.Value {
					t.Error("key listing lost scope precision")
				}
				if kind == Preview {
					if r.URL.Query().Get("includeManaged") != "true" || len(r.URL.Query()) != 1 {
						t.Error("preview key snapshot excluded managed keys or fabricated query controls")
					}
				} else if r.URL.RawQuery != "" {
					t.Error("deploy-key listing added unsupported query controls")
				}
				var managed api.ManagedBy
				if err := json.Unmarshal([]byte(`{"oauthApp":"fixture-app"}`), &managed); err != nil {
					t.Error(err)
				}
				records := []api.PlatformDeployKeyResponse{
					{ID: 0, Name: "ordinary", CreationTime: 100, AllowedActions: []api.PlatformDeployKeyResponseAllowedActions{},
						ExpiresAt: nullable.NewNullNullable[int64](), Creator: nullable.NewNullNullable[int64]()},
					{ID: 9223372036854775807, Name: "managed", CreationTime: 200,
						AllowedActions: []api.PlatformDeployKeyResponseAllowedActions{api.PlatformDeployKeyResponseAllowedActionsDeploymentAiGatewayUse},
						ManagedBy:      nullable.NewNullableWithValue(managed), Creator: nullable.NewNullableWithValue(int64(9007199254740993)),
						ExpiresAt: nullable.NewNullableWithValue(int64(1000))},
				}
				if kind == Deploy {
					writeJSON(t, w, records)
				} else {
					writeJSON(t, w, api.PlatformListPreviewDeployKeysResponse{Items: records})
				}
			})
			result, err := ListMetadata(t.Context(), fixtureClient(t, fixture), scope)
			if err != nil || !result.Complete || result.Scope != scope || len(result.Records) != 2 {
				t.Fatalf("key metadata listing failed: %v", err)
			}
			if result.Records[0].ID != "0" || result.Records[0].Managed || result.Records[0].CreatorID != nil || result.Records[0].ExpiresAt != nil {
				t.Fatal("nullable key metadata was fabricated")
			}
			second := result.Records[1]
			if second.ID != "9223372036854775807" || !second.Managed || second.CreatorID == nil || *second.CreatorID != "9007199254740993" ||
				second.ExpiresAt == nil || *second.ExpiresAt != 1000 || len(second.AllowedActions) != 1 {
				t.Fatal("key metadata lost identity precision or ownership fields")
			}
			if fixture.WriteCount() != 0 {
				t.Fatal("credential metadata read performed a mutation")
			}
		})
	}
}

func TestListMemberMetadataExhaustsPagesBeforeSelectingName(t *testing.T) {
	for _, kind := range []Kind{Personal, Team} {
		t.Run(string(kind), func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			scope := Scope{kind, ""}
			path := "/v1/list_personal_access_tokens"
			if kind == Team {
				scope.Value = "9007199254740993"
				path = "/v1/teams/{scope}/list_access_tokens"
			}
			calls := 0
			fixture.Handle(http.MethodGet, path, func(w http.ResponseWriter, r *http.Request) {
				calls++
				query := r.URL.Query()
				if kind == Team && r.PathValue("scope") != scope.Value {
					t.Error("team listing lost scope precision")
				}
				if query.Get("limit") != "100" {
					t.Error("credential listing omitted bounded page size")
				}
				pagination := api.PaginationMetadata{}
				id := int64(9007199254740993)
				if calls == 1 {
					if query.Has("cursor") || len(query) != 1 {
						t.Error("first page cursor was not omitted")
					}
					pagination = api.PaginationMetadata{HasMore: true, NextCursor: nullable.NewNullableWithValue("next+opaque/=")}
				} else {
					if calls != 2 || query.Get("cursor") != "next+opaque/=" || len(query) != 2 {
						t.Error("member-token continuation was not serialized exactly")
					}
					id = 9223372036854775807
				}
				if kind == Personal {
					writeJSON(t, w, api.PaginatedPersonalAccessTokensResponse{Items: []api.PersonalAccessTokenResponse{{
						ID: id, Name: "duplicate", CreationTime: 100, ExpiresAt: nullable.NewNullableWithValue(int64(1000)),
					}}, Pagination: pagination})
				} else {
					writeJSON(t, w, api.ListTeamAccessTokensResponse{Items: []api.TeamAccessTokenResponse{{
						ID: id, Name: "duplicate", CreationTime: 100, Creator: nullable.NewNullableWithValue(int64(0)),
					}}, Pagination: pagination})
				}
			})
			result, err := ListMetadata(t.Context(), fixtureClient(t, fixture), scope)
			if err != nil || !result.Complete || calls != 2 || len(result.Records) != 2 {
				t.Fatalf("member-token exhaustive listing failed: %v", err)
			}
			if result.Records[0].ID != "9007199254740993" || result.Records[1].ID != "9223372036854775807" {
				t.Fatal("token metadata identity was rounded")
			}
			if kind == Personal && (result.Records[0].ExpiresAt == nil || *result.Records[0].ExpiresAt != 1000) {
				t.Fatal("PAT expiration lost")
			}
			if kind == Team && (result.Records[0].CreatorID == nil || *result.Records[0].CreatorID != "0") {
				t.Fatal("team token creator lost")
			}
			id := Identity{scope, result.Records[0].ID}
			if _, _, err := DeletionSelector(result, id, Secret{}, Active{Secret: "bootstrap"}); err == nil {
				t.Fatal("later-page duplicate name was ignored")
			}
			if fixture.WriteCount() != 0 {
				t.Fatal("credential listing mutated API")
			}
		})
	}
}

func TestListMetadataFailsClosedOnAccessContractAndPaginationErrors(t *testing.T) {
	for _, kind := range []Kind{Deploy, Preview, Personal, Team} {
		for _, failure := range []string{"forbidden", "contract", "invalid-ID", "duplicate-ID"} {
			t.Run(string(kind)+"/"+failure, func(t *testing.T) {
				fixture := testutil.NewAPI(t)
				scope := Scope{kind, "1"}
				path := "/v1/deployments/{scope}/list_deploy_keys"
				switch kind {
				case Deploy:
					scope.Value = "cloud"
				case Preview:
					path = "/v1/projects/{scope}/list_preview_deploy_keys"
				case Personal:
					scope.Value = ""
					path = "/v1/list_personal_access_tokens"
				case Team:
					path = "/v1/teams/{scope}/list_access_tokens"
				}
				fixture.Handle(http.MethodGet, path, func(w http.ResponseWriter, _ *http.Request) {
					if failure == "forbidden" {
						w.WriteHeader(http.StatusForbidden)
						writeJSON(t, w, map[string]string{"code": "sentinel-sensitive-error"})
						return
					}
					if failure == "contract" {
						writeJSON(t, w, map[string]string{"secret": "sentinel-sensitive-error"})
						return
					}
					record := map[string]any{"id": int64(1), "name": "sentinel-sensitive-error", "creationTime": 100, "allowedActions": []string{}}
					if failure == "invalid-ID" {
						record["id"] = int64(-1)
					}
					records := []any{record}
					if failure == "duplicate-ID" {
						records = append(records, record)
					}
					if kind == Deploy {
						writeJSON(t, w, records)
					} else {
						writeJSON(t, w, map[string]any{"items": records, "pagination": map[string]any{"hasMore": false}})
					}
				})
				result, err := ListMetadata(t.Context(), fixtureClient(t, fixture), scope)
				if err == nil || result.Complete || len(result.Records) != 0 || strings.Contains(err.Error(), "sentinel-sensitive-error") {
					t.Fatal("credential metadata failure exposed partial ownership or response material")
				}
				if len(fixture.Records()) != 1 || fixture.WriteCount() != 0 {
					t.Fatal("failed credential listing made unexpected requests")
				}
			})
		}
	}
	for _, kind := range []Kind{Personal, Team} {
		t.Run(string(kind)+"/repeated-cursor", func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			scope := Scope{kind, "1"}
			path := "/v1/teams/{scope}/list_access_tokens"
			if kind == Personal {
				scope.Value = ""
				path = "/v1/list_personal_access_tokens"
			}
			fixture.Handle(http.MethodGet, path, func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(t, w, map[string]any{"items": []any{}, "pagination": map[string]any{"hasMore": true, "nextCursor": "sentinel-cursor"}})
			})
			result, err := ListMetadata(t.Context(), fixtureClient(t, fixture), scope)
			if err == nil || result.Complete || strings.Contains(err.Error(), "sentinel-cursor") || len(fixture.Records()) != 2 {
				t.Fatal("repeated token cursor was not bounded and redacted")
			}
		})
	}
	if _, err := ListMetadata(t.Context(), nil, Scope{Team, "bad"}); err == nil {
		t.Fatal("invalid credential scope reached HTTP")
	}
}
