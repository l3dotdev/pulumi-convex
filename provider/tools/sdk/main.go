// Command sdk generates the current Node.js SDK with the module-pinned Pulumi
// generator. Only generated paths are written; handwritten tests/overlays remain.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/blang/semver"
	"github.com/pulumi/pulumi/pkg/v3/codegen/nodejs"
	"github.com/pulumi/pulumi/pkg/v3/codegen/schema"
)

type offlineLoader struct{}

func (offlineLoader) LoadPackage(string, *semver.Version) (*schema.Package, error) {
	return nil, errors.New("SDK generation does not load external provider schemas")
}

func (offlineLoader) LoadPackageV2(context.Context, *schema.PackageDescriptor) (*schema.Package, error) {
	return nil, errors.New("SDK generation does not load external provider schemas")
}

func (offlineLoader) LoadPackageReference(string, *semver.Version) (schema.PackageReference, error) {
	return nil, errors.New("SDK generation does not load external provider schemas")
}

func (offlineLoader) LoadPackageReferenceV2(context.Context, *schema.PackageDescriptor) (schema.PackageReference, error) {
	return nil, errors.New("SDK generation does not load external provider schemas")
}

func main() {
	check := flag.Bool("check", false, "verify generated files without writing")
	flag.Parse()
	if err := run("schema.json", "../sdk/nodejs", *check); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(data []byte) (map[string][]byte, error) {
	var spec schema.PackageSpec
	if err := json.Unmarshal(data, &spec); err != nil {
		return nil, err
	}
	pkg, err := schema.ImportSpec(spec, map[string]schema.Language{"nodejs": nodejs.Importer}, offlineLoader{}, schema.ValidationOptions{})
	if err != nil {
		return nil, err
	}
	files, err := nodejs.GeneratePackage("pulumi-convex", pkg, nil, nil, false, offlineLoader{})
	if err != nil {
		return nil, err
	}
	// Source-package entrypoints are repository packaging policy. Name, version,
	// dependencies, and plugin metadata come exclusively from the schema.
	var manifest map[string]any
	if err := json.Unmarshal(files["package.json"], &manifest); err != nil {
		return nil, err
	}
	manifest["main"], manifest["types"] = "bin/index.js", "bin/index.d.ts"
	manifest["files"] = []string{"bin", "README.md", "LICENSE"}
	manifest["publishConfig"] = map[string]string{"access": "public"}
	files["package.json"], err = json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	files["package.json"] = append(files["package.json"], '\n')
	return files, nil
}

func run(input, output string, check bool) error {
	data, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	files, err := generate(data)
	if err != nil {
		return err
	}
	// The repository license is canonical; ship the exact same text with npm.
	license, err := os.ReadFile(filepath.Join(filepath.Dir(input), "..", "LICENSE"))
	if err != nil {
		return err
	}
	files["LICENSE"] = license
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		path := filepath.Join(output, filepath.FromSlash(name))
		if check {
			actual, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !bytes.Equal(actual, files[name]) {
				return fmt.Errorf("generated Node.js SDK is stale at %s; run pnpm generate:sdk", name)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, files[name], 0o644); err != nil {
			return err
		}
	}
	return nil
}
