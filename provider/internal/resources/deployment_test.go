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
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

type deploymentFixture struct {
	mu                    sync.Mutex
	cloud                 api.PlatformDeploymentResponse0
	local                 bool
	exists                bool
	readStatus            int
	deletes               int
	creates               int
	createBody            api.PlatformCreateDeploymentArgs
	patchStatus           int
	failReadAfterPatch    bool
	patches               []map[string]json.RawMessage
	siblings              []api.PlatformDeploymentResponse0
	projectTeams          map[int64]int64
	transfers             int
	transferStatus        int
	failReadAfterTransfer bool
}

func newDeploymentFixture(t *testing.T, projectID int64, kind DeploymentType, region, backendURL string) (context.Context, *testutil.API, *deploymentFixture) {
	t.Helper()
	fixture := testutil.NewAPI(t)
	remote := &deploymentFixture{exists: true, projectTeams: map[int64]int64{projectID: 1}, cloud: api.PlatformDeploymentResponse0{
		ID: 0, ProjectID: projectID, Name: "calm-cow-456", Kind: api.PlatformDeploymentResponse0Kind("cloud"),
		DeploymentType: api.DeploymentType(kind), Region: api.RegionName(region), DeploymentURL: backendURL,
		Class: "standard", Reference: "fixture-ref", IsDefault: kind == Development || kind == Production,
		CreateTime: 100, LastDeployTime: nullable.NewNullableWithValue(int64(200)),
		Creator: nullable.NewNullableWithValue(api.MemberID(0)),
	}}
	reply := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		var body any = remote.cloud
		if remote.local {
			body = map[string]any{
				"name": "calm-cow-456", "kind": "local", "projectId": projectID,
				"deploymentType": "dev", "createTime": 100, "creator": 0, "port": 3210,
				"deviceName": "fixture", "isActive": true,
			}
		}
		if err := json.NewEncoder(w).Encode(body); err != nil {
			t.Error(err)
		}
	}
	fixture.Handle(http.MethodGet, "/v1/projects/{project}/list_deployments", func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		result := append([]api.PlatformDeploymentResponse0{}, remote.siblings...)
		projectID, err := identity.ParseInteger(r.PathValue("project"))
		if err != nil {
			t.Error(err)
		}
		if remote.creates > 0 && remote.exists && !remote.local && remote.cloud.ProjectID == projectID {
			result = append(result, remote.cloud)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(result); err != nil {
			t.Error(err)
		}
	})
	fixture.Handle(http.MethodGet, "/v1/projects/{project}", func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		id, err := identity.ParseInteger(r.PathValue("project"))
		if err != nil {
			t.Error(err)
		}
		team, exists := remote.projectTeams[id]
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(api.ProjectResponse{
			ID: id, TeamID: team, TeamSlug: "fixture", Name: "fixture", Slug: "fixture", Tags: []string{}, CreateTime: 100,
		}); err != nil {
			t.Error(err)
		}
	})
	fixture.Handle(http.MethodPost, "/v1/deployments/calm-cow-456/transfer", func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		remote.transfers++
		var body api.PlatformTransferDeploymentArgs
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if remote.transferStatus != 0 {
			w.WriteHeader(remote.transferStatus)
			return
		}
		if _, exists := remote.projectTeams[body.DestinationProjectID]; !exists {
			t.Error("transfer destination does not exist")
		}
		remote.cloud.ProjectID = body.DestinationProjectID
		if remote.failReadAfterTransfer {
			remote.readStatus = http.StatusServiceUnavailable
		}
		w.WriteHeader(http.StatusNoContent)
	})
	fixture.Handle(http.MethodPost, "/v1/projects/{project}/create_deployment", func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		expected, _ := identity.FormatInteger(projectID)
		if r.PathValue("project") != expected {
			t.Error("creation project ID lost precision or changed scope")
		}
		remote.creates++
		if err := json.NewDecoder(r.Body).Decode(&remote.createBody); err != nil {
			t.Error(err)
		}
		if remote.createBody.ExpiresAt.IsSpecified() {
			remote.cloud.ExpiresAt = remote.createBody.ExpiresAt
		}
		reply(w)
	})
	fixture.Handle(http.MethodPatch, "/v1/deployments/calm-cow-456", func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		var patch map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			t.Error(err)
		}
		remote.patches = append(remote.patches, patch)
		if remote.patchStatus != 0 {
			w.WriteHeader(remote.patchStatus)
			return
		}
		fields := map[string]any{
			"class": &remote.cloud.Class, "reference": &remote.cloud.Reference, "isDefault": &remote.cloud.IsDefault,
			"deploymentType": &remote.cloud.DeploymentType, "dashboardEditConfirmation": &remote.cloud.DashboardEditConfirmation,
			"sendLogsToClient": &remote.cloud.SendLogsToClient, "expiresAt": &remote.cloud.ExpiresAt,
		}
		for name, value := range patch {
			target, exists := fields[name]
			if !exists {
				t.Errorf("unexpected deployment PATCH property %s", name)
				continue
			}
			if err := json.Unmarshal(value, target); err != nil {
				t.Error(err)
			}
		}
		if remote.failReadAfterPatch {
			remote.readStatus = http.StatusServiceUnavailable
		}
		w.WriteHeader(http.StatusOK)
	})
	fixture.Handle(http.MethodGet, "/v1/deployments/calm-cow-456", func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		if remote.readStatus != 0 {
			w.WriteHeader(remote.readStatus)
			return
		}
		if !remote.exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		reply(w)
	})
	fixture.Handle(http.MethodPost, "/v1/deployments/calm-cow-456/delete", func(w http.ResponseWriter, r *http.Request) {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		remote.deletes++
		remote.exists = false
		w.WriteHeader(http.StatusOK)
	})
	runtime := configuration.NewWithTransport(func(string) string { return "" }, fixture.Transport())
	if err := runtime.Configure(t.Context(), p.ConfigureRequest{Args: property.NewMap(map[string]property.Value{
		"accessToken": property.New("fixture-token"), "endpoint": property.New(fixture.URL()),
		"insecureDevelopment": property.New(true), "maxRetries": property.New(float64(0)),
	})}); err != nil {
		t.Fatal(err)
	}
	return runtime.Context(t.Context()), fixture, remote
}

