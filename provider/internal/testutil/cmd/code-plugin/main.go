package main

import (
	"context"
	"fmt"
	"os"

	"github.com/l3dev/pulumi-convex/provider/internal/resources"
	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	"github.com/pulumi/pulumi-go-provider/infer"
)

func main() {
	provider, err := testutil.NewCodeProvider(infer.Resource(&resources.Project{}), infer.Resource(&resources.Deployment{}), infer.Resource(&resources.DeployKey{}))
	if err == nil {
		err = provider.Run(context.Background(), version.Name, version.Version)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "private code-deployment fixture plugin failed")
		os.Exit(1)
	}
}
