package resources

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

type defaultTuple struct {
	kind DeploymentType
	name string
}

type defaultVariableFixture struct {
	mu                                            sync.Mutex
	values                                        map[defaultTuple]string
	changes                                       []api.DefaultEnvironmentVariableChangeArgs
	queries                                       []url.Values
	readStatus, writeStatus, readStatusAfterWrite int
	override                                      bool
	items                                         []api.DefaultEnvironmentVariableResponse
	hasMore                                       bool
}

func newDefaultVariableFixture(t *testing.T, projectID int64) (context.Context, *testutil.API, *defaultVariableFixture) {
	t.Helper()
	ctx, fixture, _ := newDeploymentFixture(t, projectID, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
	if err := configuration.FromContext(ctx).Configure(t.Context(), p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New("fixture-token"), "endpoint": property.New(fixture.URL()),
		"insecureDevelopment": property.New(true), "teamId": property.New("1"), "maxRetries": property.New(float64(0)),
		"defaultVariableBatchSize": property.New(float64(1)),
	})}); err != nil {
		t.Fatal(err)
	}
	remote := &defaultVariableFixture{values: map[defaultTuple]string{}}
	checkProject := func(r *http.Request) {
		t.Helper()
		text, _ := identity.FormatInteger(projectID)
		if r.PathValue("project") != text {
			t.Error("default-variable path changed project scope or lost int64 precision")
		}
	}
	fixture.Handle(http.MethodGet, "/v1/projects/{project}/list_default_environment_variables", func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		checkProject(r)
		query := r.URL.Query()
		remote.queries = append(remote.queries, query)
		if len(query) != 2 || !query.Has("name") || !query.Has("deploymentType") {
			t.Error("tuple read did not use only exact declared filters")
		}
		if remote.readStatus != 0 {
			w.WriteHeader(remote.readStatus)
			return
		}
		items := []api.DefaultEnvironmentVariableResponse{}
		if remote.override {
			items = remote.items
			if items == nil {
				items = []api.DefaultEnvironmentVariableResponse{}
			}
		} else {
			// Return coalesced entries, even though an exact type filter was
			// supplied, so resource selection must still inspect membership.
			for tuple, value := range remote.values {
				if tuple.name != query.Get("name") {
					continue
				}
				found := -1
				for index, item := range items {
					if item.Name == tuple.name && item.Value == value {
						found = index
						break
					}
				}
				if found < 0 {
					items = append(items, api.DefaultEnvironmentVariableResponse{Name: tuple.name, Value: value,
						DeploymentTypes: []api.DeploymentType{api.DeploymentType(tuple.kind)}})
				} else {
					items[found].DeploymentTypes = append(items[found].DeploymentTypes, api.DeploymentType(tuple.kind))
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		response := api.PaginatedDefaultEnvironmentVariablesResponse{Items: items, Pagination: api.PaginationMetadata{
			HasMore: remote.hasMore, NextCursor: nullable.NewNullableWithValue("cursor-secret-sentinel"),
		}}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Error(err)
		}
	})
	fixture.Handle(http.MethodPost, "/v1/projects/{project}/update_default_environment_variables", func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		checkProject(r)
		var body api.UpdateDefaultEnvironmentVariablesArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if len(body.Changes) == 0 {
			t.Error("mutation contained no default-variable tuples")
		}
		seen := map[defaultTuple]bool{}
		for _, change := range body.Changes {
			key := defaultTuple{DeploymentType(change.DeploymentType), change.Name}
			if seen[key] {
				t.Error("batch repeated a tuple instead of retaining separate intents")
			}
			seen[key] = true
			if (change.Value.IsNull() || change.ApplyToExistingDeployments != nil && *change.ApplyToExistingDeployments) &&
				len(body.Changes) != 1 {
				t.Error("propagation or deletion was aggregated")
			}
		}
		remote.changes = append(remote.changes, body.Changes...)
		if remote.writeStatus != 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(remote.writeStatus)
			_, _ = w.Write([]byte(`{"message":"value-secret-sentinel"}`))
			return
		}
		for _, change := range body.Changes {
			tuple := defaultTuple{DeploymentType(change.DeploymentType), change.Name}
			if !change.Value.IsSpecified() {
				t.Error("upsert/delete omitted its value selector")
			}
			if change.Value.IsNull() {
				delete(remote.values, tuple)
			} else {
				remote.values[tuple] = change.Value.GetOrEmpty()
			}
		}
		if remote.readStatusAfterWrite != 0 {
			remote.readStatus = remote.readStatusAfterWrite
		}
		w.WriteHeader(http.StatusOK)
	})
	return ctx, fixture, remote
}

