package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSDKGenerationMetadataDeterminismAndOfflineLoader(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../schema.json")
	if err != nil {
		t.Fatal(err)
	}
	first, err := generate(data)
	if err != nil {
		t.Fatal(err)
	}
	second, err := generate(data)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("SDK generation is nondeterministic: %v", err)
	}
	var manifest struct {
		Name         string            `json:"name"`
		Version      string            `json:"version"`
		Main         string            `json:"main"`
		Types        string            `json:"types"`
		Files        []string          `json:"files"`
		Dependencies map[string]string `json:"dependencies"`
		Pulumi       struct {
			Name, Version, Server string
			Resource              bool
		} `json:"pulumi"`
	}
	if err := json.Unmarshal(first["package.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Name != "@l3dev/pulumi-convex" || manifest.Version != "1.0.0" ||
		manifest.Main != "bin/index.js" || manifest.Types != "bin/index.d.ts" || manifest.Pulumi.Name != "convex" ||
		!reflect.DeepEqual(manifest.Files, []string{"bin", "README.md", "LICENSE"}) ||
		manifest.Pulumi.Version != manifest.Version || !manifest.Pulumi.Resource || len(manifest.Dependencies) != 1 ||
		manifest.Dependencies["@pulumi/pulumi"] == "" ||
		manifest.Pulumi.Server != "https://github.com/l3dotdev/pulumi-convex/releases/download/v${VERSION}" {
		t.Fatal("SDK identity, version, plugin metadata, or dependency policy changed")
	}
	if !bytes.Contains(first["utilities.ts"], []byte(`pluginDownloadURL: "https://github.com/l3dotdev/pulumi-convex/releases/download/v${VERSION}"`)) {
		t.Fatal("resource/invoke defaults lost the reviewed plugin archive host")
	}
	readme, err := os.ReadFile("../../internal/provider/nodejs-readme.md")
	if err != nil || !bytes.Equal(first["README.md"], readme) {
		t.Fatal("generated package README differs from its consumer-facing Markdown source")
	}
	if !bytes.Contains(first["deployment.ts"], []byte("class Deployment")) ||
		!bytes.Contains(first["project.ts"], []byte("class Project")) ||
		!bytes.Contains(first["codeDeployment.ts"], []byte(`"convex:index:CodeDeployment"`)) ||
		!bytes.Contains(first["codeDeployment.ts"], []byte(`additionalSecretOutputs: ["deployKey"]`)) ||
		!bytes.Contains(first["operations/teamInvitation.ts"], []byte(`"convex:operations:TeamInvitation"`)) ||
		!bytes.Contains(first["getProject.ts"], []byte("function getProjectOutput")) ||
		!bytes.Contains(first["types/enums/index.ts"], []byte(`Default: "default"`)) {
		t.Fatal("resource or serialization-stable setting bindings missing")
	}
	loader := offlineLoader{}
	if _, err := loader.LoadPackage("external", nil); err == nil {
		t.Fatal("external schema accepted")
	}
	if _, err := loader.LoadPackageV2(t.Context(), nil); err == nil {
		t.Fatal("external schema accepted")
	}
	if _, err := loader.LoadPackageReference("external", nil); err == nil {
		t.Fatal("external schema accepted")
	}
	if _, err := loader.LoadPackageReferenceV2(t.Context(), nil); err == nil {
		t.Fatal("external schema accepted")
	}
	if _, err := generate([]byte("invalid JSON")); err == nil {
		t.Fatal("invalid schema accepted")
	}
}

func TestSDKLicenseMatchesRepositoryAndCheckNeverRepairsIt(t *testing.T) {
	t.Parallel()
	output := t.TempDir()
	if err := run("../../schema.json", output, false); err != nil {
		t.Fatal(err)
	}
	canonical, err := os.ReadFile("../../../LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	license := filepath.Join(output, "LICENSE")
	if actual, err := os.ReadFile(license); err != nil || !bytes.Equal(actual, canonical) {
		t.Fatal("SDK license differs from canonical repository license", err)
	}
	if err := os.Remove(license); err != nil {
		t.Fatal(err)
	}
	if err := run("../../schema.json", output, true); err == nil {
		t.Fatal("SDK check accepted a missing license")
	}
	if _, err := os.Stat(license); !os.IsNotExist(err) {
		t.Fatal("read-only check repaired a missing license", err)
	}
	if err := os.WriteFile(license, []byte("stale license"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run("../../schema.json", output, true); err == nil {
		t.Fatal("SDK check accepted a stale license")
	}
	if actual, err := os.ReadFile(license); err != nil || string(actual) != "stale license" {
		t.Fatal("read-only check overwrote a stale license", err)
	}
	// A missing canonical license must fail before any generated file is written.
	root := t.TempDir()
	input := filepath.Join(root, "provider", "schema.json")
	data, err := os.ReadFile("../../schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(input), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, data, 0o600); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	if err := run(input, empty, false); err == nil {
		t.Fatal("SDK generation accepted a missing repository license")
	}
	if entries, err := os.ReadDir(empty); err != nil || len(entries) != 0 {
		t.Fatal("missing repository license left partially generated SDK files", err)
	}
}

func TestSDKCheckPreservesHandwrittenFilesAndDoesNotRepairStaleOutput(t *testing.T) {
	t.Parallel()
	output := t.TempDir()
	sentinels := []string{filepath.Join(output, "tests", "consumer.test.ts"), filepath.Join(output, "overlays", "helper.ts")}
	for _, sentinel := range sentinels {
		if err := os.MkdirAll(filepath.Dir(sentinel), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(sentinel, []byte("// handwritten\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := run("../../schema.json", output, false); err != nil {
		t.Fatal(err)
	}
	if err := run("../../schema.json", output, true); err != nil {
		t.Fatal(err)
	}
	for _, sentinel := range sentinels {
		if actual, err := os.ReadFile(sentinel); err != nil || string(actual) != "// handwritten\n" {
			t.Fatal("generation overwrote handwritten tests/overlays")
		}
	}
	path := filepath.Join(output, "deployment.ts")
	if err := os.WriteFile(path, []byte("// stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run("../../schema.json", output, true); err == nil {
		t.Fatal("SDK check accepted stale generated output")
	}
	if actual, err := os.ReadFile(path); err != nil || string(actual) != "// stale\n" {
		t.Fatal("read-only check silently regenerated output")
	}
	if err := run("does-not-exist.json", output, true); err == nil {
		t.Fatal("missing schema was a successful no-op")
	}
}
