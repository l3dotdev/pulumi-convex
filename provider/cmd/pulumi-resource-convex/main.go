package main

import (
	"context"
	"fmt"
	"os"

	convex "github.com/l3dev/pulumi-convex/provider/internal/provider"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	// Keep a direct diagnostic available without starting the plugin protocol.
	if len(args) == 1 && args[0] == "--version" {
		_, err := fmt.Fprintln(os.Stdout, version.Version)
		return err
	}

	provider, err := convex.New()
	if err != nil {
		return fmt.Errorf("constructing Convex provider: %w", err)
	}
	return provider.Run(ctx, version.Name, version.Version)
}
