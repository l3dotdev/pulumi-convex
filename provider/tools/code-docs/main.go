package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/l3dev/pulumi-convex/provider/internal/codedocs"
)

func main() {
	directory := flag.String("provider", ".", "provider directory")
	output := flag.String("out", "../docs/code-deployment.generated.md", "generated code API reference")
	check := flag.Bool("check", false, "compare without writing")
	flag.Parse()
	if err := codedocs.Write(*directory, *output, *check); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
