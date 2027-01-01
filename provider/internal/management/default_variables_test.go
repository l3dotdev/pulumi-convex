package management

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/oapi-codegen/nullable"
)

func defaultChange(name string) api.DefaultEnvironmentVariableChangeArgs {
	enabled := false
	return api.DefaultEnvironmentVariableChangeArgs{
		Name: name, DeploymentType: api.DeploymentTypeProd, Value: nullable.NewNullableWithValue("secret"), ApplyToExistingDeployments: &enabled,
	}
}

func TestDefaultVariablesProjectSerializationAndProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		var names []string
		block := make(chan struct{})
		client, _ := New(Options{
			AccessToken: ptr("fixture"), RequestsPerSecond: ptr(float64(100)),
			DefaultVariableBatchSize: ptr(1),
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				var body api.UpdateDefaultEnvironmentVariablesArgs
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				mu.Lock()
				names = append(names, body.Changes[0].Name)
				mu.Unlock()
				if body.Changes[0].Name == "blocked" {
					<-block
				}
				return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
			}),
		})
		var wg sync.WaitGroup
		wg.Go(func() {
			if err := client.UpdateDefaultVariable(context.Background(), 1, defaultChange("blocked")); err != nil {
				t.Error(err)
			}
		})
		synctest.Wait()
		for range 2 {
			wg.Go(func() {
				if err := client.UpdateDefaultVariable(context.Background(), 1, defaultChange("same-tuple")); err != nil {
					t.Error(err)
				}
			})
			synctest.Wait()
		}
		other := make(chan error, 1)
		go func() { other <- client.UpdateDefaultVariable(context.Background(), 2, defaultChange("other-project")) }()
		if err := <-other; err != nil {
			t.Fatal(err)
		}
		if len(names) != 2 || names[1] != "other-project" {
			t.Fatal("another project stalled or a same-project write overlapped")
		}
		close(block)
		wg.Wait()
		synctest.Wait()
		if len(names) != 4 || names[2] != "same-tuple" || names[3] != "same-tuple" || len(client.writes) != 0 {
			t.Fatal("tuple intents were merged, reordered, or retained after completion")
		}
	})
}

func TestDefaultVariablesQueuedCancellationAndCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := make(chan struct{})
		var calls int
		client, _ := New(Options{
			AccessToken:              ptr("fixture"),
			DefaultVariableBatchSize: ptr(1),
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				<-block
				return &http.Response{StatusCode: 200, Body: io.NopCloser(http.NoBody)}, nil
			}),
		})
		first := make(chan error, 1)
		go func() { first <- client.UpdateDefaultVariable(context.Background(), 1, defaultChange("first")) }()
		synctest.Wait()
		ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
		defer cancel()
		err := client.UpdateDefaultVariable(ctx, 1, defaultChange("canceled"))
		var failure *Failure
		if !errors.As(err, &failure) || failure.Uncertain || !errors.Is(err, context.DeadlineExceeded) || calls != 1 {
			t.Fatal("canceled project-queued entry was dispatched or marked uncertain")
		}
		close(block)
		if err := <-first; err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(client.writes) != 0 {
			t.Fatal("idle coordinator was retained")
		}
		other, _ := New(Options{AccessToken: ptr("other")})
		if len(other.writes) != 0 || other == client {
			t.Fatal("new configured client inherited work")
		}
	})
}

