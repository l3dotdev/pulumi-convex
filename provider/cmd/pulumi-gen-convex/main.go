// Command pulumi-gen-convex writes the inferred provider schema.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	convex "github.com/l3dev/pulumi-convex/provider/internal/provider"
	"github.com/l3dev/pulumi-convex/provider/internal/version"
	p "github.com/pulumi/pulumi-go-provider"
)

func main() {
	output := flag.String("out", "schema.json", "schema output file")
	check := flag.Bool("check", false, "verify the schema without rewriting it")
	flag.Parse()
	if err := run(context.Background(), *output, *check); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, output string, check bool) error {
	provider, err := convex.New()
	if err != nil {
		return err
	}
	schema, err := p.GetSchema(ctx, version.Name, version.Version, provider)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if check {
		existing, err := os.ReadFile(output)
		if err != nil {
			return err
		}
		if !bytes.Equal(existing, data) {
			return fmt.Errorf("provider schema is stale; run pnpm generate:schema")
		}
		return nil
	}
	return os.WriteFile(output, data, 0o644)
}
