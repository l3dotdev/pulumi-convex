package resources_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

const teamTokenURN = resource.URN("urn:pulumi:test::fixtures::convex:index:TeamAccessToken::token")
const teamTokenID = "v1/team-token/9007199254740993/9007199254740993"

func teamTokenInputs() property.Map {
	return property.NewMap(map[string]property.Value{"teamId": property.New("9007199254740993")})
}

func TestTeamTokenProtocol201SecretsMetadataImportAndDeletion(t *testing.T) {
	fixture, remote := accessTokenAPIFixture(t, true)
	server := tokenProtocolServer(t, fixture, "personalAccessToken", "bootstrap")
	if len(fixture.Records()) != 0 {
		t.Fatal("provider configuration performed token discovery")
	}
	checked, err := server.Check(p.CheckRequest{Urn: teamTokenURN, Inputs: teamTokenInputs()})
	if err != nil || len(checked.Failures) != 0 {
		t.Fatal("valid team-token inputs rejected")
	}
	preview, err := server.Create(p.CreateRequest{Urn: teamTokenURN, Properties: checked.Inputs, DryRun: true})
	if err != nil || !preview.Properties.Get("accessToken").IsComputed() || !preview.Properties.Get("accessToken").IsSecret() || len(fixture.Records()) != 0 {
		t.Fatal("team-token preview minted or exposed a credential")
	}
	created, err := server.Create(p.CreateRequest{Urn: teamTokenURN, Properties: checked.Inputs})
	if err != nil || created.ID != teamTokenID || !created.Properties.Get("accessToken").IsSecret() || created.Properties.Get("accessToken").AsString() != remote.secret {
		t.Fatalf("declared 201 team-token response lost secret/scoped identity: %v", err)
	}
	if !strings.HasPrefix(created.Properties.Get("observedName").AsString(), "pulumi-") || len(remote.body) != 1 {
		t.Fatal("team token creation did not use a unique explicit API name or sent unmanaged fields")
	}
	for _, record := range fixture.Records() {
		if record.Path == "/v1/token_details" {
			t.Fatal("PAT unnecessarily required a token-detail variant")
		}
	}
	refreshed, err := server.Read(p.ReadRequest{Urn: teamTokenURN, ID: created.ID, Properties: created.Properties, Inputs: checked.Inputs})
	if err != nil || !refreshed.Properties.Get("accessToken").IsSecret() || refreshed.Properties.Get("accessToken").AsString() != remote.secret ||
		refreshed.Properties.Get("creatorId").AsString() != "9223372036854775807" {
		t.Fatal("team-token refresh lost one-time secret or exact creator identity")
	}
	noop, err := server.Diff(p.DiffRequest{Urn: teamTokenURN, ID: created.ID, State: refreshed.Properties, OldInputs: refreshed.Inputs, Inputs: checked.Inputs})
	if err != nil || noop.HasChanges || remote.creates != 1 {
		t.Fatal("team-token unchanged apply did not converge")
	}
	imported, err := server.Read(p.ReadRequest{Urn: teamTokenURN, ID: created.ID})
	if err != nil || !imported.Properties.Get("accessToken").IsNull() || imported.Inputs.Get("teamId").AsString() != "9007199254740993" {
		t.Fatal("metadata-only team-token import lost scope or fabricated a secret")
	}
	if err := server.Delete(p.DeleteRequest{Urn: teamTokenURN, ID: created.ID, Properties: imported.Properties}); err != nil {
		t.Fatal(err)
	}
	if remote.selector != imported.Properties.Get("observedName").AsString() || remote.selector == firstTokenID {
		t.Fatal("team-token metadata import used an unverified delete selector")
	}
}

