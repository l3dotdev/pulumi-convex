// Package functions exposes read-only, provider-routed Management API discovery.
package functions

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/infer"
)

type TeamArgs struct {
	TeamID *string `pulumi:"teamId,optional"`
}

func (args *TeamArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.TeamID, "Canonical decimal team ID. Uses only the explicitly selected provider's teamId convenience default when omitted.")
}

type PageArgs struct {
	Cursor *string  `pulumi:"cursor,optional"`
	Limit  *float64 `pulumi:"limit,optional"`
}

func (args *PageArgs) Annotate(a infer.Annotator) {
	a.Describe(&args.Cursor, "Opaque cursor returned by this same query and filter set. Omit for the first page; no automatic traversal.")
	a.Describe(&args.Limit, "Integer page size from 1 through 100. Omission uses the API default.")
}

type Pagination struct {
	HasMore    bool    `pulumi:"hasMore"`
	NextCursor *string `pulumi:"nextCursor,optional"`
}

func (page *Pagination) Annotate(a infer.Annotator) {
	a.Describe(&page.HasMore, "Whether another page exists. A single-page result does not claim cross-page snapshot consistency.")
	a.Describe(&page.NextCursor, "Opaque continuation cursor when supplied by the API. Reuse with the same scope and filters.")
}

// The SDK's output-form functions defer unresolved inputs. A direct protocol
// invoke must not silently decode unknown selectors into zero/default values.
func WithKnownInvokeInputs(provider p.Provider) p.Provider {
	invoke := provider.Invoke
	provider.Invoke = func(ctx context.Context, request p.InvokeRequest) (p.InvokeResponse, error) {
		if request.Args.HasComputed() {
			return p.InvokeResponse{Failures: []p.CheckFailure{{Property: "inputs", Reason: "discovery inputs must be known; use the output-form function to await dependencies"}}}, nil
		}
		return invoke(ctx, request)
	}
	return provider
}

func query[W, O any](ctx context.Context, key string, call func(context.Context, *api.Client) (*http.Response, error), convert func(W) (O, error)) (infer.FunctionResponse[O], error) {
	var zero infer.FunctionResponse[O]
	runtime := configuration.FromContext(ctx)
	if runtime == nil {
		return zero, errors.New("provider runtime is unavailable; pass an explicitly configured provider")
	}
	client, err := runtime.Client()
	if err != nil {
		return zero, err
	}
	wire, err := management.Call[W](ctx, client, key, call)
	if err != nil {
		return zero, err
	}
	output, err := convert(wire)
	if err != nil {
		return zero, err
	}
	return infer.FunctionResponse[O]{Output: output}, nil
}

func teamID(ctx context.Context, args TeamArgs) (int64, error) {
	value := args.TeamID
	if value == nil {
		if runtime := configuration.FromContext(ctx); runtime != nil {
			raw := runtime.TeamIDValue()
			if raw.IsString() {
				value = new(raw.AsString())
			}
		}
	}
	if value == nil {
		return 0, errors.New("set teamId or the selected provider's teamId default")
	}
	return identity.ParseInteger(*value)
}

func (args PageArgs) validate() error {
	if args.Limit != nil && (math.IsNaN(*args.Limit) || math.IsInf(*args.Limit, 0) || *args.Limit < 1 || *args.Limit > 100 || math.Trunc(*args.Limit) != *args.Limit) {
		return errors.New("limit must be an integer from 1 through 100")
	}
	if args.Cursor != nil && (*args.Cursor == "" || len(*args.Cursor) > 16384) {
		return errors.New("cursor must be a nonempty opaque value of at most 16384 bytes")
	}
	return nil
}

func (args PageArgs) wireLimit() *int64 {
	if args.Limit == nil {
		return nil
	}
	return new(int64(*args.Limit))
}

func pageInfo(remote api.PaginationMetadata, args PageArgs) (Pagination, error) {
	cursor := management.OptionalQuery(remote.NextCursor)
	if remote.HasMore && (cursor == nil || *cursor == "" || len(*cursor) > 16384 || (args.Cursor != nil && *cursor == *args.Cursor)) {
		return Pagination{}, errors.New("incomplete pagination: expected a usable, advancing continuation cursor")
	}
	return Pagination{HasMore: remote.HasMore, NextCursor: cursor}, nil
}

func pathSelector(value string) error {
	if value == "" || len(value) > 4096 || value == "." || value == ".." || strings.ContainsAny(value, "/\\?#%|:") || url.PathEscape(value) != value {
		return errors.New("path selector must be nonempty, unescaped identifier metadata without path separators")
	}
	return nil
}

func queryText(value *string, field string) error {
	if value != nil && (*value == "" || len(*value) > 4096 || !utf8.ValidString(*value) || strings.ContainsFunc(*value, unicode.IsControl)) {
		return errors.New(field + " must be nonempty UTF-8 metadata without control characters, at most 4096 bytes")
	}
	return nil
}

func optionalID(value *string) (*int64, error) {
	if value == nil {
		return nil, nil
	}
	id, err := identity.ParseInteger(*value)
	return &id, err
}

func publicID(value *int64) (*string, error) {
	if value == nil {
		return nil, nil
	}
	text, err := identity.FormatInteger(*value)
	return &text, err
}

func publicTime(value *int64) (*float64, error) {
	if value == nil {
		return nil, nil
	}
	timestamp, err := identity.SafeTimestamp(*value)
	return &timestamp, err
}

func convertItems[W, O any](items []W, convert func(W) (O, error)) ([]O, error) {
	result := make([]O, len(items))
	for index, item := range items {
		value, err := convert(item)
		if err != nil {
			return nil, err
		}
		result[index] = value
	}
	return result, nil
}