func TestDefaultVariableLifecycleTypeIsolationAndEmptyValues(t *testing.T) {
	t.Parallel()
	for _, kind := range []DeploymentType{Development, Production, Preview, Custom} {
		t.Run(string(kind), func(t *testing.T) {
			ctx, fixture, remote := newDefaultVariableFixture(t, 9007199254740993)
			for _, other := range []DeploymentType{Development, Production, Preview, Custom} {
				remote.values[defaultTuple{other, "SHARED"}] = "value-secret-sentinel"
			}
			args := DefaultEnvironmentVariableArgs{ProjectID: "9007199254740993", DeploymentType: kind, Name: "SHARED", Value: "value-secret-sentinel"}
			resource := &DefaultEnvironmentVariable{}
			if _, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args, DryRun: true}); err != nil || len(fixture.Records()) != 0 {
				t.Fatal("default-variable preview contacted API")
			}
			created, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
			if err != nil || !created.Output.MetadataComplete || strings.Contains(created.ID, args.Value) {
				t.Fatalf("default-variable upsert failed or included a value in identity: %v", err)
			}
			imported, err := resource.Read(ctx, infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID})
			if err != nil || imported.Inputs != args || imported.ID != created.ID {
				t.Fatalf("filtered/coalesced import changed tuple: %v", err)
			}
			before := fixture.WriteCount()
			diff, err := resource.Diff(ctx, infer.DiffRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{Inputs: args, State: imported.State})
			if err != nil || diff.HasChanges {
				t.Fatal("default-variable import did not converge")
			}
			if _, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID, Inputs: args, State: imported.State}); err != nil || fixture.WriteCount() != before {
				t.Fatal("no-op default-variable update replayed a write")
			}
			args.Value = ""
			diff, err = resource.Diff(ctx, infer.DiffRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{Inputs: args, State: imported.State})
			if err != nil || diff.DetailedDiff["value"].Kind != p.Update {
				t.Fatal("value change did not update in place")
			}
			updated, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID, Inputs: args, State: imported.State})
			if err != nil || updated.Output.Value != "" || !updated.Output.MetadataComplete {
				t.Fatalf("empty-string upsert became deletion: %v", err)
			}
			if _, err := resource.Delete(ctx, infer.DeleteRequest[DefaultEnvironmentVariableState]{ID: created.ID, State: updated.Output}); err != nil {
				t.Fatal(err)
			}
			if _, err := resource.Delete(ctx, infer.DeleteRequest[DefaultEnvironmentVariableState]{ID: created.ID, State: updated.Output}); err != nil {
				t.Fatal(err)
			}
			missing, err := resource.Read(ctx, infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID})
			if err != nil || missing.ID != "" {
				t.Fatal("deleted tuple remained in state")
			}
			remote.mu.Lock()
			defer remote.mu.Unlock()
			if len(remote.values) != 3 || len(remote.changes) != 3 {
				t.Fatal("mutation affected another type or replayed deletion")
			}
			for tuple, value := range remote.values {
				if tuple.kind == kind || value != "value-secret-sentinel" {
					t.Fatal("another type's default was changed")
				}
			}
			for _, change := range remote.changes {
				if string(change.DeploymentType) != string(kind) || change.Name != "SHARED" || change.ApplyToExistingDeployments == nil || *change.ApplyToExistingDeployments {
					t.Fatal("tuple scope or default propagation changed")
				}
			}
			for _, query := range remote.queries {
				if query.Get("name") != "SHARED" || query.Get("deploymentType") != string(kind) {
					t.Fatal("filtered lookup used the wrong tuple")
				}
			}
		})
	}
}

