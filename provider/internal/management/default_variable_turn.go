package management

import (
	"context"
	"slices"
	"sync"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
)

type defaultVariableTuple struct {
	project int64
	kind    api.DeploymentType
	name    string
}

type defaultVariableTurn struct{ ready chan struct{} }

// DefaultVariableTurn reserves one tuple until the resource RPC finishes its
// write and confirmation/recovery reads. Different tuples can still batch.
func (c *Client) DefaultVariableTurn(ctx context.Context, project int64, kind api.DeploymentType, name string) (func(), error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.timeout)
	defer cancel()
	key := defaultVariableTuple{project: project, kind: kind, name: name}
	turn := &defaultVariableTurn{ready: make(chan struct{})}
	c.writesMu.Lock()
	if c.tuples == nil {
		c.tuples = map[defaultVariableTuple][]*defaultVariableTurn{}
	}
	c.tuples[key] = append(c.tuples[key], turn)
	if len(c.tuples[key]) == 1 {
		close(turn.ready)
	}
	c.writesMu.Unlock()
	var once sync.Once
	release := func() {
		once.Do(func() {
			c.writesMu.Lock()
			defer c.writesMu.Unlock()
			queue := c.tuples[key]
			index := slices.Index(queue, turn)
			queue = slices.Delete(queue, index, index+1)
			if len(queue) == 0 {
				delete(c.tuples, key)
			} else {
				c.tuples[key] = queue
				if index == 0 {
					close(queue[0].ready)
				}
			}
		})
	}
	select {
	case <-turn.ready:
	case <-ctx.Done():
	}
	if err := ctx.Err(); err != nil {
		release()
		return nil, &Failure{Operation: "update default environment variables", Kind: Canceled, cause: err}
	}
	return release, nil
}
