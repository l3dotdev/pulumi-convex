// Package codedocs renders the code resource's inferred API without runtime work.
package codedocs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pulumi/pulumi/pkg/v3/codegen/schema"
)

func Render(data []byte) ([]byte, error) {
	var spec schema.PackageSpec
	if err := json.Unmarshal(data, &spec); err != nil {
		return nil, errors.New("cannot decode provider schema for code API reference")
	}
	resource, ok := spec.Resources["convex:index:CodeDeployment"]
	if !ok || resource.Description == "" || !resource.InputProperties["deployKey"].Secret || !resource.Properties["deployKey"].Secret || resource.InputProperties["dryRunOnPreview"].Default != false {
		return nil, errors.New("code API reference requires registered documented CodeDeployment with secret key and false preview default")
	}
	var out strings.Builder
	out.WriteString("<!-- Generated from provider/schema.json. Do not edit by hand. -->\n\n# CodeDeployment API\n\n")
	out.WriteString("`convex:index:CodeDeployment` · `@l3dev/pulumi-convex.CodeDeployment`\n\n")
	out.WriteString(resource.Description + "\n\n")
	table := func(title string, properties map[string]schema.PropertySpec, required []string) {
		out.WriteString("## " + title + "\n\n| Property | Type | Required | Default | Secret |\n| --- | --- | --- | --- | --- |\n")
		names := make([]string, 0, len(properties))
		for name := range properties {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			property := properties[name]
			value := "—"
			if property.Default != nil {
				encoded, _ := json.Marshal(property.Default)
				value = "`" + strings.ReplaceAll(string(encoded), "|", "\\|") + "`"
			}
			fmt.Fprintf(&out, "| `%s` | `%s` | %t | %s | %t |\n", name, formatType(property.TypeSpec), slices.Contains(required, name), value, property.Secret)
		}
		out.WriteString("\n")
		for _, name := range names {
			if description := properties[name].Description; description != "" {
				fmt.Fprintf(&out, "### `%s`\n\n%s\n\n", name, description)
			}
		}
	}
	table("Inputs", resource.InputProperties, resource.RequiredInputs)
	table("Outputs", resource.Properties, resource.Required)
	out.WriteString("See [workspace boundaries](code-workspaces.md), [lifecycle and limits](code-deployment.md), and the [installed-workspace example](../examples/code-deployment/README.md). Fixture verification is not live acceptance.\n")
	return []byte(out.String()), nil
}

func formatType(value schema.TypeSpec) string {
	if value.Ref != "" {
		return strings.TrimPrefix(value.Ref, "#/types/")
	}
	if value.Type == "array" && value.Items != nil {
		return formatType(*value.Items) + "[]"
	}
	if value.Type != "" {
		return value.Type
	}
	if len(value.OneOf) > 0 {
		parts := make([]string, 0, len(value.OneOf))
		for _, part := range value.OneOf {
			parts = append(parts, formatType(part))
		}
		return strings.Join(parts, " / ")
	}
	return "unknown"
}

func Write(directory, output string, check bool) error {
	data, err := os.ReadFile(filepath.Join(directory, "schema.json"))
	if err != nil {
		return errors.New("code API reference requires the current generated provider schema")
	}
	rendered, err := Render(data)
	if err != nil {
		return err
	}
	if check {
		existing, err := os.ReadFile(output)
		if err != nil || !bytes.Equal(existing, rendered) {
			return errors.New("generated code API documentation is missing/stale; run pnpm generate:code:docs")
		}
		return nil
	}
	return os.WriteFile(output, rendered, 0o644)
}
