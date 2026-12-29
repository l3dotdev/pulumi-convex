// Package contract checks the pinned API and the reviewed public operation map.
package contract

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const SourceURL = "https://api.convex.dev/v1/openapi.json"

type Operation struct {
	ID       string                `json:"operationId"`
	Security []map[string][]string `json:"security"`
}

type Document struct {
	OpenAPI  string                                `json:"openapi"`
	Paths    map[string]map[string]json.RawMessage `json:"paths"`
	Security []map[string][]string                 `json:"security"`
}

type Provenance struct {
	SourceURL string    `json:"sourceUrl"`
	FetchedAt time.Time `json:"fetchedAt"`
	SHA256    string    `json:"sha256"`
	Bytes     int       `json:"bytes"`
}

type Binding struct {
	RetryPolicy          string   `json:"retryPolicy,omitempty"`
	Kind                 string   `json:"kind"`
	Surfaces             []string `json:"surfaces"`
	Restrictions         []string `json:"restrictions,omitempty"`
	Implementation       string   `json:"implementation,omitempty"`
	ContractVerification string   `json:"contractVerification,omitempty"`
	LiveVerification     string   `json:"liveVerification,omitempty"`
	ContractTests        []string `json:"contractTests,omitempty"`
}

type Inventory struct {
	RetryPolicyDefault           string             `json:"retryPolicyDefault"`
	SchemaVersion                int                `json:"schemaVersion"`
	CredentialRequirementsSource string             `json:"credentialRequirementsSource"`
	ImplementationDefault        string             `json:"implementationDefault"`
	ContractVerificationDefault  string             `json:"contractVerificationDefault"`
	LiveVerificationDefault      string             `json:"liveVerificationDefault"`
	Bindings                     map[string]Binding `json:"bindings"`
}

func Checksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Operations keys every operation by method and path, not by an assumed count.
// A missing operation-level security field inherits the root security value.
func Operations(data []byte) (map[string]Operation, error) {
	var document Document
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("decode OpenAPI: %w", err)
	}
	if document.OpenAPI != "3.1.0" && document.OpenAPI != "3.0.3" {
		return nil, fmt.Errorf("unreviewed OpenAPI version %q", document.OpenAPI)
	}
	if len(document.Paths) == 0 {
		return nil, errors.New("OpenAPI contains no paths")
	}
	operations := make(map[string]Operation)
	for path, item := range document.Paths {
		for method, value := range item {
			if !slices.Contains([]string{"get", "post", "put", "patch", "delete", "options", "head", "trace"}, method) {
				continue
			}
			var operation Operation
			if err := json.Unmarshal(value, &operation); err != nil {
				return nil, fmt.Errorf("%s %s: %w", method, path, err)
			}
			if operation.ID == "" {
				return nil, fmt.Errorf("%s %s has no operationId", method, path)
			}
			if operation.Security == nil {
				operation.Security = document.Security
			}
			operations[strings.ToUpper(method)+" "+path] = operation
		}
	}
	if len(operations) == 0 {
		return nil, errors.New("OpenAPI contains no recognized operations")
	}
	return operations, nil
}

func ReadInventory(data []byte) (Inventory, error) {
	var inventory Inventory
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&inventory); err != nil {
		return inventory, fmt.Errorf("decode inventory: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return inventory, errors.New("inventory must contain one JSON document")
	}
	if inventory.SchemaVersion != 1 ||
		inventory.CredentialRequirementsSource != "pinned-operation-security" ||
		inventory.ImplementationDefault != "pending" ||
		inventory.ContractVerificationDefault != "pending" ||
		inventory.LiveVerificationDefault != "not-run" {
		return inventory, errors.New("unreviewed inventory schema or verification defaults")
	}
	if inventory.RetryPolicyDefault != "never" {
		return inventory, errors.New("unreviewed retry default")
	}
	return inventory, nil
}

// Match checks accounting only. Pending entries are not implementation evidence.
func Match(operations map[string]Operation, inventory Inventory) error {
	var issues []string
	for key := range operations {
		binding, ok := inventory.Bindings[key]
		if !ok {
			issues = append(issues, "unmapped "+key)
			continue
		}
		if !slices.Contains([]string{"query", "resource", "operation"}, binding.Kind) ||
			len(binding.Surfaces) == 0 {
			issues = append(issues, "invalid public mapping "+key)
		}
		policy := binding.RetryPolicy
		if policy == "" {
			policy = inventory.RetryPolicyDefault
		}
		if policy != "never" && (policy != "safe-read" || !strings.HasPrefix(key, "GET ")) {
			issues = append(issues, "unreviewed retry policy "+key)
		}
		for _, surface := range binding.Surfaces {
			if strings.TrimSpace(surface) == "" {
				issues = append(issues, "empty public surface "+key)
			}
		}
		// Credentials are taken from this operation in the pinned API, not a
		// duplicated list that can drift from the upstream security contract.
		if len(operations[key].Security) == 0 && len(binding.Restrictions) == 0 {
			issues = append(issues, "unexplained credential restriction "+key)
		}
	}
	for key := range inventory.Bindings {
		if _, ok := operations[key]; !ok {
			issues = append(issues, "not in pinned API "+key)
		}
	}
	if len(issues) > 0 {
		slices.Sort(issues)
		return errors.New(strings.Join(issues, "\n"))
	}
	return nil
}

func Verify(directory string) (int, error) {
	raw, err := os.ReadFile(filepath.Join(directory, "management-openapi.json"))
	if err != nil {
		return 0, err
	}
	metadata, err := os.ReadFile(filepath.Join(directory, "provenance.json"))
	if err != nil {
		return 0, err
	}
	var provenance Provenance
	if err := json.Unmarshal(metadata, &provenance); err != nil {
		return 0, fmt.Errorf("decode provenance: %w", err)
	}
	if provenance.SourceURL != SourceURL || provenance.FetchedAt.IsZero() ||
		provenance.Bytes != len(raw) || provenance.SHA256 != Checksum(raw) {
		return 0, errors.New("pinned contract does not match its provenance")
	}
	operations, err := Operations(raw)
	if err != nil {
		return 0, err
	}
	mapping, err := os.ReadFile(filepath.Join(directory, "operations.json"))
	if err != nil {
		return 0, err
	}
	inventory, err := ReadInventory(mapping)
	if err != nil {
		return 0, err
	}
	if err := Match(operations, inventory); err != nil {
		return 0, err
	}
	return len(operations), nil
}
