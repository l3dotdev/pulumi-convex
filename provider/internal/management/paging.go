package management

import (
	"context"
	"errors"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/oapi-codegen/nullable"
)

type Page[T any] struct {
	Items      []T                    `json:"items"`
	Pagination api.PaginationMetadata `json:"pagination"`
}

// OptionalQuery omits absent/null optional filters. False, zero, and an explicit
// empty string remain specified values. Query null is not a body-reset command.
func OptionalQuery[T any](value nullable.Nullable[T]) *T {
	result, err := value.Get()
	if err != nil {
		return nil
	}
	return &result
}

// WalkPages is for exhaustive resource lookups, not public single-page invokes.
// Returning false from visit stops early after a conclusive match. Cursor
// values never appear in errors because they may contain opaque server data.
func WalkPages[T any](ctx context.Context, maxPages int,
	fetch func(context.Context, *string) (Page[T], error),
	visit func(T) (bool, error),
) error {
	if maxPages < 1 || maxPages > 10000 {
		return errors.New("pagination limit must be between 1 and 10000 pages")
	}
	var cursor *string
	seen := make(map[string]bool)
	for range maxPages {
		if err := ctx.Err(); err != nil {
			return err
		}
		page, err := fetch(ctx, cursor)
		if err != nil {
			return err
		}
		next := OptionalQuery(page.Pagination.NextCursor)
		if page.Pagination.HasMore {
			if next == nil || *next == "" || len(*next) > 16384 {
				return errors.New("incomplete pagination: hasMore requires a usable continuation cursor")
			}
			if seen[*next] {
				return errors.New("incomplete pagination: repeated continuation cursor")
			}
			seen[*next] = true
		}
		for _, item := range page.Items {
			if err := ctx.Err(); err != nil {
				return err
			}
			more, err := visit(item)
			if err != nil || !more {
				return err
			}
		}
		if !page.Pagination.HasMore {
			return nil
		}
		cursor = next
	}
	return errors.New("incomplete pagination: page traversal limit exceeded")
}

func Find[T any](ctx context.Context, maxPages int,
	fetch func(context.Context, *string) (Page[T], error),
	matches func(T) bool,
) (T, bool, error) {
	var result T
	found := false
	err := WalkPages(ctx, maxPages, fetch, func(item T) (bool, error) {
		if matches(item) {
			result, found = item, true
			return false, nil
		}
		return true, nil
	})
	return result, found, err
}