func TestDeploymentTypesRegionalURLsAndMetadataIDs(t *testing.T) {
	t.Parallel()
	regions := map[string]string{
		"aws-us-east-1":      "https://calm-cow-456.convex.cloud",
		"aws-eu-west-1":      "https://calm-cow-456.eu-west-1.convex.cloud",
		"aws-ca-central-1":   "https://calm-cow-456.ca-central-1.convex.cloud",
		"aws-ap-southeast-2": "https://calm-cow-456.ap-southeast-2.convex.cloud",
	}
	for _, kind := range []DeploymentType{Development, Production, Preview, Custom} {
		for region, backendURL := range regions {
			t.Run(string(kind)+"/"+region, func(t *testing.T) {
				ctx, fixture, remote := newDeploymentFixture(t, 9007199254740993, kind, region, backendURL)
				resource := &Deployment{}
				args := DeploymentArgs{
					ProjectID: "9007199254740993", DeploymentType: kind, Region: &region,
					Class: pointer("standard"), Reference: pointer("fixture-ref"),
				}
				created, err := resource.Create(ctx, infer.CreateRequest[DeploymentArgs]{Inputs: args})
				if err != nil || created.ID != "calm-cow-456" || created.Output.DeploymentURL == nil ||
					*created.Output.DeploymentURL != backendURL || created.Output.DeploymentID == nil ||
					*created.Output.DeploymentID != "0" || created.Output.CreatorID == nil || *created.Output.CreatorID != "0" ||
					!created.Output.MetadataComplete {
					t.Fatalf("cloud creation metadata: %v", err)
				}
				remote.mu.Lock()
				body := remote.createBody
				remote.mu.Unlock()
				if string(body.Type) != string(kind) || string(body.Region.GetOrEmpty()) != region ||
					body.Reference.GetOrEmpty() != "fixture-ref" || body.Class.GetOrEmpty() != "standard" {
					t.Fatal("cloud create body did not preserve typed inputs")
				}
				read, err := resource.Read(ctx, infer.ReadRequest[DeploymentArgs, DeploymentState]{ID: created.ID, Inputs: args, State: created.Output})
				if err != nil || read.State.DeploymentURL == nil || *read.State.DeploymentURL != backendURL ||
					read.Inputs.ProjectID != "9007199254740993" {
					t.Fatalf("authoritative regional read: %v", err)
				}
				diff, err := resource.Diff(ctx, infer.DiffRequest[DeploymentArgs, DeploymentState]{State: created.Output, Inputs: args})
				if err != nil || diff.HasChanges {
					t.Fatalf("initial cloud state did not converge: %v", err)
				}
				if _, err := resource.Delete(ctx, infer.DeleteRequest[DeploymentState]{ID: created.ID, State: created.Output}); err != nil {
					t.Fatal(err)
				}
				if _, err := resource.Delete(ctx, infer.DeleteRequest[DeploymentState]{ID: created.ID, State: created.Output}); err != nil {
					t.Fatal("already-missing cloud deployment delete failed")
				}
				if fixture.WriteCount() != 2 {
					t.Fatal("cloud lifecycle performed unexpected writes")
				}
			})
		}
	}
}