func TestTeamTokenProtocolContextRestrictionsAndOAuthTeamVerification(t *testing.T) {
	for _, kind := range []string{"unknown", "projectAccessToken", "teamAccessToken"} {
		t.Run(kind, func(t *testing.T) {
			fixture, _ := accessTokenAPIFixture(t, true)
			server := tokenProtocolServer(t, fixture, kind, "bootstrap")
			checked, err := server.Check(p.CheckRequest{Urn: teamTokenURN, Inputs: teamTokenInputs()})
			if err != nil || len(checked.Failures) == 0 {
				t.Fatal("disallowed team-token creation context passed Check")
			}
			if _, err := server.Create(p.CreateRequest{Urn: teamTokenURN, Properties: teamTokenInputs()}); err == nil || len(fixture.Records()) != 0 {
				t.Fatal("disallowed credential context reached team-token creation or discovery")
			}
		})
	}
	for _, variant := range []string{"team", "project", "wrong-team", "forbidden", "malformed"} {
		t.Run("oauth/"+variant, func(t *testing.T) {
			fixture, remote := accessTokenAPIFixture(t, true)
			server := tokenProtocolServer(t, fixture, "oauth", "oauth-bootstrap")
			switch variant {
			case "team":
			case "project":
				remote.details = api.PlatformTokenDetailsResponse1{Type: api.ProjectToken, ProjectID: 1, ID: 7, Name: "bootstrap", CreateTime: 100}
			case "wrong-team":
				remote.details = api.PlatformTokenDetailsResponse0{Type: api.TeamToken, TeamID: 1, ID: 7, Name: "bootstrap", CreateTime: 100}
			case "forbidden":
				remote.detailStatus = http.StatusForbidden
			case "malformed":
				remote.details = map[string]string{"token": "team-token-secret-sentinel"}
			}
			checked, err := server.Check(p.CheckRequest{Urn: teamTokenURN, Inputs: teamTokenInputs()})
			if err != nil || len(checked.Failures) != 0 || len(fixture.Records()) != 0 {
				t.Fatal("OAuth Check performed discovery or rejected unresolved remote privilege")
			}
			created, err := server.Create(p.CreateRequest{Urn: teamTokenURN, Properties: checked.Inputs})
			if variant == "team" {
				if err != nil || created.ID != teamTokenID || remote.creates != 1 {
					t.Fatalf("verified OAuth team context could not decode/create team token: %v", err)
				}
			} else {
				if err == nil || strings.Contains(err.Error(), "team-token-secret-sentinel") || fixture.WriteCount() != 0 || len(fixture.Records()) != 1 {
					t.Fatal("unverified OAuth family/team allowed creation or leaked metadata")
				}
			}
		})
	}
}

func TestTeamTokenProtocolUnexpectedResponsesAreUncertainWithoutReplay(t *testing.T) {
	for _, failure := range []string{"200", "204", "403", "503", "missing-secret", "missing-type", "followup", "duplicate", "empty-secret"} {
		t.Run(failure, func(t *testing.T) {
			fixture, remote := accessTokenAPIFixture(t, true)
			server := tokenProtocolServer(t, fixture, "personalAccessToken", "bootstrap")
			switch failure {
			case "200":
				remote.createStatus = http.StatusOK
			case "204":
				remote.createStatus = http.StatusNoContent
			case "403":
				remote.createStatus = http.StatusForbidden
			case "503":
				remote.createStatus = http.StatusServiceUnavailable
			case "missing-secret":
				remote.responseOverride = map[string]string{"tokenType": "Bearer", "other": "team-token-secret-sentinel"}
			case "missing-type":
				remote.responseOverride = map[string]string{"accessToken": remote.secret}
			case "followup":
				remote.failFollowup = true
			case "duplicate":
				remote.duplicateCreated = true
			case "empty-secret":
				remote.secret = ""
			}
			created, err := server.Create(p.CreateRequest{Urn: teamTokenURN, Properties: teamTokenInputs()})
			if err == nil || strings.Contains(err.Error(), "team-token-secret-sentinel") || remote.creates != 1 || remote.deletes != 0 || fixture.WriteCount() != 1 {
				t.Fatal("unexpected team-token response was accepted, leaked, replayed, or guessed at revocation")
			}
			if failure == "empty-secret" && (created.ID != teamTokenID || created.PartialState == nil || !created.Properties.Get("accessToken").IsNull()) {
				t.Fatal("known team-token metadata identity was lost after unusable one-time secret")
			}
		})
	}
}

func TestTeamTokenProtocolMetadataOnlyActiveIdentityAndVisibilityProtection(t *testing.T) {
	for _, kind := range []string{"oauth", "teamAccessToken"} {
		t.Run(kind, func(t *testing.T) {
			fixture, remote := accessTokenAPIFixture(t, true)
			server := tokenProtocolServer(t, fixture, kind, "bootstrap-unavailable-on-import")
			remote.items = []api.PersonalAccessTokenResponse{{ID: 9007199254740993, Name: "active-import", CreationTime: 100}}
			remote.details = api.PlatformTokenDetailsResponse0{Type: api.TeamToken, TeamID: 9007199254740993, ID: 9007199254740993, Name: "active-import", CreateTime: 100}
			imported, err := server.Read(p.ReadRequest{Urn: teamTokenURN, ID: teamTokenID})
			if err != nil || !imported.Properties.Get("accessToken").IsNull() {
				t.Fatal("team-token metadata-only read failed")
			}
			if err := server.Delete(p.DeleteRequest{Urn: teamTokenURN, ID: teamTokenID, Properties: imported.Properties}); err == nil || fixture.WriteCount() != 0 {
				t.Fatal("metadata-only active provider identity was revoked")
			}
			remote.details = api.PlatformTokenDetailsResponse0{Type: api.TeamToken, TeamID: 9007199254740993, ID: 7, Name: "independent", CreateTime: 100}
			remote.items = []api.PersonalAccessTokenResponse{{ID: 1, Name: "active-import", CreationTime: 100}}
			if _, err := server.Read(p.ReadRequest{Urn: teamTokenURN, ID: teamTokenID, Properties: imported.Properties}); err == nil {
				t.Fatal("member-visible listing established false global absence")
			}
			if err := server.Delete(p.DeleteRequest{Urn: teamTokenURN, ID: teamTokenID, Properties: imported.Properties}); err == nil || fixture.WriteCount() != 0 {
				t.Fatal("invisible imported team token deleted a same-named visible token")
			}
			remote.items = []api.PersonalAccessTokenResponse{{ID: 9007199254740993, Name: "verified-current-name", CreationTime: 100}}
			if err := server.Delete(p.DeleteRequest{Urn: teamTokenURN, ID: teamTokenID, Properties: imported.Properties}); err != nil {
				t.Fatal(err)
			}
			if remote.selector != "verified-current-name" {
				t.Fatal("supported token context did not resolve verified name selector")
			}
		})
	}
}

