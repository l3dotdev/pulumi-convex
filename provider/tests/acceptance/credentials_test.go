//go:build acceptance

package acceptance_test

import (
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/acceptance"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestCredentialAcceptance(t *testing.T) {
	// Require runs before any parent infrastructure or token API call.
	run := acceptance.Require(t, acceptance.Credentials)
	server := configurationAcceptanceServer(t, run)
	project := createDeploymentAcceptanceProject(t, run, server, "keys")
	backend := createConfigurationAcceptanceDeployment(t, run, server)
	for _, test := range []struct {
		token, secret string
		kind          acceptance.Kind
		scope         property.Map
	}{
		{"DeployKey", "deployKey", acceptance.DeployKeyKind, property.NewMap(map[string]property.Value{"deploymentName": property.New(backend),
			"allowedActions": property.New([]property.Value{property.New("deployment:deploy")})})},
		{"PreviewDeployKey", "previewDeployKey", acceptance.PreviewKeyKind, property.NewMap(map[string]property.Value{"projectId": property.New(project)})},
		{"PersonalAccessToken", "accessToken", acceptance.PersonalTokenKind, property.NewMap(nil)},
		{"TeamAccessToken", "accessToken", acceptance.TeamTokenKind, property.NewMap(map[string]property.Value{"teamId": property.New(run.TeamID())})},
	} {
		t.Run(test.token, func(t *testing.T) {
			// Each replacement gets a new issued name and immediate receipt.
			var oldInputs, oldState property.Map
			var oldID string
			var oldURN resource.URN
			for generation := range 2 {
				name, err := run.Name("credential")
				if err != nil {
					t.Fatal(err)
				}
				urn := resource.URN("urn:pulumi:acceptance::run-owned::convex:index:" + test.token + "::" + name)
				inputs := test.scope.Set("name", property.New(name)).
					Set("rotationTrigger", property.New(name)).
					Set("expiration", property.New(property.NewMap(map[string]property.Value{
						"mode": property.New("at"), "at": property.New(float64(time.Now().Add(2 * time.Hour).UnixMilli())),
					})))
				checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: inputs})
				if err != nil || len(checked.Failures) != 0 {
					t.Fatalf("credential acceptance inputs rejected: %v", err)
				}
				if generation > 0 {
					diff, err := server.Diff(p.DiffRequest{Urn: oldURN, ID: oldID, State: oldState, OldInputs: oldInputs, Inputs: checked.Inputs})
					if err != nil || !diff.HasChanges || diff.DeleteBeforeReplace || diff.DetailedDiff["rotationTrigger"].Kind != p.UpdateReplace {
						t.Fatal("new-name credential rotation did not plan safe replacement")
					}
				}
				created, createErr := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs})
				if created.ID != "" {
					var secret *string
					if value := created.Properties.Get(test.secret); value.IsString() {
						text := value.AsString()
						secret = &text
					}
					if err := run.TrackCredential(acceptance.Object{Kind: test.kind, ID: created.ID, Name: name, TeamID: run.TeamID()}, secret); err != nil {
						t.Fatal(err)
					}
				}
				if createErr != nil {
					t.Fatal(createErr)
				}
				if created.ID == "" || !created.Properties.Get(test.secret).IsSecret() || !created.Properties.Get(test.secret).IsString() {
					t.Fatal("credential create lost identity or secret classification")
				}
				refreshed, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID, Properties: created.Properties, Inputs: checked.Inputs})
				if err != nil || !refreshed.Properties.Get(test.secret).Equals(created.Properties.Get(test.secret)) {
					t.Fatal("credential refresh lost its retained secret")
				}
				imported, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID})
				if err != nil || !imported.Properties.Get(test.secret).IsNull() {
					t.Fatal("metadata-only credential import fabricated a secret")
				}
				noop, err := server.Diff(p.DiffRequest{Urn: urn, ID: created.ID, State: refreshed.Properties, OldInputs: refreshed.Inputs, Inputs: checked.Inputs})
				if err != nil || noop.HasChanges {
					t.Fatal("unchanged credential input/rotation trigger did not converge")
				}
				if generation > 0 {
					if created.ID == oldID {
						t.Fatal("replacement credential reused prior metadata identity")
					}
					if err := server.Delete(p.DeleteRequest{Urn: oldURN, ID: oldID, Properties: oldState}); err != nil {
						t.Fatal(err)
					}
				}
				oldID, oldURN, oldInputs, oldState = created.ID, urn, checked.Inputs, created.Properties
			}
			if err := server.Delete(p.DeleteRequest{Urn: oldURN, ID: oldID, Properties: oldState}); err != nil {
				t.Fatal(err)
			}
			if err := server.Delete(p.DeleteRequest{Urn: oldURN, ID: oldID, Properties: oldState}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