func TestDefaultVariableUnexpectedPaginationAndAmbiguityFailClosed(t *testing.T) {
	t.Parallel()
	for _, matching := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "present"}[matching], func(t *testing.T) {
			ctx, fixture, remote := newDefaultVariableFixture(t, 1)
			args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "CONFIG", Value: "value-secret-sentinel"}
			id, _, _ := defaultVariableIdentity(args)
			remote.override, remote.hasMore = true, true
			if matching {
				remote.items = []api.DefaultEnvironmentVariableResponse{{Name: args.Name, Value: args.Value, DeploymentTypes: []api.DeploymentType{api.DeploymentTypeProd}}}
			}
			resource := &DefaultEnvironmentVariable{}
			read, err := resource.Read(ctx, infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: id})
			if err == nil || read.ID != "" || strings.Contains(err.Error(), "secret-sentinel") {
				t.Fatal("incomplete page became authoritative presence/absence or leaked data")
			}
			if _, err := resource.Delete(ctx, infer.DeleteRequest[DefaultEnvironmentVariableState]{ID: id}); err == nil || fixture.WriteCount() != 0 {
				t.Fatal("unexpected pagination permitted deletion")
			}
			remote.mu.Lock()
			remote.hasMore = false
			remote.items = []api.DefaultEnvironmentVariableResponse{
				{Name: args.Name, Value: args.Value, DeploymentTypes: []api.DeploymentType{api.DeploymentTypeProd}},
				{Name: args.Name, Value: "other-secret-sentinel", DeploymentTypes: []api.DeploymentType{api.DeploymentTypeDev, api.DeploymentTypeProd}},
			}
			remote.mu.Unlock()
			if _, err := resource.Read(ctx, infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: id}); err == nil || strings.Contains(err.Error(), "secret-sentinel") {
				t.Fatal("duplicate tuple was accepted or leaked values")
			}
			if _, err := resource.Delete(ctx, infer.DeleteRequest[DefaultEnvironmentVariableState]{ID: id}); err == nil || fixture.WriteCount() != 0 {
				t.Fatal("duplicate tuple permitted deletion")
			}
		})
	}
}

func TestDefaultVariableMissingForbiddenAndPartialWriteReconciliation(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDefaultVariableFixture(t, 0)
	args := DefaultEnvironmentVariableArgs{ProjectID: "0", DeploymentType: Production, Name: "CONFIG", Value: "value-secret-sentinel"}
	id, _, _ := defaultVariableIdentity(args)
	resource := &DefaultEnvironmentVariable{}
	remote.readStatus = http.StatusForbidden
	_, err := resource.Read(ctx, infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: id})
	var failure *management.Failure
	if !errors.As(err, &failure) || failure.Kind != management.Authorization {
		t.Fatal("forbidden read became absence")
	}
	if _, err := resource.Delete(ctx, infer.DeleteRequest[DefaultEnvironmentVariableState]{ID: id}); err == nil || fixture.WriteCount() != 0 {
		t.Fatal("forbidden read permitted deletion")
	}
	remote.mu.Lock()
	remote.readStatus = http.StatusNotFound
	remote.mu.Unlock()
	if _, err := resource.Delete(ctx, infer.DeleteRequest[DefaultEnvironmentVariableState]{ID: id}); err != nil {
		t.Fatal("confirmed absent parent was not idempotent")
	}
	remote.mu.Lock()
	remote.readStatus, remote.readStatusAfterWrite = 0, http.StatusServiceUnavailable
	remote.mu.Unlock()
	created, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
	var partial infer.ResourceInitFailedError
	if !errors.As(err, &partial) || created.ID != id || created.Output.MetadataComplete || fixture.WriteCount() != 1 {
		t.Fatal("accepted upsert lost known tuple after read failure")
	}
	remote.mu.Lock()
	remote.readStatus, remote.readStatusAfterWrite = 0, 0
	remote.mu.Unlock()
	repaired, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: id, Inputs: args, State: created.Output})
	if err != nil || !repaired.Output.MetadataComplete || fixture.WriteCount() != 1 {
		t.Fatal("metadata repair replayed successful upsert")
	}
	args.Value = "new-secret-sentinel"
	remote.mu.Lock()
	remote.writeStatus = http.StatusServiceUnavailable
	remote.mu.Unlock()
	failed, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: id, Inputs: args, State: repaired.Output})
	if !errors.As(err, &partial) || failed.Output.Value != repaired.Output.Value || failed.Output.MetadataComplete ||
		fixture.WriteCount() != 2 || strings.Contains(err.Error(), "secret-sentinel") {
		t.Fatal("failed mutation lost prior value, leaked a secret, or was replayed")
	}
}

