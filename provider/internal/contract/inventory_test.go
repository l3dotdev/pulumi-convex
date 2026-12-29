package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const fixture = `{"openapi":"3.1.0","paths":{"/objects":{"get":{"operationId":"list objects","security":[{"PAT":[]}]}}}}`

func fixtureInventory() Inventory {
	return Inventory{
		SchemaVersion: 1, CredentialRequirementsSource: "pinned-operation-security",
		ImplementationDefault: "pending", ContractVerificationDefault: "pending",
		LiveVerificationDefault: "not-run",
		RetryPolicyDefault:      "never",
		Bindings: map[string]Binding{
			"GET /objects": {Kind: "query", Surfaces: []string{"listObjects"}},
		},
	}
}

func TestOperationsAndMatching(t *testing.T) {
	t.Parallel()
	operations, err := Operations([]byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	if err := Match(operations, fixtureInventory()); err != nil {
		t.Fatal(err)
	}
	if _, ok := operations["GET /objects"].Security[0]["PAT"]; !ok {
		t.Fatal("lost declared credential requirements")
	}
	delete(operations, "GET /objects")
	if err := Match(operations, fixtureInventory()); err == nil || !strings.Contains(err.Error(), "not in pinned API") {
		t.Fatalf("missing API operation not reported: %v", err)
	}
}

func TestMissingMappingAndRestrictions(t *testing.T) {
	t.Parallel()
	operations, err := Operations([]byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	inventory := fixtureInventory()
	delete(inventory.Bindings, "GET /objects")
	if err := Match(operations, inventory); err == nil || !strings.Contains(err.Error(), "unmapped") {
		t.Fatalf("missing mapping not reported: %v", err)
	}
	inventory = fixtureInventory()
	operations["GET /objects"] = Operation{ID: "restricted"}
	if err := Match(operations, inventory); err == nil {
		t.Fatal("unexplained missing security accepted")
	}
}

func TestMutationRetryPolicyRejected(t *testing.T) {
	t.Parallel()
	inventory := fixtureInventory()
	inventory.Bindings["POST /objects"] = Binding{Kind: "resource", Surfaces: []string{"Object.create"}, RetryPolicy: "safe-read"}
	operations := map[string]Operation{
		"GET /objects":  {ID: "read", Security: []map[string][]string{{"PAT": {}}}},
		"POST /objects": {ID: "create", Security: []map[string][]string{{"PAT": {}}}},
	}
	if err := Match(operations, inventory); err == nil || !strings.Contains(err.Error(), "unreviewed retry policy") {
		t.Fatalf("mutation retry policy accepted: %v", err)
	}
}

func TestRejectInvalidContracts(t *testing.T) {
	t.Parallel()
	for _, data := range []string{
		`{`, `{}`, `{"openapi":"3.2.0","paths":{"/x":{"get":{}}}}`,
		`{"openapi":"3.1.0","paths":{"/x":{"get":{}}}}`,
		`{"openapi":"3.1.0","paths":{"/x":{"parameters":[]}}}`,
	} {
		if _, err := Operations([]byte(data)); err == nil {
			t.Errorf("accepted invalid/unreviewed contract: %s", data)
		}
	}
}

func TestVerifyProvenance(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	raw := []byte(fixture)
	writeJSON(t, filepath.Join(directory, "operations.json"), fixtureInventory())
	writeJSON(t, filepath.Join(directory, "provenance.json"), Provenance{
		SourceURL: SourceURL, FetchedAt: time.Now().UTC(), SHA256: Checksum(raw), Bytes: len(raw),
	})
	path := filepath.Join(directory, "management-openapi.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if count, err := Verify(directory); err != nil || count != 1 {
		t.Fatalf("count=%d error=%v", count, err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(directory); err == nil {
		t.Fatal("modified raw bytes passed provenance check")
	}
}

func TestPinnedContract(t *testing.T) {
	t.Parallel()
	if count, err := Verify(filepath.Join("..", "..", "api")); err != nil || count == 0 {
		t.Fatalf("pinned API accounting: count=%d error=%v", count, err)
	}
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