func TestLocalDeploymentReadImportAndDeleteAreRejected(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDeploymentFixture(t, 1, Development, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
	remote.mu.Lock()
	remote.local = true
	remote.mu.Unlock()
	resource := &Deployment{}
	_, err := resource.Read(ctx, infer.ReadRequest[DeploymentArgs, DeploymentState]{ID: "calm-cow-456"})
	if err == nil || !strings.Contains(err.Error(), "local deployments") {
		t.Fatal("local deployment was adopted during read/import")
	}
	if _, err := resource.Delete(ctx, infer.DeleteRequest[DeploymentState]{ID: "calm-cow-456"}); err == nil {
		t.Fatal("local deployment deletion was attempted")
	}
	if fixture.WriteCount() != 0 {
		t.Fatal("local rejection performed a mutation")
	}
	created, err := resource.Create(ctx, infer.CreateRequest[DeploymentArgs]{Inputs: DeploymentArgs{ProjectID: "1", DeploymentType: Development}})
	if err == nil || created.ID != "" || !strings.Contains(err.Error(), "inspect remote state") {
		t.Fatal("unexpected local create result claimed cloud ownership")
	}
	remote.mu.Lock()
	defer remote.mu.Unlock()
	if remote.creates != 1 || remote.deletes != 0 {
		t.Fatal("local create result was replayed or revoked")
	}
}

func TestDeploymentPreviewValidationAndMissingVersusForbidden(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDeploymentFixture(t, 0, Production, "aws-eu-west-1", "https://calm-cow-456.eu-west-1.convex.cloud")
	resource := &Deployment{}
	if _, err := resource.Create(ctx, infer.CreateRequest[DeploymentArgs]{Inputs: DeploymentArgs{}, DryRun: true}); err != nil || len(fixture.Records()) != 0 {
		t.Fatal("preview required resolved prerequisites or contacted API")
	}
	unknown, err := resource.Check(ctx, infer.CheckRequest{NewInputs: property.NewMap(map[string]property.Value{
		"projectId": property.New(property.Computed), "deploymentType": property.New(property.Computed),
	})})
	if err != nil || len(unknown.Failures) != 0 {
		t.Fatal("unresolved deployment inputs were rejected")
	}
	for _, values := range []map[string]property.Value{
		{"projectId": property.New("01"), "deploymentType": property.New("prod")},
		{"projectId": property.New("0"), "deploymentType": property.New("local")},
		{"projectId": property.New("0"), "deploymentType": property.New("preview"), "isDefault": property.New(false)},
		{"projectId": property.New("0"), "deploymentType": property.New("prod"), "region": property.New("")},
	} {
		checked, err := resource.Check(ctx, infer.CheckRequest{NewInputs: property.NewMap(values)})
		if err != nil || len(checked.Failures) == 0 {
			t.Fatal("invalid deployment inputs accepted")
		}
	}
	remote.mu.Lock()
	remote.readStatus = 403
	remote.mu.Unlock()
	_, err = resource.Read(ctx, infer.ReadRequest[DeploymentArgs, DeploymentState]{ID: "calm-cow-456"})
	var failure *management.Failure
	if !errors.As(err, &failure) || failure.Kind != management.Authorization {
		t.Fatal("forbidden cloud read became absence")
	}
	if _, err := resource.Delete(ctx, infer.DeleteRequest[DeploymentState]{ID: "calm-cow-456"}); err == nil || fixture.WriteCount() != 0 {
		t.Fatal("forbidden cloud lookup was ignored before deletion")
	}
	remote.mu.Lock()
	remote.readStatus, remote.exists = 0, false
	remote.mu.Unlock()
	read, err := resource.Read(ctx, infer.ReadRequest[DeploymentArgs, DeploymentState]{ID: "calm-cow-456"})
	if err != nil || read.ID != "" {
		t.Fatal("confirmed missing cloud deployment retained its identity")
	}
}

func TestDeploymentPartialMetadataAndSafeNames(t *testing.T) {
	t.Parallel()
	ctx, fixture, remote := newDeploymentFixture(t, 1, Production, "aws-us-east-1", "https://calm-cow-456.convex.cloud")
	remote.mu.Lock()
	remote.cloud.DeploymentURL = "https://user:secret-sentinel@calm-cow-456.convex.cloud"
	remote.mu.Unlock()
	resource := &Deployment{}
	created, err := resource.Create(ctx, infer.CreateRequest[DeploymentArgs]{Inputs: DeploymentArgs{ProjectID: "1", DeploymentType: Production}})
	var partial infer.ResourceInitFailedError
	if !errors.As(err, &partial) || created.ID != "calm-cow-456" ||
		created.Output.DeploymentURL != nil || created.Output.MetadataComplete {
		t.Fatal("known cloud identity was lost or unsafe metadata was recorded")
	}
	for _, reason := range partial.Reasons {
		if strings.Contains(reason, "secret-sentinel") {
			t.Fatal("unsafe backend metadata leaked through diagnostics")
		}
	}
	before := len(fixture.Records())
	for _, name := range []string{"", ".", "..", "cloud/path", "prod:cloud|secret-sentinel", "%2F", "has space"} {
		if _, err := resource.Read(ctx, infer.ReadRequest[DeploymentArgs, DeploymentState]{ID: name}); err == nil ||
			strings.Contains(err.Error(), "secret-sentinel") {
			t.Fatal("invalid or secret-bearing deployment identity accepted/echoed")
		}
	}
	if len(fixture.Records()) != before {
		t.Fatal("local deployment-ID validation contacted API")
	}
}
