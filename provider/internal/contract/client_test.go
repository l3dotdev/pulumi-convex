package contract_test

import (
	"context"
	"encoding/json"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/contract"
)

// Assignments fail compilation if generation ever makes IDs floats or
// platform-width integers.
var (
	_ int64 = api.ProjectID(math.MaxInt64)
	_ int64 = api.TeamID(math.MaxInt64)
	_ int64 = api.AccessTokenID(math.MaxInt64)
	_ int64 = api.CustomRoleID(math.MaxInt64)
	_       = api.CreateCustomRoleHTTPResponse{}
	_       = api.CreateTeamHTTPResponse{}
	_       = api.CreateTeamAccessTokenHTTPResponse{}
)

func TestGeneratedIDsRetainPrecision(t *testing.T) {
	t.Parallel()
	var project api.ProjectID
	if err := json.Unmarshal([]byte("9223372036854775807"), &project); err != nil {
		t.Fatal(err)
	}
	if project != math.MaxInt64 {
		t.Fatalf("lost integer precision: %d", project)
	}
}

func TestClientRegeneration(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	// Two independent generations must both match the committed artifact.
	for range 2 {
		if err := contract.CheckClient(ctx, filepath.Join("..", "..")); err != nil {
			t.Fatal(err)
		}
	}
}
