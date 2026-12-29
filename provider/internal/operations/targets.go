package operations

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/l3dev/pulumi-convex/provider/internal/configuration"
	"github.com/l3dev/pulumi-convex/provider/internal/identity"
	"github.com/l3dev/pulumi-convex/provider/internal/management"
	"github.com/pulumi/pulumi-go-provider/infer"
	"github.com/pulumi/pulumi/sdk/v3/go/property"
)

type TeamScope struct {
	TeamID *string `pulumi:"teamId,optional"`
}

func (scope *TeamScope) Annotate(a infer.Annotator) {
	a.Describe(&scope.TeamID, "Canonical decimal team ID, or the explicitly selected provider's teamId convenience default. A scope change requests a replacement operation, not a transfer.")
}

func teamDefaults(ctx context.Context, raw property.Map) property.Map {
	if raw.Get("teamId").IsNull() {
		if runtime := configuration.FromContext(ctx); runtime != nil {
			if value := runtime.TeamIDValue(); !value.IsNull() {
				raw = raw.Set("teamId", value)
			}
		}
	}
	return raw
}

func scopeTeamID(scope TeamScope) (int64, error) {
	if scope.TeamID == nil {
		return 0, errors.New("set an explicit teamId or provider teamId convenience default")
	}
	return identity.ParseInteger(*scope.TeamID)
}

func operationClient(ctx context.Context) (*management.Client, error) {
	runtime := configuration.FromContext(ctx)
	if runtime == nil {
		return nil, errors.New("operation provider runtime is unavailable")
	}
	return runtime.Client()
}

func validateDeploymentTarget(name string) error {
	if name == "" || len(name) > 256 || name == "." || name == ".." || strings.ContainsAny(name, "/\\?#%|:") || url.PathEscape(name) != name {
		return errors.New("set an unescaped, non-secret deployment name, not a URL, path, or key")
	}
	return nil
}
