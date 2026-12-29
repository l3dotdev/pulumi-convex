package provider

import (
	"context"

	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

// Inference v1.8.1 marks Read outputs with schema/dependency secrecy, but an
// imported input encoder has no prior secret metadata. Protect reconstructed
// secret inputs explicitly before they cross the provider protocol boundary.
func withSecretReadInputs(provider p.Provider) p.Provider {
	read := provider.Read
	provider.Read = func(ctx context.Context, request p.ReadRequest) (p.ReadResponse, error) {
		response, err := read(ctx, request)
		if request.Urn.Type() == tokens.Type("convex:index:DefaultEnvironmentVariable") {
			response.Inputs = secretField(response.Inputs, "value")
			response.Properties = secretField(response.Properties, "value")
		}
		return response, err
	}
	return provider
}

func secretField(values property.Map, name string) property.Map {
	value := values.Get(name)
	if value.IsNull() {
		return values
	}
	return values.Set(name, value.WithSecret(true))
}
