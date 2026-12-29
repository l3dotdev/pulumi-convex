package management

import (
	"encoding/json"
	"testing"
)

func TestWireSchemaNullUnionsReferencesAndRecursionFailClosed(t *testing.T) {
	t.Parallel()
	null := wireSchema{Type: json.RawMessage(`"null"`)}
	text := wireSchema{Type: json.RawMessage(`"string"`)}
	tests := []struct {
		name   string
		schema wireSchema
		want   bool
	}{
		{"unconstrained", wireSchema{}, true},
		{"nullable-type-array", wireSchema{Type: json.RawMessage(`["string","null"]`)}, true},
		{"typed-nonnull", text, false},
		{"enum-null", wireSchema{Enum: []json.RawMessage{json.RawMessage(` null `)}}, true},
		{"enum-nonnull", wireSchema{Enum: []json.RawMessage{json.RawMessage(`"value"`)}}, false},
		{"one-match", wireSchema{OneOf: []wireSchema{null, text}}, true},
		{"zero-matches", wireSchema{OneOf: []wireSchema{text}}, false},
		{"ambiguous-matches", wireSchema{OneOf: []wireSchema{null, {}}}, false},
		{"any-match", wireSchema{AnyOf: []wireSchema{text, null}}, true},
		{"no-any-match", wireSchema{AnyOf: []wireSchema{text}}, false},
		{"missing-ref", wireSchema{Ref: "#/components/schemas/absent"}, false},
		{"external-ref", wireSchema{Ref: "https://fixture.invalid/schema"}, false},
		{"cycle", wireSchema{Ref: "#/components/schemas/cycle"}, false},
		{"nullable-ref", wireSchema{Ref: "#/components/schemas/nullable"}, true},
	}
	schemas := map[string]wireSchema{
		"cycle": {Ref: "#/components/schemas/cycle"}, "nullable": null,
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if actual := requiredShape([]byte("null"), test.schema, schemas, 0); actual != test.want {
				t.Fatalf("null acceptance = %v; want %v", actual, test.want)
			}
		})
	}
	if requiredShape([]byte(`"text"`), schemas["cycle"], schemas, 0) ||
		requiredShape([]byte(`{}`), wireSchema{Ref: "external"}, schemas, 0) ||
		requiredShape([]byte(`{}`), wireSchema{Ref: "#/components/schemas/absent"}, schemas, 0) ||
		requiredShape([]byte(`{}`), wireSchema{}, schemas, 65) {
		t.Fatal("unsafe reference/recursion accepted")
	}
}

func TestWireSchemaRejectsMalformedTypesAmbiguousUnionsAndNestedShapes(t *testing.T) {
	t.Parallel()
	stringSchema := wireSchema{Type: json.RawMessage(`"string"`)}
	for _, test := range []struct {
		data, declaration string
		want              bool
	}{
		{"", `"string"`, false}, {`"x"`, `{}`, false},
		{`[]`, `"array"`, true}, {`{}`, `"object"`, true},
		{`false`, `"boolean"`, true}, {`null`, `"null"`, true},
		{`1.5`, `"integer"`, false}, {`-1.5`, `"number"`, true},
		{`"1"`, `"number"`, false}, {`{}`, `"unknown"`, false},
	} {
		if got := schemaTypeMatches([]byte(test.data), []byte(test.declaration)); got != test.want {
			t.Fatal("wire type predicate returned unexpected result")
		}
	}
	for _, test := range []struct {
		data   string
		schema wireSchema
		want   bool
	}{
		{`"x"`, wireSchema{OneOf: []wireSchema{stringSchema, {}}}, false},
		{`"x"`, wireSchema{AnyOf: []wireSchema{{Type: json.RawMessage(`"integer"`)}}}, false},
		{`{}`, wireSchema{Required: []string{"name"}}, false},
		{`[]`, wireSchema{Required: []string{"name"}}, false},
		{`{"name":1}`, wireSchema{Properties: map[string]wireSchema{"name": stringSchema}}, false},
		{`{"name":"x"}`, wireSchema{Properties: map[string]wireSchema{"name": stringSchema}}, true},
		{`{}`, wireSchema{Items: &stringSchema}, false},
		{`[1]`, wireSchema{Items: &stringSchema}, false},
		{`["x"]`, wireSchema{Items: &stringSchema}, true},
		{`"other"`, wireSchema{Enum: []json.RawMessage{json.RawMessage(`"allowed"`)}}, false},
	} {
		if got := requiredShape([]byte(test.data), test.schema, nil, 0); got != test.want {
			t.Fatal("nested wire shape returned unexpected result")
		}
	}
}
