package functions

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/resources"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/oapi-codegen/nullable"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestQueryPrerequisitesCancellationAndConversionFailure(t *testing.T) {
	for _, ctx := range []context.Context{t.Context(), configuration.New(func(string) string { return "" }).Context(t.Context())} {
		if _, err := query(ctx, "GET /projects/{project_id}", func(context.Context, *api.Client) (*http.Response, error) {
			t.Error("unconfigured callback ran")
			return nil, nil
		}, projectInfo); err == nil {
			t.Fatal("unconfigured discovery succeeded")
		}
	}
	fixture := testutil.NewAPI(t)
	runtime := configuration.NewWithTransport(func(string) string { return "" }, fixture.Transport())
	inputs := property.NewMap(map[string]property.Value{"accessToken": property.New("fixture-token"), "endpoint": property.New(fixture.URL()), "insecureDevelopment": property.New(true), "maxRetries": property.New(float64(0))})
	if err := runtime.Configure(t.Context(), p.ConfigureRequest{Args: inputs}); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(runtime.Context(t.Context()))
	cancel()
	_, err := new(GetProject).Invoke(cancelled, infer.FunctionRequest[GetProjectArgs]{Input: GetProjectArgs{ProjectID: "0"}})
	if err == nil || len(fixture.Records()) != 0 {
		t.Fatal("cancelled discovery reached API")
	}
	if err := runtime.Configure(t.Context(), p.ConfigureRequest{Args: inputs.Set("accessToken", property.New(property.Computed))}); err != nil {
		t.Fatal(err)
	}
	if _, err := new(GetProject).Invoke(runtime.Context(t.Context()), infer.FunctionRequest[GetProjectArgs]{Input: GetProjectArgs{ProjectID: "0"}}); err == nil || len(fixture.Records()) != 0 {
		t.Fatal("unknown provider configuration used fallback credentials")
	}
	if _, err := teamID(t.Context(), TeamArgs{}); err == nil {
		t.Fatal("missing query scope became zero")
	}
	if _, err := teamID(runtime.Context(t.Context()), TeamArgs{}); err == nil {
		t.Fatal("absent provider team became zero")
	}
}

func TestPageAndSelectorBoundaries(t *testing.T) {
	for _, limit := range []float64{0, -1, 101, 1.5, math.NaN(), math.Inf(1)} {
		if err := (PageArgs{Limit: &limit}).validate(); err == nil {
			t.Fatal("noninteger/out-of-range page size accepted")
		}
	}
	for _, limit := range []float64{1, 100} {
		args := PageArgs{Limit: &limit}
		if err := args.validate(); err != nil || *args.wireLimit() != int64(limit) {
			t.Fatal("valid page boundary rejected or changed")
		}
	}
	for _, cursor := range []string{"", strings.Repeat("c", 16385)} {
		if err := (PageArgs{Cursor: &cursor}).validate(); err == nil {
			t.Fatal("invalid cursor accepted")
		}
	}
	_, err := pageInfo(api.PaginationMetadata{HasMore: true, NextCursor: nullable.NewNullableWithValue(strings.Repeat("c", 16385))}, PageArgs{})
	if err == nil {
		t.Fatal("unbounded response cursor accepted")
	}
	for _, selector := range []string{"", ".", "..", "a/b", "a\\b", "a%2fb", "a?b", "a#b", "a|b", "a:b"} {
		if pathSelector(selector) == nil {
			t.Fatal("unsafe path selector accepted")
		}
	}
	for _, value := range []string{"", strings.Repeat("x", 4097), "bad\nmetadata", string([]byte{0xff})} {
		if queryText(&value, "selector") == nil {
			t.Fatal("invalid selector accepted")
		}
	}
	if err := (DeploymentSelector{Reference: new("")}).validate(); err == nil {
		t.Fatal("empty reference accepted")
	}
	if _, err := deploymentType(new(resources.DeploymentType("unknown"))); err == nil {
		t.Fatal("unknown type accepted in direct Go invocation")
	}
}

func TestMetadataConvertersRejectUnsafeIntegers(t *testing.T) {
	for _, remote := range []api.ProjectResponse{{ID: -1}, {TeamID: -1}, {CreateTime: 1 << 53}} {
		if _, err := projectInfo(remote); err == nil {
			t.Fatal("unsafe project metadata accepted")
		}
	}
	for _, remote := range []api.DeletedProject{{ID: -1}, {DeletedAt: 1 << 53}, {RecoverableUntil: 1 << 53}} {
		if _, err := deletedProjectInfo(remote); err == nil {
			t.Fatal("unsafe deleted project metadata accepted")
		}
	}
	for _, remote := range []api.DeletedDeployment{{ID: -1}, {Creator: nullable.NewNullableWithValue(int64(-1))}, {DeletedAt: 1 << 53}, {RecoverableUntil: 1 << 53}} {
		if _, err := deletedDeploymentInfo(remote); err == nil {
			t.Fatal("unsafe deleted deployment metadata accepted")
		}
	}
	cloud := api.PlatformDeploymentResponse0{Kind: "cloud"}
	for _, mutate := range []func(*api.PlatformDeploymentResponse0){
		func(value *api.PlatformDeploymentResponse0) { value.ID = -1 },
		func(value *api.PlatformDeploymentResponse0) { value.ProjectID = -1 },
		func(value *api.PlatformDeploymentResponse0) { value.CreateTime = 1 << 53 },
		func(value *api.PlatformDeploymentResponse0) { value.Creator = nullable.NewNullableWithValue(int64(-1)) },
		func(value *api.PlatformDeploymentResponse0) {
			value.LastDeployTime = nullable.NewNullableWithValue(int64(1 << 53))
		},
		func(value *api.PlatformDeploymentResponse0) {
			value.ExpiresAt = nullable.NewNullableWithValue(int64(1 << 53))
		},
	} {
		value := cloud
		mutate(&value)
		var remote api.PlatformDeploymentResponse
		if err := remote.FromPlatformDeploymentResponse0(value); err != nil {
			t.Fatal(err)
		}
		if _, err := deploymentInfo(remote); err == nil {
			t.Fatal("unsafe cloud metadata accepted")
		}
	}
	for _, value := range []api.PlatformDeploymentResponse1{{Kind: "local", ProjectID: -1}, {Kind: "local", Creator: -1}, {Kind: "local", CreateTime: 1 << 53}} {
		var remote api.PlatformDeploymentResponse
		if err := remote.FromPlatformDeploymentResponse1(value); err != nil {
			t.Fatal(err)
		}
		if _, err := deploymentInfo(remote); err == nil {
			t.Fatal("unsafe local metadata accepted")
		}
	}
	for _, raw := range []string{`null`, `{"kind":"other"}`, `{"kind":"cloud","id":"bad"}`, `{"kind":"local","port":"bad"}`} {
		var remote api.PlatformDeploymentResponse
		if err := json.Unmarshal([]byte(raw), &remote); err != nil {
			t.Fatal(err)
		}
		if _, err := deploymentInfo(remote); err == nil {
			t.Fatal("invalid deployment variant decoded")
		}
	}
}
