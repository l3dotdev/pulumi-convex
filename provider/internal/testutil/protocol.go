package testutil

import (
	"context"
	"testing"

	"github.com/blang/semver"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	p "github.com/pulumi/pulumi-go-provider"
	"github.com/pulumi/pulumi-go-provider/integration"
)

func Protocol(t testing.TB, provider p.Provider) integration.Server {
	return ProtocolWithContext(t, t.Context(), provider)
}

func ProtocolWithContext(t testing.TB, ctx context.Context, provider p.Provider) integration.Server {
	t.Helper()
	server, err := integration.NewServer(ctx, version.Name, semver.MustParse(version.Version), integration.WithProvider(provider))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Cancel() })
	return server
}