func TestDefaultVariablesBatchCountAndTimedFlush(t *testing.T) {
	for _, count := range []int{1, 25} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var sizes []int
				var starts []time.Time
				client, _ := New(Options{
					AccessToken: ptr("fixture"), RequestsPerSecond: ptr(float64(100)),
					Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
						var body api.UpdateDefaultEnvironmentVariablesArgs
						if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
							t.Error(err)
						}
						sizes = append(sizes, len(body.Changes))
						starts = append(starts, time.Now())
						return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
					}),
				})
				start := time.Now()
				var wg sync.WaitGroup
				for i := range count {
					wg.Go(func() {
						if err := client.UpdateDefaultVariable(context.Background(), 1, defaultChange(fmt.Sprint(i))); err != nil {
							t.Error(err)
						}
					})
				}
				wg.Wait()
				expected := 1
				if count == 25 {
					expected = 2
				}
				if len(sizes) != expected || sizes[0] != min(count, 20) {
					t.Fatalf("wrong batch sizes: %v", sizes)
				}
				if count == 1 && starts[0].Sub(start) != defaultVariableBatchWait {
					t.Fatal("single entry did not flush after its bounded window")
				}
			})
		})
	}
}

func TestDefaultVariablesBatchBytesAndOversizedIndividual(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var sizes []int
		client, _ := New(Options{
			AccessToken: ptr("fixture"), RequestsPerSecond: ptr(float64(100)),
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				encoded, _ := io.ReadAll(r.Body)
				var body api.UpdateDefaultEnvironmentVariablesArgs
				if err := json.Unmarshal(encoded, &body); err != nil {
					t.Error(err)
				}
				if len(body.Changes) != 1 || len(encoded) < 150<<10 {
					t.Error("aggregate byte limit was ignored or a value was truncated")
				}
				sizes = append(sizes, len(encoded))
				return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
			}),
		})
		var wg sync.WaitGroup
		for i, size := range []int{150 << 10, 150 << 10, 300 << 10} {
			wg.Go(func() {
				change := defaultChange(fmt.Sprint(i))
				change.Value = nullable.NewNullableWithValue(strings.Repeat("x", size))
				if err := client.UpdateDefaultVariable(context.Background(), 1, change); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if len(sizes) != 3 {
			t.Fatal("oversized changes were dropped or improperly aggregated")
		}
	})
}

func TestDefaultVariablesBatchCancellationIsolation(t *testing.T) {
	for _, phase := range []string{"before-dispatch", "after-dispatch", "all-canceled", "different-deadlines"} {
		t.Run(phase, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				block := make(chan struct{})
				var received []string
				client, _ := New(Options{
					AccessToken: ptr("fixture"), DefaultVariableBatchSize: ptr(2),
					Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
						var body api.UpdateDefaultEnvironmentVariablesArgs
						if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
							t.Error(err)
						}
						for _, change := range body.Changes {
							received = append(received, change.Name)
						}
						switch phase {
						case "all-canceled":
							<-r.Context().Done()
							return nil, r.Context().Err()
						case "after-dispatch":
							<-block
						case "different-deadlines":
							time.Sleep(100 * time.Millisecond)
						}
						return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
					}),
				})
				if phase == "before-dispatch" {
					client.admission.throttle("1", time.Millisecond, time.Second)
				}
				firstCtx, cancelFirst := context.WithTimeout(context.Background(), 20*time.Millisecond)
				defer cancelFirst()
				secondCtx, cancelSecond := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancelSecond()
				first, second := make(chan error, 1), make(chan error, 1)
				go func() { first <- client.UpdateDefaultVariable(firstCtx, 1, defaultChange("first")) }()
				go func() { second <- client.UpdateDefaultVariable(secondCtx, 1, defaultChange("second")) }()
				synctest.Wait()
				if phase != "different-deadlines" {
					cancelFirst()
				}
				if phase == "all-canceled" {
					cancelSecond()
				}
				err := <-first
				var failure *Failure
				if !errors.As(err, &failure) || failure.Uncertain != (phase != "before-dispatch") {
					t.Fatalf("batch member lost dispatch/cancellation evidence: %v", err)
				}
				if phase == "after-dispatch" {
					close(block)
				}
				err = <-second
				if phase == "all-canceled" {
					if !errors.As(err, &failure) || !failure.Uncertain {
						t.Fatal("all-canceled dispatched batch lost uncertainty")
					}
				} else if err != nil {
					t.Fatalf("one batch member canceled its live peer: %v", err)
				}
				synctest.Wait()
				if phase == "before-dispatch" && (len(received) != 1 || received[0] != "second") {
					t.Fatal("canceled unsent entry remained in the dispatched body")
				}
				if len(client.writes) != 0 || client.admission.active != 0 {
					t.Fatal("batch completion retained workers or permits")
				}
			})
		})
	}
}

