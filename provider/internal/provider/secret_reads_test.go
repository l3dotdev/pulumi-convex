package provider

import (
	"context"
	"errors"
	"testing"

	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

func TestReadInputSecretGuardPreservesErrorsUnknownsAndUnrelatedFields(t *testing.T) {
	t.Parallel()
	failure := errors.New("fixture error")
	for _, field := range []property.Value{property.New("sentinel-secret"), property.New(property.Computed), {}} {
		provider := withSecretReadInputs(p.Provider{Read: func(context.Context, p.ReadRequest) (p.ReadResponse, error) {
			values := property.NewMap(map[string]property.Value{"value": field, "name": property.New("CONFIG")})
			return p.ReadResponse{ID: "fixture", Inputs: values, Properties: values}, failure
		}})
		for _, kind := range []string{"DefaultEnvironmentVariable", "Project"} {
			response, err := provider.Read(t.Context(), p.ReadRequest{Urn: resource.URN("urn:pulumi:test::fixture::convex:index:" + kind + "::resource")})
			if !errors.Is(err, failure) || response.ID != "fixture" || response.Inputs.Get("name").IsSecret() {
				t.Fatal("read secrecy guard changed metadata or error semantics")
			}
			expectedSecret := kind == "DefaultEnvironmentVariable" && !field.IsNull()
			if response.Inputs.Get("value").IsSecret() != expectedSecret || response.Properties.Get("value").IsSecret() != expectedSecret ||
				response.Inputs.Get("value").IsComputed() != field.IsComputed() {
				t.Fatal("read secrecy guard lost unknowns, modified nulls, or marked an unrelated resource")
			}
		}
	}
}
