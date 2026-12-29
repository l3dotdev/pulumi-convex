package acceptance

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/credentials"
)

func TestCredentialGateRequiresSeparateIntentAndDedicatedPATAccount(t *testing.T) {
	reads := 0
	_, skipped, err := Load(Credentials, func(key string) string {
		if key == "CONVEX_ACCEPTANCE" || key == "CONVEX_ACCEPTANCE_PRIVILEGED" {
			return "1"
		}
		if strings.Contains(key, "TOKEN") {
			reads++
		}
		return ""
	})
	if err != nil || skipped == "" || reads != 0 {
		t.Fatal("credential gate consulted secrets before separate authorization")
	}
	for _, missing := range []string{"CONVEX_ACCEPTANCE_DEDICATED_ACCOUNT", "CONVEX_ACCEPTANCE_CREDENTIAL_CONTEXT"} {
		env := validEnvironment(t)
		env["CONVEX_ACCEPTANCE_PRIVILEGED"], env["CONVEX_ACCEPTANCE_CREDENTIALS"], env["CONVEX_ACCEPTANCE_DEDICATED_ACCOUNT"] = "1", "1", "1"
		env["CONVEX_ACCEPTANCE_CREDENTIAL_CONTEXT"] = "personalAccessToken"
		delete(env, missing)
		if _, _, err := Load(Credentials, func(key string) string { return env[key] }); err == nil {
			t.Fatal("unsafe credential acceptance configuration accepted")
		}
	}
}

func TestCredentialReceiptsAndIndependentCleanupForAllFamilies(t *testing.T) {
	for _, test := range []struct {
		kind                          Kind
		identity, scope, list, remove string
	}{
		{DeployKeyKind, "v1/deploy-key/cloud/2", "cloud", "/v1/deployments/cloud/list_deploy_keys", "/v1/deployments/cloud/delete_deploy_key"},
		{PreviewKeyKind, "v1/preview-key/1/2", "1", "/v1/projects/1/list_preview_deploy_keys", "/v1/projects/1/delete_preview_deploy_key"},
		{PersonalTokenKind, "2", "", "/v1/list_personal_access_tokens", "/v1/delete_personal_access_token"},
		{TeamTokenKind, "v1/team-token/1/2", "1", "/v1/teams/1/list_access_tokens", "/v1/teams/1/delete_access_token"},
	} {
		t.Run(string(test.kind), func(t *testing.T) {
			run, fixture := fixtureRun(t)
			run.config.scope = Credentials
			if test.kind == DeployKeyKind || test.kind == PreviewKeyKind {
				parentKind := ProjectKind
				if test.kind == DeployKeyKind {
					parentKind = DeploymentKind
				}
				name, err := run.Name("parent")
				if err != nil {
					t.Fatal(err)
				}
				if err := run.Track(Object{Kind: parentKind, ID: test.scope, Name: name, TeamID: run.TeamID()}, func(context.Context, string) error { return nil }); err != nil {
					t.Fatal(err)
				}
			}
			name, err := run.Name("credential")
			if err != nil {
				t.Fatal(err)
			}
			fixture.Handle(http.MethodGet, test.list, func(w http.ResponseWriter, r *http.Request) {
				if test.kind == PreviewKeyKind && r.URL.Query().Get("includeManaged") != "true" {
					t.Error("cleanup did not include managed preview keys")
				}
				record := map[string]any{"id": 2, "name": name, "creationTime": 100, "allowedActions": []string{}}
				var response any = []any{record}
				if test.kind != DeployKeyKind {
					response = map[string]any{"items": []any{record}, "pagination": map[string]any{"hasMore": false}}
				}
				w.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(w).Encode(response); err != nil {
					t.Error(err)
				}
			})
			deletes := 0
			fixture.Handle(http.MethodPost, test.remove, func(w http.ResponseWriter, r *http.Request) {
				deletes++
				var body struct {
					ID string `json:"id"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body.ID != "owned-secret-sentinel" {
					t.Error("cleanup guessed a metadata-ID/name selector instead of using its owned secret")
				}
				w.WriteHeader(http.StatusOK)
			})
			secret := "owned-secret-sentinel"
			if err := run.TrackCredential(Object{Kind: test.kind, ID: test.identity, Name: name, TeamID: run.TeamID()}, &secret); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(run.path)
			if err != nil || strings.Contains(string(data), secret) || !strings.Contains(string(data), test.identity) {
				t.Fatal("credential receipt lost metadata or persisted a secret")
			}
			if err := run.Close(); err != nil || deletes != 1 {
				t.Fatalf("credential independent cleanup failed: %v", err)
			}
			if err := run.Close(); err != nil || deletes != 1 {
				t.Fatal("completed credential cleanup replayed")
			}
		})
	}
}

func TestCredentialTrackingRefusesForeignParentsAndActiveBootstrap(t *testing.T) {
	run, fixture := fixtureRun(t)
	name, err := run.Name("credential")
	if err != nil {
		t.Fatal(err)
	}
	object := Object{Kind: DeployKeyKind, ID: "v1/deploy-key/foreign/2", Name: name, TeamID: run.TeamID()}
	if err := run.TrackCredential(object, nil); err == nil {
		t.Fatal("ordinary acceptance registered credential cleanup")
	}
	run.config.scope = Credentials
	if err := run.TrackCredential(object, nil); err == nil || len(fixture.Records()) != 0 {
		t.Fatal("credential cleanup accepted an unowned deployment")
	}
	id := credentials.Identity{Scope: credentials.Scope{Kind: credentials.Personal}, MetadataID: "2"}
	secret, err := credentials.BindSecret(id, run.config.accessToken)
	if err != nil {
		t.Fatal(err)
	}
	fixture.Handle(http.MethodGet, "/v1/list_personal_access_tokens", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":2,"name":"active","creationTime":100}],"pagination":{"hasMore":false}}`))
	})
	if err := deleteOwnedCredential(t.Context(), run.client, id, secret, credentials.Active{Secret: run.config.accessToken}); err == nil || fixture.WriteCount() != 0 {
		t.Fatal("acceptance cleanup revoked its bootstrap PAT")
	}
}
