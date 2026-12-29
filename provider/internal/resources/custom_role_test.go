package resources

import (
	"context"
	"errors"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/api"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/pulumi/pulumi-go-provider/infer"
)

func TestRoleCallbacksRequireRuntimeAndCanonicalIdentity(t *testing.T) {
	role := &CustomRole{}
	for _, id := range []string{"bad", "v1/custom-role/01/1", "v1/custom-role/1/0"} {
		if _, err := role.Read(t.Context(), infer.ReadRequest[CustomRoleArgs, CustomRoleState]{ID: id}); err == nil {
			t.Fatal("unconfigured or malformed role Read succeeded")
		}
		if _, err := role.Delete(t.Context(), infer.DeleteRequest[CustomRoleState]{ID: id}); err == nil {
			t.Fatal("unconfigured or malformed role Delete succeeded")
		}
	}
	none := []RoleStatement{}
	if _, err := role.Create(t.Context(), infer.CreateRequest[CustomRoleArgs]{Inputs: CustomRoleArgs{Name: "role", Statements: none}}); err == nil {
		t.Fatal("role create accepted unresolved team")
	}
	if _, err := role.Create(t.Context(), infer.CreateRequest[CustomRoleArgs]{Inputs: CustomRoleArgs{TeamID: new("0"), Name: "role", Statements: none}}); err == nil {
		t.Fatal("unconfigured provider created a role")
	}
	fixture := testutil.NewAPI(t)
	client, err := management.New(fixture.Options("fixture-token"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := readCustomRole(ctx, client, 0, 0); !errors.Is(err, context.Canceled) || len(fixture.Records()) != 0 {
		t.Fatal("cancelled role lookup reached API")
	}
	for _, test := range []struct {
		remote     api.CustomRoleResponse
		team, role int64
	}{
		{api.CustomRoleResponse{ID: 0, TeamID: 1}, 0, 0},
		{api.CustomRoleResponse{ID: 1, TeamID: 0}, 0, 0},
		{api.CustomRoleResponse{ID: 0, TeamID: 0, CreateTime: 1 << 53}, 0, 0},
	} {
		if _, err := customRoleState(test.remote, test.team, test.role); err == nil {
			t.Fatal("unverified role response identity/timestamp accepted")
		}
	}
}
