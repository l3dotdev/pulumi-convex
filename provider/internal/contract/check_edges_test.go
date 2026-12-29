package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func copyContractArtifact(t *testing.T, directory, name string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "api", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, name), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestVerificationRejectsMissingAndMalformedEvidenceWithoutRepair(t *testing.T) {
	t.Parallel()
	for _, missing := range []string{"management-openapi.json", "provenance.json", "operations.json"} {
		directory := t.TempDir()
		for _, name := range []string{"management-openapi.json", "provenance.json", "operations.json"} {
			if name != missing {
				copyContractArtifact(t, directory, name)
			}
		}
		if _, err := Verify(directory); err == nil {
			t.Fatal("missing evidence accepted")
		}
		if _, err := os.Stat(filepath.Join(directory, missing)); !os.IsNotExist(err) {
			t.Fatal("read-only checker repaired missing evidence")
		}
	}
	for _, name := range []string{"provenance.json", "operations.json"} {
		directory := t.TempDir()
		for _, file := range []string{"management-openapi.json", "provenance.json", "operations.json"} {
			copyContractArtifact(t, directory, file)
		}
		if err := os.WriteFile(filepath.Join(directory, name), []byte("invalid JSON"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Verify(directory); err == nil {
			t.Fatal("malformed evidence accepted")
		}
	}
	directory := t.TempDir()
	copyContractArtifact(t, directory, "management-openapi.json")
	if err := CheckNormalized(directory); err == nil {
		t.Fatal("missing corrections accepted")
	}
	if err := os.WriteFile(filepath.Join(directory, "contract-exceptions.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckNormalized(directory); err == nil {
		t.Fatal("unreviewed corrections accepted")
	}
	for _, name := range []string{"contract-exceptions.json", "management-openapi.normalized.json"} {
		copyContractArtifact(t, directory, name)
	}
	if err := os.Remove(filepath.Join(directory, "management-openapi.normalized.json")); err != nil {
		t.Fatal(err)
	}
	if err := CheckNormalized(directory); err == nil {
		t.Fatal("missing normalized file accepted")
	}
	if err := CheckGenerated(t.Context(), t.TempDir()); err == nil {
		t.Fatal("missing generation tree accepted")
	}
}

func TestInventoryDefaultsAndMultipleDocumentsAreRejected(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "operations.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReadInventory(append(raw, []byte("\n{}")...)); err == nil {
		t.Fatal("multiple inventory documents accepted")
	}
	inventory, err := ReadInventory(raw)
	if err != nil {
		t.Fatal(err)
	}
	inventory.RetryPolicyDefault = "retry-all"
	encoded, err := json.Marshal(inventory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReadInventory(encoded); err == nil {
		t.Fatal("unsafe default retry policy accepted")
	}
}