func TestTeamTokenProtocolValidationAndProviderTeamDefault(t *testing.T) {
	fixture, _ := accessTokenAPIFixture(t, true)
	server := tokenProtocolServer(t, fixture, "personalAccessToken", "bootstrap")
	for _, args := range []property.Map{
		property.NewMap(nil),
		teamTokenInputs().Set("teamId", property.New("01")),
		teamTokenInputs().Set("name", property.New("")),
		teamTokenInputs().Set("expiration", property.New(property.NewMap(map[string]property.Value{"mode": property.New("at")}))),
	} {
		checked, err := server.Check(p.CheckRequest{Urn: teamTokenURN, Inputs: args})
		if err != nil || len(checked.Failures) == 0 {
			t.Fatal("invalid team-token scope/options accepted")
		}
		if _, err := server.Create(p.CreateRequest{Urn: teamTokenURN, Properties: args}); err == nil || len(fixture.Records()) != 0 {
			t.Fatal("invalid team-token options reached API")
		}
	}
	if err := server.Configure(p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New("bootstrap"), "endpoint": property.New(fixture.URL()), "insecureDevelopment": property.New(true),
		"credentialContext": property.New("personalAccessToken"), "teamId": property.New("9007199254740993"),
	})}); err != nil {
		t.Fatal(err)
	}
	checked, err := server.Check(p.CheckRequest{Urn: teamTokenURN, Inputs: property.NewMap(nil)})
	if err != nil || len(checked.Failures) != 0 || checked.Inputs.Get("teamId").AsString() != "9007199254740993" || len(fixture.Records()) != 0 {
		t.Fatal("team-token provider default lost precision or required discovery")
	}
}

func TestTeamTokenProtocolExpirationScopeDiffAndUnknowns(t *testing.T) {
	fixture, remote := accessTokenAPIFixture(t, true)
	server := tokenProtocolServer(t, fixture, "personalAccessToken", "bootstrap")
	args := teamTokenInputs().Set("expiration", property.New(property.NewMap(map[string]property.Value{"mode": property.New("never")})))
	created, err := server.Create(p.CreateRequest{Urn: teamTokenURN, Properties: args})
	if err != nil || string(remote.body["expiresAt"]) != "null" {
		t.Fatalf("team-token explicit expiration never was not an API null: %v", err)
	}
	diff, err := server.Diff(p.DiffRequest{Urn: teamTokenURN, ID: created.ID, State: created.Properties, OldInputs: args, Inputs: args.Set("teamId", property.New("1"))})
	if err != nil || diff.DetailedDiff["teamId"].Kind != p.UpdateReplace || diff.DeleteBeforeReplace {
		t.Fatal("team-token scope change did not plan independent replacement")
	}
	remote.items[0].ExpiresAt = nullable.NewNullableWithValue(int64(1))
	remote.items[0].LastUsedTime = nullable.NewNullableWithValue(int64(2))
	imported, err := server.Read(p.ReadRequest{Urn: teamTokenURN, ID: created.ID})
	if err != nil || !imported.Properties.Get("accessToken").IsNull() || imported.Properties.Get("expiresAt").AsNumber() != 1 || fixture.WriteCount() != 1 {
		t.Fatal("expired team-token import rotated or fabricated a credential")
	}
	unknown := args.Set("teamId", property.New(property.Computed))
	checked, err := server.Check(p.CheckRequest{Urn: teamTokenURN, Inputs: unknown})
	if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get("teamId").IsComputed() {
		t.Fatal("unknown team-token scope was not preserved")
	}
	before := len(fixture.Records())
	planned, err := server.Create(p.CreateRequest{Urn: teamTokenURN, Properties: checked.Inputs, DryRun: true})
	if err != nil || !planned.Properties.Get("accessToken").IsComputed() || !planned.Properties.Get("accessToken").IsSecret() || len(fixture.Records()) != before {
		t.Fatal("unknown team-token preview substituted authentication or contacted API")
	}
}