func TestDefaultVariablesBatchEligibilityAndDuplicateIntents(t *testing.T) {
	for _, batchSize := range []int{1, 20} {
		t.Run(fmt.Sprint(batchSize), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				requests := 0
				counts := map[string]int{}
				client, _ := New(Options{
					AccessToken: ptr("fixture"), RequestsPerSecond: ptr(float64(100)), DefaultVariableBatchSize: &batchSize,
					Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
						requests++
						var body api.UpdateDefaultEnvironmentVariablesArgs
						if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
							t.Error(err)
						}
						seen := map[string]bool{}
						for _, change := range body.Changes {
							if seen[change.Name] || batchSize == 1 && len(body.Changes) != 1 {
								t.Error("batch merged duplicate intents or ignored disabled aggregation")
							}
							seen[change.Name] = true
							counts[change.Name]++
							if (change.Value.IsNull() || *change.ApplyToExistingDeployments) && len(body.Changes) != 1 {
								t.Error("propagation/deletion was aggregated")
							}
						}
						return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
					}),
				})
				changes := []api.DefaultEnvironmentVariableChangeArgs{
					defaultChange("first"), defaultChange("second"), defaultChange("propagated"),
					defaultChange("deleted"), defaultChange("duplicate"), defaultChange("duplicate"),
				}
				changes[2].ApplyToExistingDeployments = ptr(true)
				changes[3].Value = nullable.NewNullNullable[string]()
				var wg sync.WaitGroup
				for _, change := range changes {
					wg.Go(func() {
						if err := client.UpdateDefaultVariable(context.Background(), 1, change); err != nil {
							t.Error(err)
						}
					})
					synctest.Wait()
				}
				wg.Wait()
				expected := 5
				if batchSize == 1 {
					expected = 6
				}
				if requests != expected || counts["duplicate"] != 2 || len(counts) != 5 {
					t.Fatalf("tuple ownership or eligibility changed: requests=%d counts=%v", requests, counts)
				}
			})
		})
	}
}

func TestDefaultVariablesTupleTurnIncludesConfirmation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, _ := New(Options{
			AccessToken: ptr("fixture"), DefaultVariableBatchSize: ptr(1),
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
			}),
		})
		release, err := client.DefaultVariableTurn(context.Background(), 1, api.DeploymentTypeProd, "same")
		if err != nil {
			t.Fatal(err)
		}
		if err := client.UpdateDefaultVariable(context.Background(), 1, defaultChange("same")); err != nil {
			t.Fatal(err)
		}
		// The POST has completed, but this resource still owns its verification
		// turn. Another intent for the same tuple must continue waiting.
		next := make(chan func(), 1)
		go func() {
			free, err := client.DefaultVariableTurn(context.Background(), 1, api.DeploymentTypeProd, "same")
			if err != nil {
				t.Error(err)
				return
			}
			next <- free
		}()
		synctest.Wait()
		select {
		case <-next:
			t.Fatal("same-tuple intent overtook unresolved confirmation")
		default:
		}
		other, err := client.DefaultVariableTurn(context.Background(), 1, api.DeploymentTypeDev, "same")
		if err != nil {
			t.Fatal("independent tuple stalled behind confirmation")
		}
		other()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := client.DefaultVariableTurn(ctx, 1, api.DeploymentTypeProd, "same"); err == nil {
			t.Fatal("canceled tuple reservation was retained")
		}
		release()
		release()
		(<-next)()
		synctest.Wait()
		if len(client.tuples) != 0 {
			t.Fatal("tuple turns were leaked after completion/cancellation")
		}
	})
}
