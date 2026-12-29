// A test-only plugin exercises shared operation receipts without publishing a
// synthetic action in the production provider or consumer SDK.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/l3dev/pulumi-convex/provider/internal/testutil"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
)

func main() {
	provider, err := testutil.NewReceiptProvider()
	if err == nil {
		err = provider.Run(context.Background(), version.Name, version.Version)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
