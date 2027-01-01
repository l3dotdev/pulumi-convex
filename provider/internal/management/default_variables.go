package management

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
)

const defaultVariableOperation = "POST /projects/{project_id}/update_default_environment_variables"
const defaultVariableBatchBytes = 256 << 10
const defaultVariableBatchWait = 10 * time.Millisecond

type dispatchHookKey struct{}
type dispatchHook func(*http.Request) error

type defaultVariableIntent struct {
	ctx        context.Context
	change     api.DefaultEnvironmentVariableChangeArgs
	done       chan error
	mu         sync.Mutex
	dispatched bool
	queued     time.Time
	size       int
}

type defaultVariableQueue struct {
	pending []*defaultVariableIntent
	changed chan struct{}
}

func (q *defaultVariableQueue) notify() {
	close(q.changed)
	q.changed = make(chan struct{})
}

// UpdateDefaultVariable coordinates bounded writes per project. The registry
// belongs to this configured client and contains only active project queues.
func (c *Client) UpdateDefaultVariable(ctx context.Context, project int64, change api.DefaultEnvironmentVariableChangeArgs) error {
	ctx, cancel := context.WithTimeout(ctx, c.config.timeout)
	defer cancel()
	encoded, err := json.Marshal(change)
	if err != nil {
		return errors.New("cannot encode a default-variable change")
	}
	entry := &defaultVariableIntent{ctx: ctx, change: change, done: make(chan error, 1), queued: time.Now(), size: len(encoded)}
	c.writesMu.Lock()
	if c.writes == nil {
		c.writes = map[int64]*defaultVariableQueue{}
	}
	queue := c.writes[project]
	start := queue == nil
	if start {
		queue = &defaultVariableQueue{changed: make(chan struct{})}
		c.writes[project] = queue
	}
	queue.pending = append(queue.pending, entry)
	queue.notify()
	c.writesMu.Unlock()
	if start {
		go c.runDefaultVariables(project, queue)
	}
	select {
	case err := <-entry.done:
		return err
	case <-ctx.Done():
		c.writesMu.Lock()
		if index := slices.Index(queue.pending, entry); index >= 0 {
			queue.pending = slices.Delete(queue.pending, index, index+1)
			queue.notify()
		}
		c.writesMu.Unlock()
		return entry.result(ctx.Err())
	}
}

func (c *Client) runDefaultVariables(project int64, queue *defaultVariableQueue) {
	for {
		batch := c.collectDefaultVariables(project, queue)
		if len(batch) == 0 {
			return
		}
		c.sendDefaultVariables(project, batch)
	}
}

func batchEligible(entry *defaultVariableIntent) bool {
	return entry.change.ApplyToExistingDeployments != nil && !*entry.change.ApplyToExistingDeployments &&
		entry.change.Value.IsSpecified() && !entry.change.Value.IsNull()
}

func (c *Client) collectDefaultVariables(project int64, queue *defaultVariableQueue) []*defaultVariableIntent {
	for {
		c.writesMu.Lock()
		if len(queue.pending) == 0 {
			delete(c.writes, project)
			c.writesMu.Unlock()
			return nil
		}
		count, size, flush := 0, len(`{"changes":[]}`), false
		first := queue.pending[0]
		seen := map[string]bool{}
		limit := c.config.batchSize
		if !batchEligible(first) {
			limit = 1
		}
		for _, entry := range queue.pending {
			key := string(entry.change.DeploymentType) + "\x00" + entry.change.Name
			if count > 0 && (!batchEligible(entry) || seen[key] || size+entry.size+1 > defaultVariableBatchBytes) {
				flush = true
				break
			}
			seen[key] = true
			count++
			size += entry.size + 1
			if count == limit || size >= defaultVariableBatchBytes {
				flush = true
				break
			}
		}
		delay := time.Until(first.queued.Add(defaultVariableBatchWait))
		if flush || delay <= 0 {
			batch := slices.Clone(queue.pending[:count])
			queue.pending = slices.Delete(queue.pending, 0, count)
			c.writesMu.Unlock()
			return batch
		}
		changed := queue.changed
		c.writesMu.Unlock()
		timer := time.NewTimer(delay)
		select {
		case <-changed:
		case <-timer.C:
		}
		timer.Stop()
	}
}

func (entry *defaultVariableIntent) result(err error) error {
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if cause := entry.ctx.Err(); cause != nil {
		return &Failure{
			Operation: "update default environment variables", Kind: Canceled,
			cause: cause, Uncertain: entry.dispatched,
		}
	}
	return err
}

func (c *Client) sendDefaultVariables(project int64, batch []*defaultVariableIntent) {
	deadline := time.Time{}
	for _, entry := range batch {
		if d, ok := entry.ctx.Deadline(); ok {
			deadline = maxTime(deadline, d)
		}
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	var remaining atomic.Int32
	remaining.Store(int32(len(batch)))
	stops := make([]func() bool, 0, len(batch))
	for _, entry := range batch {
		stops = append(stops, context.AfterFunc(entry.ctx, func() {
			if remaining.Add(-1) == 0 {
				cancel()
			}
		}))
	}
	defer func() {
		for _, stop := range stops {
			stop()
		}
	}()
	// Rebuild only the body after HTTP admission. This closes the gap between
	// batch selection and actual dispatch: canceled unsent members are omitted.
	hook := dispatchHook(func(request *http.Request) error {
		for _, entry := range batch {
			entry.mu.Lock()
			defer entry.mu.Unlock()
		}
		live := make([]*defaultVariableIntent, 0, len(batch))
		body := api.UpdateDefaultEnvironmentVariablesArgs{}
		for _, entry := range batch {
			if entry.ctx.Err() == nil {
				live = append(live, entry)
				body.Changes = append(body.Changes, entry.change)
			}
		}
		if len(live) == 0 {
			return context.Canceled
		}
		encoded, err := json.Marshal(body)
		if err != nil {
			return errors.New("cannot encode a default-variable batch")
		}
		_ = request.Body.Close()
		request.Body = io.NopCloser(bytes.NewReader(encoded))
		request.ContentLength = int64(len(encoded))
		request.GetBody = nil // Never enable hidden transport replay.
		for _, entry := range live {
			entry.dispatched = true
		}
		return nil
	})
	ctx = context.WithValue(ctx, dispatchHookKey{}, hook)
	_, err := Call[struct{}](ctx, c, defaultVariableOperation,
		func(ctx context.Context, wire *api.Client) (*http.Response, error) {
			return wire.UpdateDefaultEnvironmentVariables(ctx, project, api.UpdateDefaultEnvironmentVariablesArgs{
				Changes: []api.DefaultEnvironmentVariableChangeArgs{},
			})
		})
	for _, entry := range batch {
		entry.done <- entry.result(err)
	}
}
