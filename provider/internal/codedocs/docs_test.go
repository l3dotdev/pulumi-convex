package codedocs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixtureSchema = `{"resources":{"convex:index:CodeDeployment":{"description":"Explicit code receipt.","inputProperties":{"deployKey":{"type":"string","secret":true},"dryRunOnPreview":{"type":"boolean","default":false},"sources":{"$ref":"#/types/convex:index:Sources","description":"Declared sources."},"names":{"type":"array","items":{"type":"string"}}},"requiredInputs":["deployKey"],"properties":{"deployKey":{"type":"string","secret":true},"lastAppliedFingerprint":{"type":"string"}}}}}`

func TestCodeReferenceDeterministicAndReadOnlyChecks(t *testing.T) {
	data, err := Render([]byte(fixtureSchema))
	if err != nil {
		t.Fatal(err)
	}
	repeat, err := Render([]byte(fixtureSchema))
	if err != nil || string(data) != string(repeat) {
		t.Fatal("code reference not deterministic")
	}
	for _, text := range []string{"| `deployKey` | `string` | true | — | true |", "| `dryRunOnPreview` | `boolean` | false | `false` | false |", "`convex:index:Sources`", "`string[]`", "Declared sources."} {
		if !strings.Contains(string(data), text) {
			t.Fatal("code reference lost schema metadata")
		}
	}
	root := t.TempDir()
	output := filepath.Join(root, "code.generated.md")
	if err := Write(root, output, true); err == nil {
		t.Fatal("missing schema passed")
	}
	if err := os.WriteFile(filepath.Join(root, "schema.json"), []byte(fixtureSchema), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, output, true); err == nil {
		t.Fatal("missing reference passed")
	}
	if err := os.WriteFile(output, []byte("user-owned stale marker"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, output, true); err == nil {
		t.Fatal("stale reference passed")
	}
	stale, err := os.ReadFile(output)
	if err != nil || string(stale) != "user-owned stale marker" {
		t.Fatal("check repaired/overwrote existing reference")
	}
	if err := Write(root, output, false); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, output, true); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"invalid", "{}", strings.ReplaceAll(fixtureSchema, `"secret":true`, `"secret":false`), strings.ReplaceAll(fixtureSchema, `"default":false`, `"default":true`)} {
		if _, err := Render([]byte(invalid)); err == nil {
			t.Fatal("incomplete/unsecret schema reference accepted")
		}
	}
}
