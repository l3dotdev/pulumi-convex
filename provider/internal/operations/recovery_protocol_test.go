package operations_test

import (
	"net/http"
	"strings"
	"testing"

	convex "github.com/l3dev/pulumi-convex/provider/internal/provider"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/integration"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func recoveryServer(t *testing.T, fixture *testutil.API) integration.Server {
	t.Helper()
	provider, err := convex.New()
	if err != nil {
		t.Fatal(err)
	}
	server := testutil.Protocol(t, provider)
	if err := server.Configure(p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New("recovery-fixture-token"), "endpoint": property.New(fixture.URL()), "insecureDevelopment": property.New(true),
		"teamId": property.New("1"), "maxRetries": property.New(float64(0)),
	})}); err != nil {
		t.Fatal(err)
	}
	return server
}

func recoveryInputs(project bool) property.Map {
	values := property.NewMap(map[string]property.Value{"executionKey": property.New("explicit-one")})
	if project {
		return values.Set("projectId", property.New("9007199254740993"))
	}
	return values.Set("deploymentName", property.New("cloud"))
}

func recoveryURN(project bool) resource.URN {
	kind := "DeploymentRecovery"
	if project {
		kind = "ProjectRecovery"
	}
	return resource.URN("urn:pulumi:test::recovery::convex:operations:" + kind + "::restore")
}

func TestRecoveryProtocolConfirmedObservationNoOpAndNoSettingsRepair(t *testing.T) {
	for _, project := range []bool{true, false} {
		name := "deployment"
		if project {
			name = "project"
		}
		t.Run(name, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			remote := testutil.AttachRecoveries(t, fixture)
			remote.ExpectedToken = "recovery-fixture-token"
			server := recoveryServer(t, fixture)
			urn := recoveryURN(project)
			checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: recoveryInputs(project)})
			if err != nil || len(checked.Failures) != 0 || checked.Inputs.Get("teamId").AsString() != "1" {
				t.Fatal("recovery Check lost explicit provider team default")
			}
			planned, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs, DryRun: true})
			if err != nil || planned.ID != "" || !planned.Properties.Get("receiptId").IsComputed() || len(fixture.Records()) != 0 {
				t.Fatal("recovery preview fabricated history or contacted API")
			}
			created, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs})
			if err != nil || created.Properties.Get("outcome").AsString() != "succeeded" || fixture.WriteCount() != 1 {
				t.Fatalf("recovery did not confirm same scoped object: %v", err)
			}
			if project {
				if created.Properties.Get("observedName").AsString() != "Recovered project" || remote.ProjectReads != 1 || remote.DeploymentReads != 0 {
					t.Fatal("project recovery claimed deployment restoration or lost observation")
				}
			} else {
				if created.Properties.Get("observedProjectId").AsString() != "9007199254740993" ||
					created.Properties.Get("observedDeploymentId").AsString() != "9223372036854775807" ||
					created.Properties.Get("observedUrl").AsString() != "https://cloud.eu-west-1.convex.cloud" ||
					created.Properties.Get("observedIsDefault").AsBool() || !created.Properties.Get("observedExpiresAt").IsNull() ||
					remote.ProjectReads != 1 || remote.DeploymentReads != 1 {
					t.Fatal("deployment recovery fabricated default/expiration/domain restoration or lost exact metadata")
				}
			}
			before := len(fixture.Records())
			read, err := server.Read(p.ReadRequest{Urn: urn, ID: created.ID, Properties: created.Properties, Inputs: checked.Inputs})
			if err != nil || !read.Properties.Equals(created.Properties) || len(fixture.Records()) != before {
				t.Fatal("receipt refresh recovered again or rewrote history")
			}
			diff, err := server.Diff(p.DiffRequest{Urn: urn, ID: created.ID, State: read.Properties, Inputs: checked.Inputs, OldInputs: checked.Inputs})
			if err != nil || diff.HasChanges {
				t.Fatal("confirmed recovery did not converge")
			}
			if err := server.Delete(p.DeleteRequest{Urn: urn, ID: created.ID, Properties: created.Properties}); err != nil || len(fixture.Records()) != before {
				t.Fatal("receipt deletion deleted restored infrastructure")
			}
		})
	}
}

