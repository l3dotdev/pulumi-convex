package querydocs

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/contract"
	"github.com/pulumi/pulumi/pkg/v3/codegen/schema"
)

func fixture() (schema.PackageSpec, map[string]contract.Operation, contract.Inventory) {
	spec := schema.PackageSpec{Functions: map[string]schema.FunctionSpec{
		"convex:index:getFixture": {Description: "Read fixture only.", Inputs: &schema.ObjectTypeSpec{},
			ReturnType: &schema.ReturnTypeSpec{ObjectTypeSpec: &schema.ObjectTypeSpec{
				Properties: map[string]schema.PropertySpec{"value": {TypeSpec: schema.TypeSpec{Type: "string"}, Secret: true}}, Required: []string{"value"},
			}}},
	}}
	operations := map[string]contract.Operation{"GET /fixture": {ID: "get fixture", Security: []map[string][]string{{"PAT": {}}}}}
	inventory := contract.Inventory{RetryPolicyDefault: "never", LiveVerificationDefault: "not-run",
		Bindings: map[string]contract.Binding{"GET /fixture": {Kind: "query", Surfaces: []string{"getFixture"}, Implementation: "implemented", ContractVerification: "passed", RetryPolicy: "safe-read", ContractTests: []string{"internal/querydocs/querydocs_test.go:TestQueryDocsRejectMissingMappingsAndEvidence"}}}}
	return spec, operations, inventory
}

func TestQueryDocsRejectMissingMappingsAndEvidence(t *testing.T) {
	for _, change := range []func(*schema.PackageSpec, map[string]contract.Operation, *contract.Inventory){
		func(_ *schema.PackageSpec, _ map[string]contract.Operation, inventory *contract.Inventory) {
			delete(inventory.Bindings, "GET /fixture")
		},
		func(spec *schema.PackageSpec, _ map[string]contract.Operation, _ *contract.Inventory) {
			delete(spec.Functions, "convex:index:getFixture")
		},
		func(spec *schema.PackageSpec, _ map[string]contract.Operation, _ *contract.Inventory) {
			spec.Functions["convex:index:extra"] = spec.Functions["convex:index:getFixture"]
		},
		func(_ *schema.PackageSpec, operations map[string]contract.Operation, _ *contract.Inventory) {
			operations["GET /new"] = contract.Operation{ID: "new"}
		},
		func(_ *schema.PackageSpec, _ map[string]contract.Operation, inventory *contract.Inventory) {
			value := inventory.Bindings["GET /fixture"]
			value.ContractTests = nil
			inventory.Bindings["GET /fixture"] = value
		},
		func(_ *schema.PackageSpec, _ map[string]contract.Operation, inventory *contract.Inventory) {
			value := inventory.Bindings["GET /fixture"]
			value.Surfaces = []string{"Resource.read"}
			inventory.Bindings["GET /fixture"] = value
		},
		func(_ *schema.PackageSpec, _ map[string]contract.Operation, inventory *contract.Inventory) {
			value := inventory.Bindings["GET /fixture"]
			value.Implementation = "pending"
			inventory.Bindings["GET /fixture"] = value
		},
	} {
		spec, operations, inventory := fixture()
		change(&spec, operations, &inventory)
		if _, err := Render(spec, operations, inventory); err == nil {
			t.Fatal("query-accounting gap accepted")
		}
	}
	spec, operations, inventory := fixture()
	document, err := Render(spec, operations, inventory)
	if err != nil || !bytes.Contains(document, []byte("getFixtureOutput")) || !bytes.Contains(document, []byte("live `not-run`")) || !bytes.Contains(document, []byte("Secret result paths: `value`")) {
		t.Fatal("query documentation lost SDK form, sensitivity or live status")
	}
	directory := filepath.Join("..", "..")
	if err := checkEvidence(directory, "internal/querydocs/querydocs_test.go:TestQueryDocsRejectMissingMappingsAndEvidence"); err != nil {
		t.Fatal(err)
	}
	for _, reference := range []string{"../outside_test.go:TestX", "C:\\outside_test.go:TestX", "internal/querydocs/querydocs_test.go:Missing", "internal/querydocs/missing_test.go:TestX", "no-separator"} {
		if checkEvidence(directory, reference) == nil {
			t.Fatal("invalid/missing query evidence accepted")
		}
	}
}

func TestCommittedQueryReferenceAndReadOnlyStaleness(t *testing.T) {
	directory := filepath.Join("..", "..")
	output := filepath.Join(t.TempDir(), "queries.md")
	if err := Write(directory, output, false); err != nil {
		t.Fatal(err)
	}
	if err := Write(directory, output, true); err != nil {
		t.Fatal(err)
	}
	generated, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(directory, "api", "management-openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	operations, err := contract.Operations(raw)
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	for key := range operations {
		if strings.HasPrefix(key, "GET ") {
			reads++
		}
	}
	if strings.Count(string(generated), "- Operation: `GET ") != reads {
		t.Fatal("query reference lost a pinned read")
	}
	if !bytes.Contains(generated, []byte("items[].value")) || !bytes.Contains(generated, []byte("items[].metadataJson")) {
		t.Fatal("nested query secret fields missing")
	}
	if err := Write(directory, filepath.Join(directory, "..", "docs", "queries.generated.md"), true); err != nil {
		t.Fatal(err)
	}
	stale := []byte("stale query documentation\n")
	if err := os.WriteFile(output, stale, 0o600); err != nil {
		t.Fatal(err)
	}
	if Write(directory, output, true) == nil {
		t.Fatal("stale docs accepted")
	}
	actual, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(actual, stale) {
		t.Fatal("read-only docs check rewrote the file")
	}
	if Write(directory, filepath.Join(t.TempDir(), "missing.md"), true) == nil {
		t.Fatal("missing docs accepted")
	}
}

func TestNestedSecretPathsAndPublicTypeNames(t *testing.T) {
	spec := schema.PackageSpec{Types: map[string]schema.ComplexTypeSpec{
		"convex:index:Nested": {ObjectTypeSpec: schema.ObjectTypeSpec{Properties: map[string]schema.PropertySpec{
			"email": {TypeSpec: schema.TypeSpec{Type: "string"}, Secret: true},
			"cycle": {TypeSpec: schema.TypeSpec{Ref: "#/types/convex:index:Nested"}},
		}}},
	}}
	fields := map[string]schema.PropertySpec{"items": {TypeSpec: schema.TypeSpec{Type: "array", Items: &schema.TypeSpec{Ref: "#/types/convex:index:Nested"}}}}
	paths := secretFields(spec, fields, "", map[string]bool{})
	if len(paths) != 1 || paths[0] != "items[].email" {
		t.Fatal("nested secret paths lost or recursive type looped")
	}
	seen := map[string]bool{}
	collectTypes(spec, fields, seen)
	if len(seen) != 1 || !seen["convex:index:Nested"] {
		t.Fatal("referenced result type graph lost or looped")
	}
	if typeName(fields["items"].TypeSpec) != "Nested[]" || typeName(schema.TypeSpec{Type: "string"}) != "string" {
		t.Fatal("query type names not stable")
	}
}
