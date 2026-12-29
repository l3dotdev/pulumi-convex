package operations

import (
	"context"
	"errors"
	"net/http"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
)

// Attempt is local to a single create. Only Submit can mark a mutation accepted.
// Follow-up reads use management.Call directly, never another Submit.
type Attempt struct {
	operation string
	attempted bool
	accepted  bool
	uncertain bool
	confirmed bool
}

func (attempt *Attempt) Confirm() error {
	if !attempt.accepted {
		return errors.New("cannot confirm an operation before API acceptance")
	}
	attempt.confirmed = true
	return nil
}

// Submit permits one catalogued mutation, with the same bounded transport and
// zero automatic mutation replay as management resources. The fixed operation
// comes from the Go definition, never from public Pulumi inputs.
func Submit[T any](ctx context.Context, attempt *Attempt, client *management.Client, call func(context.Context, *api.Client) (*http.Response, error)) (T, error) {
	var zero T
	if attempt == nil || client == nil {
		return zero, errors.New("operation submission is not configured")
	}
	if attempt.attempted {
		return zero, errors.New("one operation receipt cannot submit another mutation")
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	attempt.attempted = true
	value, err := management.Call[T](ctx, client, attempt.operation, call)
	if err != nil {
		var failure *management.Failure
		if errors.As(err, &failure) {
			attempt.uncertain = failure.Uncertain
		} else {
			attempt.uncertain = true
		}
		return zero, err
	}
	attempt.accepted = true
	return value, nil
}

// Only the reviewed Failure fields can reach public errors. Do not forward
// callback errors, URLs, response bodies, or wrapped request arguments.
func safeExecutionError(err error) string {
	var failure *management.Failure
	if errors.As(err, &failure) {
		return failure.Error()
	}
	if errors.Is(err, context.Canceled) {
		return "operation was canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "operation deadline was exceeded"
	}
	return "operation could not complete its validation, submission, or follow-up observation"
}