func TestRecoveryProtocolExpiredRejectedAndUncertainNeverCreateFallback(t *testing.T) {
	for _, project := range []bool{true, false} {
		for _, status := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusGone, http.StatusForbidden, http.StatusServiceUnavailable} {
			fixture := testutil.NewAPI(t)
			remote := testutil.AttachRecoveries(t, fixture)
			remote.ProjectActive = false
			if project {
				remote.ProjectStatus = status
			} else {
				remote.DeploymentStatus = status
			}
			if status == http.StatusServiceUnavailable {
				remote.ApplyBeforeFailure = true
			}
			server := recoveryServer(t, fixture)
			urn := recoveryURN(project)
			raw := recoveryInputs(project).Set("teamId", property.New("1"))
			response, err := server.Create(p.CreateRequest{Urn: urn, Properties: raw})
			if err == nil || strings.Contains(err.Error(), "recovery-secret-sentinel") || fixture.WriteCount() != 1 ||
				remote.ProjectReads != 0 || remote.DeploymentReads != 0 {
				t.Fatal("rejected/uncertain recovery queried unconfirmed state, retried, leaked diagnostics, or created replacement")
			}
			if status == http.StatusServiceUnavailable {
				if response.ID == "" || response.PartialState == nil || response.Properties.Get("outcome").AsString() != "uncertain" {
					t.Fatal("uncertain recovery lost its receipt")
				}
				updated, err := server.Update(p.UpdateRequest{Urn: urn, ID: response.ID, State: response.Properties, Inputs: raw})
				if err == nil || updated.PartialState == nil || fixture.WriteCount() != 1 {
					t.Fatal("uncertain recovery reconciliation submitted another action")
				}
			} else if response.ID != "" || response.PartialState != nil {
				t.Fatal("expired/denied recovery invented accepted state")
			}
		}
	}
}

func TestRecoveryProtocolAcceptedButUnverifiedRetainsSubmittedReceipt(t *testing.T) {
	for _, failure := range []string{"project-forbidden", "project-wrong-id", "project-wrong-team", "deployment-missing", "deployment-local", "deployment-wrong-name", "deployment-other-team", "deployment-bad-url", "deployment-bad-id"} {
		t.Run(failure, func(t *testing.T) {
			fixture := testutil.NewAPI(t)
			remote := testutil.AttachRecoveries(t, fixture)
			project := strings.HasPrefix(failure, "project-")
			switch failure {
			case "project-forbidden":
				remote.ProjectReadStatus = http.StatusForbidden
			case "project-wrong-id":
				remote.Project.ID++
			case "project-wrong-team", "deployment-other-team":
				remote.Project.TeamID = 2
			case "deployment-missing":
				remote.DeploymentReadStatus = http.StatusNotFound
			case "deployment-local":
				remote.Local = true
			case "deployment-wrong-name":
				remote.Cloud.Name = "different"
			case "deployment-bad-url":
				remote.Cloud.DeploymentURL = "http://unsafe.example.test"
			case "deployment-bad-id":
				remote.Cloud.ID = -1
			}
			server := recoveryServer(t, fixture)
			urn := recoveryURN(project)
			raw := recoveryInputs(project).Set("teamId", property.New("1"))
			created, err := server.Create(p.CreateRequest{Urn: urn, Properties: raw})
			if err == nil || created.ID == "" || created.PartialState == nil || created.Properties.Get("outcome").AsString() != "submitted" || fixture.WriteCount() != 1 {
				t.Fatal("accepted but unconfirmed recovery lost evidence or claimed verified success")
			}
			before := len(fixture.Records())
			updated, err := server.Update(p.UpdateRequest{Urn: urn, ID: created.ID, State: created.Properties, Inputs: raw})
			if err != nil || updated.Properties.Get("outcome").AsString() != "submitted" || len(fixture.Records()) != before {
				t.Fatal("follow-up observation repair resubmitted recovery")
			}
		})
	}
}

func TestRecoveryProtocolInvalidSelectorsAndUnknownPreviewsNeverSubmit(t *testing.T) {
	fixture := testutil.NewAPI(t)
	server := recoveryServer(t, fixture)
	for _, project := range []bool{true, false} {
		urn := recoveryURN(project)
		raw := recoveryInputs(project)
		selector := "deploymentName"
		if project {
			selector = "projectId"
		}
		for _, invalid := range []property.Map{raw.Set("teamId", property.New("-1")), raw.Set("teamId", property.New("01")), raw.Set(selector, property.New("../invalid"))} {
			checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: invalid})
			if err != nil || len(checked.Failures) == 0 {
				t.Fatal("invalid recovery target/scope accepted")
			}
		}
		for _, field := range []string{"teamId", selector, "executionKey"} {
			checked, err := server.Check(p.CheckRequest{Urn: urn, Inputs: raw.Set(field, property.New(property.Computed))})
			if err != nil || len(checked.Failures) != 0 || !checked.Inputs.Get(field).IsComputed() {
				t.Fatal("recovery Check replaced unknown prerequisite with old/default values")
			}
			if _, err := server.Create(p.CreateRequest{Urn: urn, Properties: checked.Inputs, DryRun: true}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(fixture.Records()) != 0 {
		t.Fatal("invalid/unknown preview recovery contacted API")
	}
}
