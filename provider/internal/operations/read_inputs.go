package operations

import (
	"context"

	p "github.com/pulumi/pulumi-go-provider"
)

// WithReceiptReadInputs preserves historical input property/secret shapes from
// a validated existing receipt. Inference v1.8.1 otherwise reconstructs inputs
// using only the request's input encoder, which may lack secret metadata.
// Concrete Read validation still rejects import and mismatched identities.
func WithReceiptReadInputs(provider p.Provider) p.Provider {
	read := provider.Read
	provider.Read = func(ctx context.Context, request p.ReadRequest) (p.ReadResponse, error) {
		response, err := read(ctx, request)
		if err != nil || response.ID == "" || request.Urn.Type().Module().Name() != "operations" {
			return response, err
		}
		for key := range response.Inputs.All() {
			if value := request.Properties.Get(key); !value.IsNull() {
				response.Inputs = response.Inputs.Set(key, value)
			}
		}
		return response, nil
	}
	return provider
}