func TestDefaultVariableValidationIdentityAndEscapedFilters(t *testing.T) {
	t.Parallel()
	ctx, fixture, _ := newDefaultVariableFixture(t, 1)
	resource := &DefaultEnvironmentVariable{}
	base := property.NewMap(map[string]property.Value{
		"projectId": property.New("1"), "deploymentType": property.New("prod"), "name": property.New("CONFIG"), "value": property.New(""),
	})
	for _, inputs := range []property.Map{
		base.Set("projectId", property.New("01")), base.Set("deploymentType", property.New("local")),
		base.Set("name", property.New("")), base.Set("name", property.New("bad\nname")),
		base.Set("value", property.New(property.NewMap(map[string]property.Value{"secret": property.New("value-secret-sentinel")}))),
	} {
		checked, err := resource.Check(ctx, infer.CheckRequest{NewInputs: inputs})
		if err != nil || len(checked.Failures) == 0 {
			t.Fatalf("invalid tuple/value accepted: %v", err)
		}
		for _, failure := range checked.Failures {
			if strings.Contains(failure.Reason, "secret-sentinel") {
				t.Fatal("Check echoed secret-bearing invalid input")
			}
		}
	}
	unknown, err := resource.Check(ctx, infer.CheckRequest{NewInputs: property.NewMap(map[string]property.Value{
		"projectId": property.New(property.Computed), "deploymentType": property.New(property.Computed),
		"name": property.New(property.Computed), "value": property.New(property.Computed),
	})})
	if err != nil || len(unknown.Failures) != 0 || len(fixture.Records()) != 0 {
		t.Fatal("unknown tuple validation required API access")
	}
	args := DefaultEnvironmentVariableArgs{ProjectID: "1", DeploymentType: Production, Name: "a/b +&=é", Value: "value-secret-sentinel"}
	created, err := resource.Create(ctx, infer.CreateRequest[DefaultEnvironmentVariableArgs]{Inputs: args})
	if err != nil || !strings.Contains(created.ID, "%2F") || strings.Contains(created.ID, args.Value) {
		t.Fatalf("escaped tuple identity failed: %v", err)
	}
	changed := args
	changed.Name = "DIFFERENT"
	diff, err := resource.Diff(ctx, infer.DiffRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{Inputs: changed, State: created.Output})
	if err != nil || diff.DetailedDiff["name"].Kind != p.UpdateReplace || diff.DeleteBeforeReplace {
		t.Fatal("independent tuple identity did not use safe replacement")
	}
	if _, err := resource.Update(ctx, infer.UpdateRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: created.ID, Inputs: changed, State: created.Output}); err == nil {
		t.Fatal("identity change was upserted in place")
	}
	before := len(fixture.Records())
	for _, id := range []string{"", "v1/default-variable/01/prod/CONFIG", "v1/default-variable/1/local/CONFIG", "v1/default-variable/1/prod/%zz"} {
		if _, err := resource.Read(ctx, infer.ReadRequest[DefaultEnvironmentVariableArgs, DefaultEnvironmentVariableState]{ID: id}); err == nil {
			t.Fatal("malformed identity accepted")
		}
	}
	if len(fixture.Records()) != before {
		t.Fatal("invalid import identity contacted API")
	}
	records := fixture.Records()
	for _, record := range records {
		if record.Method == http.MethodGet {
			query, err := url.ParseQuery(record.RawQuery)
			if err != nil || query.Get("name") != args.Name || !slices.Equal(query["deploymentType"], []string{"prod"}) {
				t.Fatal("exact filter serialization changed name/type meaning")
			}
		}
	}
}
