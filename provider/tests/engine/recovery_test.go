//go:build engine

package engine

import (
	"net/http"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type fixtureRecovery struct {
	pulumi.CustomResourceState
	Outcome           pulumi.StringOutput    `pulumi:"outcome"`
	ObservedIsDefault pulumi.BoolPtrOutput   `pulumi:"observedIsDefault"`
	ObservedProjectID pulumi.StringPtrOutput `pulumi:"observedProjectId"`
	ObservedURL       pulumi.StringPtrOutput `pulumi:"observedUrl"`
}

func recoveryProgram(endpoint string, project bool, key string) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "recovery-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint), "teamId": pulumi.String("1"),
			"insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(0),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		kind := "DeploymentRecovery"
		args := pulumi.Map{"executionKey": pulumi.String(key)}
		if project {
			kind = "ProjectRecovery"
			args["projectId"] = pulumi.String("9007199254740993")
		} else {
			args["deploymentName"] = pulumi.String("cloud")
		}
		var receipt fixtureRecovery
		if err := ctx.RegisterResource("convex:operations:"+kind, "restore", args, &receipt, pulumi.Provider(&provider), pulumi.Version(version.Version)); err != nil {
			return err
		}
		ctx.Export("receiptId", receipt.ID())
		ctx.Export("outcome", receipt.Outcome)
		if !project {
			ctx.Export("observedDefault", receipt.ObservedIsDefault)
			ctx.Export("observedProjectId", receipt.ObservedProjectID)
			ctx.Export("observedUrl", receipt.ObservedURL)
		}
		return nil
	}
}

func TestRecoveryEngineLifecycleHistoricalRefreshAndRetainedInfrastructure(t *testing.T) {
	for _, project := range []bool{true, false} {
		name := "deployment"
		if project {
			name = "project"
		}
		t.Run(name, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			remote := testutil.AttachRecoveries(t, fixture)
			remote.ExpectedToken = "engine-fixture-token"
			if project {
				remote.ProjectActive = false
			}
			harness := newHarness(t, fixture, recoveryProgram(fixture.URL(), project, "explicit-one"))
			planned, err := harness.stack.Preview(t.Context())
			if err != nil || len(fixture.Records()) != 0 {
				t.Fatalf("recovery preview failed or contacted API: %v", err)
			}
			created, err := harness.stack.Up(t.Context())
			if err != nil || fixture.WriteCount() != 1 || created.Outputs["outcome"].Value != "succeeded" {
				t.Fatalf("recovery engine create did not verify target: %v", err)
			}
			id := created.Outputs["receiptId"].Value
			if !project {
				if created.Outputs["observedDefault"].Value != false || created.Outputs["observedProjectId"].Value != "9007199254740993" || created.Outputs["observedUrl"].Value != "https://cloud.eu-west-1.convex.cloud" {
					t.Fatal("recovery changed authoritative default, URL or exact ID")
				}
			}
			before := len(fixture.Records())
			if _, err := harness.stack.Up(t.Context()); err != nil || len(fixture.Records()) != before {
				t.Fatal("unchanged recovery re-executed or performed hidden reads")
			}
			remote.Mu.Lock()
			if project {
				remote.ProjectActive = false
			} else {
				remote.DeploymentActive = false
			}
			remote.Mu.Unlock()
			if _, err := harness.stack.Refresh(t.Context()); err != nil || len(fixture.Records()) != before {
				t.Fatal("historical receipt re-recovered externally deleted infrastructure")
			}
			harness.stack.Workspace().SetProgram(recoveryProgram(fixture.URL(), project, "explicit-after-inspection"))
			if _, err := harness.stack.Preview(t.Context()); err != nil || len(fixture.Records()) != before {
				t.Fatal("replacement recovery preview executed action")
			}
			repeated, err := harness.stack.Up(t.Context())
			if err != nil || repeated.Outputs["receiptId"].Value == id || fixture.WriteCount() != 2 {
				t.Fatal("new explicit intent did not issue one distinct recovery")
			}
			before = len(fixture.Records())
			if _, err := harness.stack.Destroy(t.Context()); err != nil || len(fixture.Records()) != before {
				t.Fatal("destroying recovery receipt deleted restored backend/project")
			}
			remote.Mu.Lock()
			if !remote.ProjectActive || (!project && !remote.DeploymentActive) {
				t.Error("recovered infrastructure was not retained after receipt deletion")
			}
			remote.Mu.Unlock()
			for _, text := range []string{planned.StdOut, planned.StdErr, created.StdOut, created.StdErr, repeated.StdOut, repeated.StdErr} {
				if strings.Contains(text, "engine-fixture-token") || strings.Contains(text, "recovery-secret-sentinel") {
					t.Fatal("recovery diagnostics leaked credentials or raw API body")
				}
			}
		})
	}
}

func TestRecoveryEngineWindowRejectionAndAcceptedObservationFailure(t *testing.T) {
	for _, project := range []bool{true, false} {
		for _, mode := range []string{"outside-window", "observation-failure"} {
			name := "deployment"
			if project {
				name = "project"
			}
			t.Run(name+"/"+mode, func(t *testing.T) {
				fixture := testutil.NewAPI(t)
				remote := testutil.AttachRecoveries(t, fixture)
				if mode == "outside-window" {
					if project {
						remote.ProjectStatus = http.StatusBadRequest
					} else {
						remote.DeploymentStatus = http.StatusBadRequest
					}
				} else {
					if project {
						remote.ProjectReadStatus = http.StatusForbidden
					} else {
						remote.DeploymentReadStatus = http.StatusForbidden
					}
				}
				harness := newHarness(t, fixture, recoveryProgram(fixture.URL(), project, "explicit-one"))
				failed, applyErr := harness.stack.Up(t.Context())
				if applyErr == nil || fixture.WriteCount() != 1 {
					t.Fatal("rejected/incompletely observed recovery succeeded or submitted another action")
				}
				if mode == "observation-failure" {
					before := len(fixture.Records())
					acknowledged, err := harness.stack.Up(t.Context())
					if err != nil || len(fixture.Records()) != before || acknowledged.Outputs["outcome"].Value != "submitted" {
						t.Fatal("accepted recovery resubmitted action or fabricated confirmed observation")
					}
				}
				before := len(fixture.Records())
				if _, err := harness.stack.Destroy(t.Context()); err != nil || len(fixture.Records()) != before {
					t.Fatal("failed recovery cleanup created/deleted a replacement")
				}
				for _, text := range []string{failed.StdOut, failed.StdErr, applyErr.Error()} {
					if strings.Contains(text, "recovery-secret-sentinel") {
						t.Fatal("window rejection exposed raw response body")
					}
				}
			})
		}
	}
}
