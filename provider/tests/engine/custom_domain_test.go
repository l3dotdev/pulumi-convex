//go:build engine

package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/oapi-codegen/nullable"
	"github.com/pulumi/pulumi/sdk/v3/go/common/apitype"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type domainService struct {
	mu               sync.Mutex
	domains          []api.PlatformCustomDomainResponse
	creates, deletes int
	events           []string
}

func domainEngineFixture(t *testing.T, fixture *testutil.API) *domainService {
	t.Helper()
	service := &domainService{domains: []api.PlatformCustomDomainResponse{}}
	fixture.Handle(http.MethodGet, "/v1/deployments/{deployment}/custom_domains", func(w http.ResponseWriter, r *http.Request) {
		service.mu.Lock()
		defer service.mu.Unlock()
		domains := []api.PlatformCustomDomainResponse{}
		for _, domain := range service.domains {
			if domain.DeploymentName == r.PathValue("deployment") {
				domains = append(domains, domain)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(api.PlatformListCustomDomainsResponse{Domains: domains}); err != nil {
			t.Error(err)
		}
	})
	for _, operation := range []string{"create_custom_domain", "delete_custom_domain"} {
		fixture.Handle(http.MethodPost, "/v1/deployments/{deployment}/"+operation, func(w http.ResponseWriter, r *http.Request) {
			service.mu.Lock()
			defer service.mu.Unlock()
			var body api.PlatformDeleteCustomDomainArgs
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if operation == "create_custom_domain" {
				for _, domain := range service.domains {
					if domain.Domain == body.Domain {
						t.Error("engine attempted to create a conflicting hostname attachment")
						w.WriteHeader(http.StatusConflict)
						return
					}
				}
				service.creates++
				service.events = append(service.events, "create/"+body.Domain+"/"+string(body.RequestDestination))
				service.domains = append(service.domains, api.PlatformCustomDomainResponse{
					CreationTime: 100, DeploymentName: r.PathValue("deployment"), Domain: body.Domain, RequestDestination: body.RequestDestination,
				})
			} else {
				service.deletes++
				service.events = append(service.events, "delete/"+body.Domain+"/"+string(body.RequestDestination))
				found := -1
				for index, domain := range service.domains {
					if domain.DeploymentName == r.PathValue("deployment") && domain.Domain == body.Domain && domain.RequestDestination == body.RequestDestination {
						found = index
						break
					}
				}
				if found == -1 {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				service.domains = append(service.domains[:found], service.domains[found+1:]...)
			}
			w.WriteHeader(http.StatusOK)
		})
	}
	return service
}

func domainOnlyProgram(endpoint string, args pulumi.Map, options ...pulumi.ResourceOption) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "fixture-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint),
			"insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(0),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		var domain fixtureDomain
		opts := append([]pulumi.ResourceOption{pulumi.Provider(&provider), pulumi.Version(version.Version)}, options...)
		if err := ctx.RegisterResource("convex:index:CustomDomain", "fixture-domain", args, &domain, opts...); err != nil {
			return err
		}
		ctx.Export("domainId", domain.ID())
		return nil
	}
}

func TestCustomDomainEngineImportAndIdentityReplacementOrdering(t *testing.T) {
	fixture := testutil.NewAPI(t)
	service := domainEngineFixture(t, fixture)
	service.domains = []api.PlatformCustomDomainResponse{
		{CreationTime: 100, DeploymentName: "fixture-cloud", RequestDestination: api.ConvexCloud, Domain: "api.example.test"},
		{CreationTime: 100, DeploymentName: "fixture-cloud", RequestDestination: api.ConvexSite, Domain: "unrelated.example.test"},
	}
	args := pulumi.Map{"deploymentName": pulumi.String("fixture-cloud"), "requestDestination": pulumi.String("convexCloud"), "domain": pulumi.String("api.example.test")}
	harness := newHarness(t, fixture, domainOnlyProgram(fixture.URL(), args, pulumi.Import(pulumi.ID("v1/domain/fixture-cloud/convexCloud/api.example.test")), pulumi.Protect(false)))
	imported, err := harness.stack.Up(t.Context())
	if err != nil || fixture.WriteCount() != 0 {
		t.Fatalf("domain import mutated API: %v", err)
	}
	harness.stack.Workspace().SetProgram(domainOnlyProgram(fixture.URL(), args))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != 0 {
		t.Fatal("imported domain preview did not converge")
	}
	if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != 0 {
		t.Fatal("imported domain reapply mutated API")
	}
	args["requestDestination"] = pulumi.String("convexSite")
	harness.stack.Workspace().SetProgram(domainOnlyProgram(fixture.URL(), args))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != 0 {
		t.Fatal("destination replacement preview mutated API")
	}
	replaced, err := harness.stack.Up(t.Context())
	if err != nil || replaced.Outputs["domainId"].Value == imported.Outputs["domainId"].Value {
		t.Fatalf("destination change did not replace tuple identity: %v", err)
	}
	service.mu.Lock()
	deleted, created := slices.Index(service.events, "delete/api.example.test/convexCloud"), slices.Index(service.events, "create/api.example.test/convexSite")
	service.mu.Unlock()
	if deleted < 0 || created < deleted {
		t.Fatal("same-hostname replacement did not delete before create")
	}
	before := fixture.WriteCount()
	args["domain"] = pulumi.String("new.example.test")
	harness.stack.Workspace().SetProgram(domainOnlyProgram(fixture.URL(), args))
	if _, err := harness.stack.Preview(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("new-hostname preview mutated API")
	}
	if _, err := harness.stack.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	service.mu.Lock()
	deleted, created = slices.Index(service.events, "delete/api.example.test/convexSite"), slices.Index(service.events, "create/new.example.test/convexSite")
	service.mu.Unlock()
	if created < 0 || deleted < created {
		t.Fatal("new-hostname replacement did not create before delete")
	}
	before = fixture.WriteCount()
	if _, err := harness.stack.Up(t.Context()); err != nil || fixture.WriteCount() != before {
		t.Fatal("replaced hostname did not converge")
	}
	if _, err := harness.stack.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if len(service.domains) != 1 || service.domains[0].Domain != "unrelated.example.test" {
		t.Fatal("domain replacement/deletion affected unrelated attachment")
	}
	assertNoSecret(t, imported.StdOut, imported.StdErr, replaced.StdOut, replaced.StdErr)
}

type fixtureDomain struct {
	pulumi.CustomResourceState
	Verified         pulumi.BoolOutput       `pulumi:"verified"`
	VerificationTime pulumi.Float64PtrOutput `pulumi:"verificationTime"`
}

func domainProgram(endpoint string) pulumi.RunFunc {
	return func(ctx *pulumi.Context) error {
		var provider fixtureProvider
		if err := ctx.RegisterResource("pulumi:providers:convex", "fixture-provider", pulumi.Map{
			"accessToken": pulumi.ToSecret("engine-fixture-token"), "endpoint": pulumi.String(endpoint),
			"teamId": pulumi.String("1"), "insecureDevelopment": pulumi.Bool(true), "maxRetries": pulumi.Int(0),
		}, &provider, pulumi.Version(version.Version)); err != nil {
			return err
		}
		options := []pulumi.ResourceOption{pulumi.Provider(&provider), pulumi.Version(version.Version)}
		var project fixtureProject
		if err := ctx.RegisterResource("convex:index:Project", "fixture-project", pulumi.Map{"name": pulumi.String("Fixture")}, &project, options...); err != nil {
			return err
		}
		var deployment fixtureDeployment
		if err := ctx.RegisterResource("convex:index:Deployment", "fixture-deployment", pulumi.Map{
			"projectId": project.ID(), "deploymentType": pulumi.String("prod"),
		}, &deployment, options...); err != nil {
			return err
		}
		var domain fixtureDomain
		if err := ctx.RegisterResource("convex:index:CustomDomain", "fixture-domain", pulumi.Map{
			"deploymentName": deployment.Name, "requestDestination": pulumi.String("convexCloud"), "domain": pulumi.String("api.example.test"),
		}, &domain, options...); err != nil {
			return err
		}
		ctx.Export("domainId", domain.ID())
		ctx.Export("verified", domain.Verified)
		ctx.Export("verificationTime", domain.VerificationTime)
		return nil
	}
}

func TestCustomDomainEnginePendingVerificationRefreshAndBoundedLifecycle(t *testing.T) {
	fixture, _, _ := deploymentEngineFixture(t)
	service := domainEngineFixture(t, fixture)
	harness := newHarness(t, fixture, domainProgram(fixture.URL()))
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	if _, err := harness.stack.Preview(ctx); err != nil || fixture.WriteCount() != 0 {
		t.Fatalf("dependent domain preview failed or mutated API: %v", err)
	}
	created, err := harness.stack.Up(ctx)
	if err != nil || created.Outputs["verified"].Value != false || created.Outputs["verificationTime"].Value != nil {
		t.Fatalf("domain creation waited for or fabricated DNS verification: %v", err)
	}
	before := fixture.WriteCount()
	noop, err := harness.stack.Up(ctx)
	if err != nil || fixture.WriteCount() != before || noop.Summary.ResourceChanges == nil || (*noop.Summary.ResourceChanges)["update"] != 0 {
		t.Fatalf("pending domain did not converge: %v", err)
	}
	service.mu.Lock()
	service.domains[0].VerificationTime = nullable.NewNullableWithValue(int64(200))
	service.mu.Unlock()
	refreshed, err := harness.stack.Refresh(ctx)
	if err != nil || fixture.WriteCount() != before {
		t.Fatalf("verification refresh mutated API: %v", err)
	}
	// Refresh checkpoints resource outputs without evaluating the program's
	// stack exports. Inspect the resource checkpoint, not stale stack exports.
	exported, err := harness.stack.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var checkpoint apitype.DeploymentV3
	if err := json.Unmarshal(exported.Deployment, &checkpoint); err != nil {
		t.Fatal(err)
	}
	verifiedCheckpoint := false
	for _, resource := range checkpoint.Resources {
		if resource.Type == "convex:index:CustomDomain" && resource.Outputs["verified"] == true &&
			resource.Outputs["verificationTime"] == float64(200) {
			verifiedCheckpoint = true
		}
	}
	if !verifiedCheckpoint {
		t.Fatal("refresh did not checkpoint authoritative verification outputs")
	}
	if _, err := harness.stack.Preview(ctx); err != nil || fixture.WriteCount() != before {
		t.Fatal("verified domain preview triggered remote writes")
	}
	noop, err = harness.stack.Up(ctx)
	if err != nil || fixture.WriteCount() != before || noop.Outputs["domainId"].Value != created.Outputs["domainId"].Value ||
		noop.Outputs["verified"].Value != true || noop.Outputs["verificationTime"].Value != float64(200) {
		t.Fatal("verification caused revalidation, recreation, or another write")
	}
	if _, err := harness.stack.Destroy(ctx); err != nil {
		t.Fatal(err)
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.creates != 1 || service.deletes != 1 || len(service.domains) != 0 {
		t.Fatal("domain lifecycle leaked or unexpectedly recreated an attachment")
	}
	// The strict fixture has no revalidation or DNS mutation routes.
	assertNoSecret(t, created.StdOut, created.StdErr, refreshed.StdOut, refreshed.StdErr, noop.StdOut, noop.StdErr)
}
