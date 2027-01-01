package resources

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/management"
)

func uncertainDefaultVariable(err error) bool {
	var failure *management.Failure
	return errors.As(err, &failure) && failure.Uncertain
}

const (
	defaultPending       = "defaultPending"
	propagationUncertain = "propagationUncertain"
)

func pendingDefaultVariable(state DefaultEnvironmentVariableState, intended DefaultEnvironmentVariableArgs) DefaultEnvironmentVariableState {
	outcome := defaultPending
	if intended.ApplyToExistingDeployments {
		outcome = propagationUncertain
	}
	value := intended.Value
	state.MutationOutcome, state.PendingValue, state.MetadataComplete = &outcome, &value, false
	return state
}

func carryDefaultRecovery(observed, previous DefaultEnvironmentVariableState) DefaultEnvironmentVariableState {
	if previous.MutationOutcome == nil {
		return observed
	}
	if *previous.MutationOutcome == defaultPending && previous.PendingValue != nil && observed.Value == *previous.PendingValue {
		return observed
	}
	observed.MutationOutcome, observed.PendingValue = previous.MutationOutcome, previous.PendingValue
	return observed
}

// Reconciliation observes the intended default; it never repeats the upsert.
// The outer budget includes scheduling, all read retries, and polling backoff.
func recoverDefaultVariable(ctx context.Context, client *management.Client, project int64, args DefaultEnvironmentVariableArgs) (DefaultEnvironmentVariableState, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var last error
	for attempt := range 5 {
		state, exists, err := readDefaultVariable(ctx, client, project, args)
		if err == nil && exists && state.Value == args.Value {
			return state, true, nil
		}
		last = err
		if err != nil {
			var failure *management.Failure
			if !errors.As(err, &failure) ||
				(failure.Kind != management.Transient && failure.Kind != management.Transport && failure.Kind != management.Throttled) {
				return DefaultEnvironmentVariableState{}, false, err
			}
		}
		if attempt == 4 {
			break
		}
		base := 100 * time.Millisecond * time.Duration(1<<attempt)
		delay := base/2 + time.Duration(rand.Float64()*float64(base/2))
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return DefaultEnvironmentVariableState{}, false, ctx.Err()
		case <-timer.C:
		}
	}
	if last == nil {
		last = errors.New("ambiguous default-variable outcome could not be confirmed by bounded exact-tuple reads")
	}
	return DefaultEnvironmentVariableState{}, false, last
}
