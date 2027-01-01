package management

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
)

type operationContextKey struct{}

var errOperationMismatch = errors.New("request does not match the selected Management API operation")

// Call bounds the whole logical operation, including response reads and backoff.
// Every retry reconstructs a typed request. Writes never enter the retry path.
func Call[T any](ctx context.Context, client *Client, key string,
	send func(context.Context, *api.Client) (*http.Response, error),
) (T, error) {
	var zero T
	operation, err := lookupOperation(key)
	if err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, client.config.timeout)
	defer cancel()
	ctx = context.WithValue(ctx, operationContextKey{}, operation)
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			// No new request was sent in this iteration.
			return zero, &Failure{Operation: operation.Name, Kind: Canceled, cause: err}
		}
		response, requestErr := send(ctx, client.API)
		retryAfter := ""
		if response != nil {
			retryAfter = response.Header.Get("Retry-After")
		}
		value, err := Decode[T](key, response, requestErr)
		if response != nil && response.Body != nil {
			// Decode owns closing; repeat the idempotent Close for analyzers
			// that cannot trace a generic helper.
			_ = response.Body.Close()
		}
		if err == nil {
			return value, nil
		}
		if ctx.Err() != nil {
			var failure *Failure
			uncertain := errors.As(err, &failure) && failure.Uncertain
			return zero, &Failure{
				Operation: operation.Name, Kind: Canceled, cause: ctx.Err(),
				Uncertain: uncertain,
			}
		}
		var failure *Failure
		if operation.Retry != "safe-read" || attempt >= client.config.retries ||
			errors.Is(requestErr, errOperationMismatch) ||
			!errors.As(err, &failure) || !retryable(failure) {
			return zero, err
		}
		delay, allowed := retryDelay(attempt, retryAfter, time.Now(), client.config.retryMin, client.config.retryMax)
		if !allowed {
			// Do not shorten a valid server delay to fit a local bound.
			return zero, err
		}
		if err := client.wait(ctx, delay); err != nil {
			return zero, &Failure{Operation: operation.Name, Kind: Canceled, cause: ctx.Err()}
		}
	}
}

func retryable(failure *Failure) bool {
	if failure.Kind == Transport {
		return true
	}
	switch failure.Status {
	case 408, 429, 500, 502, 503, 504:
		return true
	default:
		return false
	}
}

func retryDelay(attempt int, guidance string, now time.Time, minimum, maximum time.Duration) (time.Duration, bool) {
	base := minimum
	for range attempt {
		base = min(base*2, maximum)
	}
	// Equal jitter avoids synchronized retries without unbounded sleeps.
	delay := base/2 + time.Duration(rand.Float64()*float64(base-base/2))
	guidance = strings.TrimSpace(guidance)
	if seconds, err := strconv.ParseUint(guidance, 10, 64); err == nil {
		if seconds > uint64(maximum/time.Second) {
			return 0, false
		}
		delay = max(delay, time.Duration(seconds)*time.Second)
	} else if errors.Is(err, strconv.ErrRange) {
		return 0, false
	} else if date, err := http.ParseTime(guidance); err == nil {
		delay = max(delay, date.Sub(now))
	}
	return delay, delay <= maximum
}

func waitForRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func matchesOperation(request *http.Request, base string, operation operationContract) bool {
	if request.Method != operation.Method {
		return false
	}
	actual := strings.Split(request.URL.Path, "/")
	expected := strings.Split(base+operation.Path, "/")
	if len(actual) != len(expected) {
		return false
	}
	for i, segment := range expected {
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			if actual[i] == "" {
				return false
			}
		} else if segment != actual[i] {
			return false
		}
	}
	return true
}
