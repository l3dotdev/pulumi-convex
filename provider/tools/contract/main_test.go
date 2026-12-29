package main

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/l3dev/pulumi-convex/provider/internal/contract"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func copiedContract(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"management-openapi.json", "provenance.json", "operations.json", "contract-exceptions.json"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "api", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestContractCommandReadOnlyConflictsAndLocalNormalization(t *testing.T) {
	for _, refresh := range []bool{false, true} {
		if err := run("absent", refresh, !refresh, true); err == nil {
			t.Fatal("read-only checker permitted a writing flag")
		}
	}
	if err := run(t.TempDir(), false, false, false); err == nil {
		t.Fatal("missing contract accepted")
	}
	directory := copiedContract(t)
	if err := run(directory, false, true, false); err != nil {
		t.Fatal(err)
	}
	if err := contract.CheckNormalized(directory); err != nil {
		t.Fatal(err)
	}
}

func TestContractRefreshUsesOnlyMockedTransportAndPreservesExactBytes(t *testing.T) {
	prior := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = prior })
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "management-openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	body, status, networkError := string(raw), http.StatusOK, false
	requests := 0
	http.DefaultClient = &http.Client{Transport: fixtureTransport(func(request *http.Request) (*http.Response, error) {
		requests++
		if request.URL.String() != contract.SourceURL || request.Method != http.MethodGet || request.Context().Err() != nil {
			t.Error("refresh constructed unexpected request")
		}
		if networkError {
			return nil, errors.New("fixture transport failure")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	directory := copiedContract(t)
	if err := run(directory, true, false, false); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(filepath.Join(directory, "management-openapi.json"))
	if err != nil || string(actual) != string(raw) {
		t.Fatal("refresh reserialized pinned bytes")
	}
	for _, test := range []struct {
		body    string
		status  int
		network bool
	}{
		{string(raw), http.StatusForbidden, false},
		{"invalid", http.StatusOK, false},
		{strings.Repeat("x", (4<<20)+1), http.StatusOK, false},
		{string(raw), http.StatusOK, true},
		{`{"paths":{}}`, http.StatusOK, false},
	} {
		body, status, networkError = test.body, test.status, test.network
		if err := fetch(directory); err == nil {
			t.Fatal("invalid refresh result accepted")
		}
		after, err := os.ReadFile(filepath.Join(directory, "management-openapi.json"))
		if err != nil || string(after) != string(raw) {
			t.Fatal("failed refresh altered snapshot")
		}
	}
	if requests != 6 {
		t.Fatal("refresh unexpectedly retried")
	}
	body, status, networkError = string(raw), http.StatusOK, false
	if err := fetch(t.TempDir()); err == nil {
		t.Fatal("refresh without reviewed mappings accepted")
	}
	badInventory := copiedContract(t)
	if err := os.WriteFile(filepath.Join(badInventory, "operations.json"), []byte("invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fetch(badInventory); err == nil {
		t.Fatal("refresh with invalid mappings accepted")
	}
}
