//go:build engine

package engine

import (
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func TestCredentialEngineAmbiguousRotationRetainsOldSecretWithoutReplay(t *testing.T) {
	for _, kind := range []string{"DeployKey", "PreviewDeployKey", "PersonalAccessToken", "TeamAccessToken"} {
		t.Run(kind, func(t *testing.T) {
			var fixture *testutil.API
			var armFailure func()
			var counts func() (created, deleted, remaining int)
			var program func(pulumi.Map) pulumi.RunFunc
			args := pulumi.Map{}
			prefix, idExport, secretField, sentinel := "", "tokenId", "accessToken", "engine-token-secret-"
			if kind == "DeployKey" || kind == "PreviewDeployKey" {
				preview := kind == "PreviewDeployKey"
				var remote *engineKeyService
				fixture, remote = keyEngineFixture(t, preview)
				prefix, idExport, secretField, sentinel = "v1/deploy-key/cloud/", "keyId", "deployKey", "engine-key-secret-"
				args["deploymentName"] = pulumi.String("cloud")
				if preview {
					prefix, secretField = "v1/preview-key/1/", "previewDeployKey"
					args = pulumi.Map{"projectId": pulumi.String("1")}
				}
				armFailure = func() { remote.mu.Lock(); defer remote.mu.Unlock(); remote.failCreateAt = 2 }
				counts = func() (int, int, int) {
					remote.mu.Lock()
					defer remote.mu.Unlock()
					return remote.creates, remote.deletes, len(remote.records)
				}
				program = func(args pulumi.Map) pulumi.RunFunc { return keyProgram(fixture.URL(), preview, args) }
			} else {
				team := kind == "TeamAccessToken"
				var remote *engineTokenService
				fixture, remote = accessTokenEngineFixture(t, team)
				if team {
					prefix = "v1/team-token/1/"
					args["teamId"] = pulumi.String("1")
				}
				armFailure = func() { remote.mu.Lock(); defer remote.mu.Unlock(); remote.failCreateAt = 2 }
				counts = func() (int, int, int) {
					remote.mu.Lock()
					defer remote.mu.Unlock()
					return remote.creates, remote.deletes, len(remote.items)
				}
				program = func(args pulumi.Map) pulumi.RunFunc { return accessTokenProgram(fixture.URL(), team, args) }
			}
			harness := newHarness(t, fixture, program(args))
			created, err := harness.stack.Up(t.Context())
			if err != nil || created.Outputs[idExport].Value != prefix+"1" {
				t.Fatalf("initial credential apply failed: %v", err)
			}
			armFailure()
			args["rotationTrigger"] = pulumi.String("rotate-with-uncertain-response")
			harness.stack.Workspace().SetProgram(program(args))
			before := fixture.WriteCount()
			preview, err := harness.stack.Preview(t.Context())
			if err != nil || fixture.WriteCount() != before {
				t.Fatal("ambiguous-rotation preview mutated credentials")
			}
			failed, err := harness.stack.Up(t.Context())
			if err == nil {
				t.Fatal("uncertain rotation reported success")
			}
			for _, text := range []string{created.StdOut, created.StdErr, preview.StdOut, preview.StdErr, failed.StdOut, failed.StdErr, err.Error()} {
				if strings.Contains(text, sentinel) {
					t.Fatal("ambiguous credential error exposed token material")
				}
			}
			minted, revoked, remaining := counts()
			if minted != 2 || revoked != 0 || remaining != 2 || fixture.WriteCount() != before+1 {
				t.Fatal("ambiguous rotation replayed create or revoked old/guessed material")
			}
			assertEncryptedCredential(t, harness, "convex:index:"+kind, prefix+"1", secretField, sentinel)
			before = fixture.WriteCount()
			refreshed, err := harness.stack.Refresh(t.Context())
			if err != nil || fixture.WriteCount() != before {
				t.Fatalf("post-failure refresh reminted or lost old metadata: %v", err)
			}
			assertEncryptedCredential(t, harness, "convex:index:"+kind, prefix+"1", secretField, sentinel)
			destroyed, err := harness.stack.Destroy(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{refreshed.StdOut, refreshed.StdErr, destroyed.StdOut, destroyed.StdErr} {
				if strings.Contains(text, sentinel) {
					t.Fatal("post-failure refresh/destroy diagnostics exposed credential material")
				}
			}
			minted, revoked, remaining = counts()
			if minted != 2 || revoked != 1 || remaining != 1 {
				t.Fatal("destroy guessed ownership of the uncertain replacement credential")
			}
			// The uncorrelated second fixture credential intentionally remains.
			// No remote identity/secret was fabricated to silently clean it up.
		})
	}
}
