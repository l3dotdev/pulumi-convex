package contract

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const normalizationFixture = `{
 "openapi":"3.1.0",
 "x-large-integer":9223372036854775807,
 "paths":{
  "/typed/{id}":{"get":{"operationId":"typed","parameters":[{"in":"path","name":"id","schema":{"type":"string"}}]}},
  "/missing/{id}":{"get":{"operationId":"missing","parameters":[{"in":"path","name":"id","required":true}]}}
 }
}`

const normalizationExceptions = `{"schemaVersion":1,"parameterSchemas":{"GET /missing/{id}#id":"consistent-path-occurrences"}}`

func TestNormalizePreservesSourceAndPrecision(t *testing.T) {
	t.Parallel()
	raw := []byte(normalizationFixture)
	before := Checksum(raw)
	first, err := Normalize(raw, []byte(normalizationExceptions))
	if err != nil {
		t.Fatal(err)
	}
	second, err := Normalize(raw, []byte(normalizationExceptions))
	if err != nil || !bytes.Equal(first, second) {
		t.Fatalf("nondeterministic normalization: %v", err)
	}
	if Checksum(raw) != before {
		t.Fatal("raw input bytes changed")
	}
	if !bytes.Contains(first, []byte("9223372036854775807")) {
		t.Fatal("normalization lost integer precision")
	}
	var result map[string]any
	if err := json.Unmarshal(first, &result); err != nil {
		t.Fatal(err)
	}
	occurrences, err := parameters(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, occurrence := range occurrences {
		schema, ok := occurrence.parameter["schema"].(map[string]any)
		if !ok || schema["type"] != "string" {
			t.Fatalf("missing corrected string schema: %#v", occurrence)
		}
	}
}

func TestNormalizationRejectsUnreviewedAndStaleCorrections(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, raw, corrections, expected string }{
		{"unreviewed occurrence", normalizationFixture, `{"schemaVersion":1,"parameterSchemas":{}}`, "unreviewed missing"},
		{"unknown rule", normalizationFixture, strings.ReplaceAll(normalizationExceptions, "consistent-path-occurrences", "guess"), "unreviewed correction rule"},
		{"stale correction", fixture, normalizationExceptions, "stale contract corrections"},
		{"conflicting evidence", strings.Replace(normalizationFixture, `"/missing/{id}"`, `"/other/{id}":{"get":{"operationId":"other","parameters":[{"in":"path","name":"id","schema":{"type":"integer"}}]}},"/missing/{id}"`, 1), normalizationExceptions, "conflicting typed evidence"},
		{"no evidence", strings.Replace(normalizationFixture, `"schema":{"type":"string"}`, `"content":{}`, 1), normalizationExceptions, "no typed evidence"},
		{"malformed exceptions", normalizationFixture, `{`, "decode exceptions"},
		{"unreviewed version", normalizationFixture, `{"schemaVersion":2}`, "unreviewed contract-exception"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Normalize([]byte(test.raw), []byte(test.corrections)); err == nil ||
				!strings.Contains(err.Error(), test.expected) {
				t.Fatalf("expected %q, got %v", test.expected, err)
			}
		})
	}
}

func TestPinnedNormalization(t *testing.T) {
	t.Parallel()
	directory := filepath.Join("..", "..", "api")
	raw, err := os.ReadFile(filepath.Join(directory, "management-openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	corrections, err := os.ReadFile(filepath.Join(directory, "contract-exceptions.json"))
	if err != nil {
		t.Fatal(err)
	}
	expected, err := Normalize(raw, corrections)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(filepath.Join(directory, "management-openapi.normalized.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, expected) {
		t.Fatal("normalized contract is stale")
	}

	// Removing only the allowlisted schema additions must reconstruct the
	// original document exactly at the JSON-value level.
	decode := func(data []byte) map[string]any {
		t.Helper()
		var value map[string]any
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	originalValue, correctedValue := decode(raw), decode(actual)
	occurrences, err := parameters(correctedValue)
	if err != nil {
		t.Fatal(err)
	}
	var rules Exceptions
	if err := json.Unmarshal(corrections, &rules); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, occurrence := range occurrences {
		if rules.ParameterSchemas[occurrence.location+"#"+occurrence.name] != "" {
			delete(occurrence.parameter, "schema")
			count++
		}
	}
	if count != len(rules.ParameterSchemas) {
		t.Fatalf("removed %d additions, expected %d", count, len(rules.ParameterSchemas))
	}
	before, err := json.Marshal(originalValue)
	if err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(correctedValue)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("normalization changed fields outside the reviewed schema additions")
	}
}
