package resources

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

type domainFixture struct {
	mu               sync.Mutex
	domains          []api.PlatformCustomDomainResponse
	status           int
	failAfterCreate  bool
	creates, deletes int
}

func newDomainFixture(t *testing.T) (context.Context, *testutil.API, *domainFixture) {
	t.Helper()
	ctx, fixture, _ := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
	remote := &domainFixture{domains: []api.PlatformCustomDomainResponse{}}
	fixture.Handle(http.MethodGet, "/v1/deployments/{deployment}/custom_domains", func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		if remote.status != 0 {
			w.WriteHeader(remote.status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(api.PlatformListCustomDomainsResponse{Domains: remote.domains}); err != nil {
			t.Error(err)
		}
	})
	for _, operation := range []string{"create_custom_domain", "delete_custom_domain"} {
		fixture.Handle(http.MethodPost, "/v1/deployments/{deployment}/"+operation, func(w http.ResponseWriter, r *http.Request) {
			remote.mu.Lock()
			defer remote.mu.Unlock()
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if len(body) != 2 || body["domain"] == nil || body["requestDestination"] == nil {
				t.Error("domain mutation did not use only the exact tuple selector")
			}
			var selector api.PlatformDeleteCustomDomainArgs
			encoded, err := json.Marshal(body)
			if err != nil {
				t.Error(err)
			}
			if err := json.Unmarshal(encoded, &selector); err != nil {
				t.Error(err)
			}
			if operation == "create_custom_domain" {
				remote.creates++
				remote.domains = append(remote.domains, api.PlatformCustomDomainResponse{
					CreationTime: 100, DeploymentName: r.PathValue("deployment"),
					RequestDestination: selector.RequestDestination, Domain: selector.Domain,
				})
				if remote.failAfterCreate {
					remote.status = http.StatusServiceUnavailable
				}
			} else {
				remote.deletes++
				found := -1
				for index, domain := range remote.domains {
					if domain.Domain == selector.Domain && domain.RequestDestination == selector.RequestDestination {
						found = index
						break
					}
				}
				if found == -1 {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				remote.domains = append(remote.domains[:found], remote.domains[found+1:]...)
			}
			w.WriteHeader(http.StatusOK)
		})
	}
	return ctx, fixture, remote
}

func TestCustomDomainLifecycleImportAndTupleIsolation(t *testing.T) {
	t.Parallel()
	for _, destination := range []RequestDestination{CloudDestination, SiteDestination} {
		t.Run(string(destination), func(t *testing.T) {
			ctx, fixture, remote := newDomainFixture(t)
			remote.domains = append(remote.domains, api.PlatformCustomDomainResponse{
				CreationTime: 100, DeploymentName: "calm-cow-456", RequestDestination: api.ConvexSite, Domain: "unrelated.example.test",
			})
			args := CustomDomainArgs{DeploymentName: "calm-cow-456", RequestDestination: destination, Domain: "api.example.test"}
			resource := &CustomDomain{}
			if _, err := resource.Create(ctx, infer.CreateRequest[CustomDomainArgs]{Inputs: args, DryRun: true}); err != nil || len(fixture.Records()) != 0 {
				t.Fatal("custom domain preview contacted API")
			}
			created, err := resource.Create(ctx, infer.CreateRequest[CustomDomainArgs]{Inputs: args})
			if err != nil || created.ID != "v1/domain/calm-cow-456/"+string(destination)+"/api.example.test" ||
				created.Output.CreationTime == nil || created.Output.Verified == nil || *created.Output.Verified {
				t.Fatalf("custom domain creation failed to record pending metadata: %v", err)
			}
			imported, err := resource.Read(ctx, infer.ReadRequest[CustomDomainArgs, CustomDomainState]{ID: created.ID})
			if err != nil || imported.Inputs != args || imported.ID != created.ID {
				t.Fatalf("domain import tuple changed: %v", err)
			}
			diff, err := resource.Diff(ctx, infer.DiffRequest[CustomDomainArgs, CustomDomainState]{Inputs: imported.Inputs, State: imported.State})
			if err != nil || diff.HasChanges || fixture.WriteCount() != 1 {
				t.Fatal("domain import/reapply did not converge")
			}
			if _, err := resource.Delete(ctx, infer.DeleteRequest[CustomDomainState]{ID: created.ID, State: created.Output}); err != nil {
				t.Fatal(err)
			}
			if _, err := resource.Delete(ctx, infer.DeleteRequest[CustomDomainState]{ID: created.ID, State: created.Output}); err != nil {
				t.Fatal(err)
			}
			read, err := resource.Read(ctx, infer.ReadRequest[CustomDomainArgs, CustomDomainState]{ID: created.ID})
			if err != nil || read.ID != "" || fixture.WriteCount() != 2 {
				t.Fatal("domain absence/delete was not idempotent")
			}
			remote.mu.Lock()
			defer remote.mu.Unlock()
			if len(remote.domains) != 1 || remote.domains[0].Domain != "unrelated.example.test" || remote.deletes != 1 {
				t.Fatal("deletion affected an unrelated domain")
			}
		})
	}
}

func TestCustomDomainConflictsAmbiguityAndAccessFailures(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDomainFixture(t)
	args := CustomDomainArgs{DeploymentName: "calm-cow-456", RequestDestination: CloudDestination, Domain: "api.example.test"}
	id, _, err := customDomainIdentity(args)
	if err != nil {
		t.Fatal(err)
	}
	domain := api.PlatformCustomDomainResponse{CreationTime: 100, DeploymentName: args.DeploymentName,
		RequestDestination: api.ConvexCloud, Domain: args.Domain}
	remote.domains = []api.PlatformCustomDomainResponse{domain}
	resource := &CustomDomain{}
	if _, err := resource.Create(ctx, infer.CreateRequest[CustomDomainArgs]{Inputs: args}); err == nil || fixture.WriteCount() != 0 {
		t.Fatal("create silently adopted existing attachment")
	}
	remote.mu.Lock()
	remote.domains = append(remote.domains, domain)
	remote.mu.Unlock()
	if _, err := resource.Read(ctx, infer.ReadRequest[CustomDomainArgs, CustomDomainState]{ID: id}); err == nil {
		t.Fatal("duplicate attachment was not ambiguous")
	}
	if _, err := resource.Delete(ctx, infer.DeleteRequest[CustomDomainState]{ID: id}); err == nil || fixture.WriteCount() != 0 {
		t.Fatal("ambiguous selector was used for deletion")
	}
	remote.mu.Lock()
	remote.domains, remote.status = nil, http.StatusForbidden
	remote.mu.Unlock()
	_, err = resource.Read(ctx, infer.ReadRequest[CustomDomainArgs, CustomDomainState]{ID: id})
	var failure *management.Failure
	if !errors.As(err, &failure) || failure.Kind != management.Authorization {
		t.Fatal("forbidden domain read became absence")
	}
	if _, err := resource.Delete(ctx, infer.DeleteRequest[CustomDomainState]{ID: id}); err == nil || fixture.WriteCount() != 0 {
		t.Fatal("forbidden domain read permitted deletion")
	}
	remote.mu.Lock()
	remote.status = http.StatusNotFound
	remote.mu.Unlock()
	if _, err := resource.Delete(ctx, infer.DeleteRequest[CustomDomainState]{ID: id}); err != nil {
		t.Fatal("missing parent did not permit idempotent domain removal")
	}
}

func TestCustomDomainReplacementOrderingAndConflicts(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDomainFixture(t)
	args := CustomDomainArgs{DeploymentName: "calm-cow-456", RequestDestination: CloudDestination, Domain: "api.example.test"}
	state := CustomDomainState{CustomDomainArgs: args, CreationTime: pointer(float64(100))}
	remote.domains = []api.PlatformCustomDomainResponse{{CreationTime: 100, DeploymentName: args.DeploymentName,
		RequestDestination: api.ConvexCloud, Domain: args.Domain}}
	resource := &CustomDomain{}
	desired := args
	desired.RequestDestination = SiteDestination
	diff, err := resource.Diff(ctx, infer.DiffRequest[CustomDomainArgs, CustomDomainState]{State: state, Inputs: desired})
	if err != nil || !diff.DeleteBeforeReplace || diff.DetailedDiff["requestDestination"].Kind != p.UpdateReplace || fixture.WriteCount() != 0 {
		t.Fatal("moving a hostname to another destination did not plan safe replacement")
	}
	desired = args
	desired.Domain = "new.example.test"
	diff, err = resource.Diff(ctx, infer.DiffRequest[CustomDomainArgs, CustomDomainState]{State: state, Inputs: desired})
	if err != nil || diff.DeleteBeforeReplace || diff.DetailedDiff["domain"].Kind != p.UpdateReplace {
		t.Fatal("new hostname did not permit create-before-delete")
	}
	remote.mu.Lock()
	remote.domains = append(remote.domains, api.PlatformCustomDomainResponse{CreationTime: 100,
		DeploymentName: args.DeploymentName, RequestDestination: api.ConvexSite, Domain: desired.Domain})
	remote.mu.Unlock()
	if _, err := resource.Diff(ctx, infer.DiffRequest[CustomDomainArgs, CustomDomainState]{State: state, Inputs: desired}); err == nil || fixture.WriteCount() != 0 {
		t.Fatal("preview missed target-hostname conflict or mutated attachments")
	}
	id, _, _ := customDomainIdentity(args)
	if _, err := resource.Update(ctx, infer.UpdateRequest[CustomDomainArgs, CustomDomainState]{ID: id, State: state, Inputs: desired}); err == nil {
		t.Fatal("identity change updated rather than replaced")
	}
}

func TestCustomDomainValidationUnknownsAndPartialMetadata(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDomainFixture(t)
	resource := &CustomDomain{}
	unknown, err := resource.Check(ctx, infer.CheckRequest{NewInputs: property.NewMap(map[string]property.Value{
		"deploymentName": property.New(property.Computed), "requestDestination": property.New(property.Computed), "domain": property.New(property.Computed),
	})})
	if err != nil || len(unknown.Failures) != 0 || len(fixture.Records()) != 0 {
		t.Fatal("domain unknowns were rejected or evaluated remotely")
	}
	for _, domain := range []string{"https://secret-sentinel@example.test", "example.test/path", "bad host", "127.0.0.1", "*.example.test", "-bad.test", "bad-.test", "a..test", strings.Repeat("a", 64) + ".test"} {
		if _, err := canonicalDomain(domain); err == nil || strings.Contains(err.Error(), "secret-sentinel") {
			t.Fatal("invalid/secret-bearing hostname accepted or echoed")
		}
	}
	normalized, err := canonicalDomain("API.Example.Test.")
	if err != nil || normalized != "api.example.test" {
		t.Fatal("DNS hostname canonicalization failed")
	}
	args := CustomDomainArgs{DeploymentName: "calm-cow-456", RequestDestination: CloudDestination, Domain: normalized}
	remote.failAfterCreate = true
	created, err := resource.Create(ctx, infer.CreateRequest[CustomDomainArgs]{Inputs: args})
	var partial infer.ResourceInitFailedError
	if !errors.As(err, &partial) || created.ID == "" || created.Output.CreationTime != nil || fixture.WriteCount() != 1 {
		t.Fatal("bodyless domain create lost known tuple after follow-up failure")
	}
	remote.mu.Lock()
	remote.status, remote.failAfterCreate = 0, false
	remote.mu.Unlock()
	diff, err := resource.Diff(ctx, infer.DiffRequest[CustomDomainArgs, CustomDomainState]{State: created.Output, Inputs: args})
	if err != nil || diff.DetailedDiff["creationTime"].Kind != p.Update {
		t.Fatal("partial domain metadata did not request reconciliation")
	}
	updated, err := resource.Update(ctx, infer.UpdateRequest[CustomDomainArgs, CustomDomainState]{ID: created.ID, State: created.Output, Inputs: args})
	if err != nil || updated.Output.CreationTime == nil || fixture.WriteCount() != 1 {
		t.Fatal("metadata repair replayed domain creation")
	}
}

func TestCustomDomainVerificationRefreshIsReadOnly(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDomainFixture(t)
	args := CustomDomainArgs{DeploymentName: "calm-cow-456", RequestDestination: CloudDestination, Domain: "api.example.test"}
	resource := &CustomDomain{}
	created, err := resource.Create(ctx, infer.CreateRequest[CustomDomainArgs]{Inputs: args})
	if err != nil || created.Output.Verified == nil || *created.Output.Verified || created.Output.VerificationTime != nil {
		t.Fatal("pending domain fabricated verification")
	}
	for _, timestamp := range []int64{0, 200} {
		remote.mu.Lock()
		remote.domains[0].VerificationTime = nullable.NewNullableWithValue(timestamp)
		remote.mu.Unlock()
		read, err := resource.Read(ctx, infer.ReadRequest[CustomDomainArgs, CustomDomainState]{ID: created.ID, Inputs: args})
		if err != nil || read.State.Verified == nil || !*read.State.Verified ||
			read.State.VerificationTime == nil || *read.State.VerificationTime != float64(timestamp) || fixture.WriteCount() != 1 {
			t.Fatalf("verification timestamp was not authoritatively refreshed: %v", err)
		}
		diff, err := resource.Diff(ctx, infer.DiffRequest[CustomDomainArgs, CustomDomainState]{State: read.State, Inputs: args})
		if err != nil || diff.HasChanges {
			t.Fatal("verification metadata caused a diff")
		}
	}
}
