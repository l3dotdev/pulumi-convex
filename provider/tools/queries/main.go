// Command queries validates GET mappings/evidence and generates their API reference.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/l3dev/pulumi-convex/provider/internal/querydocs"
)

func main() {
	directory := flag.String("provider", ".", "provider directory")
	output := flag.String("out", "../docs/queries.generated.md", "query API documentation path")
	check := flag.Bool("check", false, "validate mappings/evidence/docs without writing")
	flag.Parse()
	if err := querydocs.Write(*directory, *output, *check); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
