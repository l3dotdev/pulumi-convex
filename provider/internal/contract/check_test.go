package contract

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func copyArtifact(t *testing.T, source, target string) {
	t.Helper()
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGenerationChecksRejectStaleArtifactsWithoutFixingThem(t *testing.T) {
	t.Parallel()
	fixture := t.TempDir()
	source := filepath.Join("..", "..")
	for _, name := range []string{
		"go.mod", "go.sum",
		"api/oapi-codegen.yaml", "api/management-openapi.json", "api/management-openapi.normalized.json",
		"api/provenance.json", "api/operations.json", "api/contract-exceptions.json",
		"internal/api/client.gen.go",
	} {
		copyArtifact(t, filepath.Join(source, name), filepath.Join(fixture, name))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := CheckGenerated(ctx, fixture); err != nil {
		t.Fatal(err)
	}
	clientPath := filepath.Join(fixture, "internal", "api", "client.gen.go")
	staleClient := []byte("// deliberately stale generated fixture\n")
	if err := os.WriteFile(clientPath, staleClient, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckGenerated(ctx, fixture); err == nil || !strings.Contains(err.Error(), "HTTP client is stale") {
		t.Fatalf("stale client not detected: %v", err)
	}
	actual, err := os.ReadFile(clientPath)
	if err != nil || string(actual) != string(staleClient) {
		t.Fatalf("checker rewrote stale client: %v", err)
	}
	normalizedPath := filepath.Join(fixture, "api", "management-openapi.normalized.json")
	staleNormalized := []byte("{}\n")
	if err := os.WriteFile(normalizedPath, staleNormalized, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckGenerated(ctx, fixture); err == nil || !strings.Contains(err.Error(), "normalized API contract is stale") {
		t.Fatalf("stale normalization not detected: %v", err)
	}
	actual, err = os.ReadFile(normalizedPath)
	if err != nil || string(actual) != string(staleNormalized) {
		t.Fatalf("checker rewrote stale normalization: %v", err)
	}
}

func TestUnmappedOperationFailsPinnedContractCheck(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	raw := []byte(`{"openapi":"3.1.0","paths":{
		"/objects":{"get":{"operationId":"list objects","security":[{"PAT":[]}]}},
		"/unmapped":{"get":{"operationId":"unmapped operation","security":[{"PAT":[]}]}}
	}}`)
	if err := os.WriteFile(filepath.Join(directory, "management-openapi.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	writeJSON(t, filepath.Join(directory, "provenance.json"), Provenance{
		SourceURL: SourceURL, FetchedAt: time.Now(), SHA256: Checksum(raw), Bytes: len(raw),
	})
	writeJSON(t, filepath.Join(directory, "operations.json"), fixtureInventory())
	if _, err := Verify(directory); err == nil || !strings.Contains(err.Error(), "unmapped GET /unmapped") {
		t.Fatalf("unmapped operation check: %v", err)
	}
}
