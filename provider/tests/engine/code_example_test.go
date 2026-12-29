//go:build engine

package engine

import (
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/pulumi/pulumi/sdk/v3/go/auto"
)

func TestCodeTypeScriptExampleExplicitGraphPreviewModesAndUnknownKeySkip(t *testing.T) {
	for _, mode := range []string{"false", "true"} {
		t.Run(mode, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			root := testutil.CodeWorkspace(t)
			harness := typeScriptExampleHarnessWithPlugin(t, fixture, "code-deployment", auto.ConfigMap{
				"projectName": {Value: "fixture-project"}, "workingDirectory": {Value: root}, "dryRunOnPreview": {Value: mode},
			}, codeTestPlugin)
			preview, err := harness.stack.Preview(t.Context())
			if err != nil || len(fixture.Records()) != 0 {
				t.Fatalf("code example preview touched API/runner or failed graph compilation: %v", err)
			}
			if mode == "true" && !strings.Contains(preview.StdOut+preview.StdErr, "skipped") {
				t.Fatal("opted first graph preview did not visibly skip unresolved target/key")
			}
			if strings.Contains(preview.StdOut+preview.StdErr, "engine-fixture-token") {
				t.Fatal("code graph preview exposed provider credential")
			}
		})
	}
}
