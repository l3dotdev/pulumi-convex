package management

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"

	contractdata "github.com/l3dev/pulumi-convex/provider/api"
)

type wireSchema struct {
	Ref        string                `json:"$ref"`
	Required   []string              `json:"required"`
	Properties map[string]wireSchema `json:"properties"`
	Type       json.RawMessage       `json:"type"`
	AnyOf      []wireSchema          `json:"anyOf"`
	OneOf      []wireSchema          `json:"oneOf"`
	Items      *wireSchema           `json:"items"`
	Enum       []json.RawMessage     `json:"enum"`
}

type successContract struct {
	JSON   bool
	Schema wireSchema
}

type operationContract struct {
	Name    string
	Method  string
	Path    string
	Success map[int]successContract
	Retry   string
}

type wireDocument struct {
	Paths map[string]map[string]struct {
		ID        string `json:"operationId"`
		Responses map[string]struct {
			Content map[string]struct {
				Schema wireSchema `json:"schema"`
			} `json:"content"`
		} `json:"responses"`
	} `json:"paths"`
	Components struct {
		Schemas map[string]wireSchema `json:"schemas"`
	} `json:"components"`
}

type wireCatalog struct {
	operations map[string]operationContract
	schemas    map[string]wireSchema
}

var pinnedCatalog = sync.OnceValues(func() (wireCatalog, error) {
	var document wireDocument
	if err := json.Unmarshal([]byte(contractdata.Snapshot()), &document); err != nil {
		return wireCatalog{}, errors.New("cannot load pinned wire contract")
	}
	catalog := wireCatalog{
		operations: make(map[string]operationContract),
		schemas:    document.Components.Schemas,
	}
	var inventory struct {
		Default  string `json:"retryPolicyDefault"`
		Bindings map[string]struct {
			Retry string `json:"retryPolicy"`
		} `json:"bindings"`
	}
	if err := json.Unmarshal([]byte(contractdata.Inventory()), &inventory); err != nil || inventory.Default != "never" {
		return wireCatalog{}, errors.New("cannot load pinned retry policy")
	}
	for path, item := range document.Paths {
		for method, operation := range item {
			if operation.ID == "" {
				continue
			}
			contract := operationContract{Name: operation.ID, Method: strings.ToUpper(method), Path: path, Success: make(map[int]successContract)}
			binding, exists := inventory.Bindings[contract.Method+" "+path]
			if !exists {
				return wireCatalog{}, errors.New("operation has no reviewed retry policy")
			}
			contract.Retry = binding.Retry
			if contract.Retry == "" {
				contract.Retry = inventory.Default
			}
			if contract.Retry != "never" && (contract.Retry != "safe-read" || contract.Method != "GET") {
				return wireCatalog{}, errors.New("unreviewed mutation retry policy")
			}
			for status, response := range operation.Responses {
				code, err := strconv.Atoi(status)
				if err != nil || code < 200 || code >= 300 {
					continue
				}
				body, isJSON := response.Content["application/json"]
				contract.Success[code] = successContract{JSON: isJSON, Schema: body.Schema}
			}
			catalog.operations[contract.Method+" "+path] = contract
		}
	}
	return catalog, nil
})

func lookupOperation(key string) (operationContract, error) {
	catalog, err := pinnedCatalog()
	if err != nil {
		return operationContract{}, err
	}
	operation, ok := catalog.operations[key]
	if !ok {
		// Never echo a possibly user-derived URL, query, or key in a diagnostic.
		return operationContract{}, errors.New("operation is not in the pinned Management API")
	}
	return operation, nil
}

// validBody checks declared required fields in addition to typed
// decoding. Domain adapters still own semantic validation and union selection.
func validBody(data []byte, schema wireSchema) bool {
	catalog, err := pinnedCatalog()
	if err != nil {
		return false
	}
	return requiredShape(data, schema, catalog.schemas, 0)
}

func requiredShape(data []byte, schema wireSchema, schemas map[string]wireSchema, depth int) bool {
	if depth > 64 {
		return false
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return allowsNull(schema, schemas, 0)
	}
	for schema.Ref != "" {
		depth++
		if depth > 64 || !strings.HasPrefix(schema.Ref, "#/components/schemas/") {
			return false
		}
		var ok bool
		schema, ok = schemas[strings.TrimPrefix(schema.Ref, "#/components/schemas/")]
		if !ok {
			return false
		}
	}
	if !schemaTypeMatches(data, schema.Type) {
		return false
	}
	if len(schema.Enum) != 0 {
		canonical := func(value []byte) string {
			var decoded any
			decoder := json.NewDecoder(bytes.NewReader(value))
			decoder.UseNumber()
			if decoder.Decode(&decoded) != nil {
				return ""
			}
			encoded, err := json.Marshal(decoded)
			if err != nil {
				return ""
			}
			return string(encoded)
		}
		value := canonical(data)
		matched := false
		for _, candidate := range schema.Enum {
			matched = matched || value == canonical(candidate)
		}
		if !matched {
			return false
		}
	}
	if len(schema.OneOf) != 0 {
		matches := 0
		for _, branch := range schema.OneOf {
			if requiredShape(data, branch, schemas, depth+1) {
				matches++
			}
		}
		if matches != 1 {
			return false
		}
	}
	if len(schema.AnyOf) != 0 {
		matches := false
		for _, branch := range schema.AnyOf {
			matches = matches || requiredShape(data, branch, schemas, depth+1)
		}
		if !matches {
			return false
		}
	}
	if len(schema.Required) != 0 || len(schema.Properties) != 0 {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(data, &object); err != nil || object == nil {
			return false
		}
		for _, name := range schema.Required {
			if _, exists := object[name]; !exists {
				return false
			}
		}
		for name, child := range schema.Properties {
			if value, exists := object[name]; exists && !requiredShape(value, child, schemas, depth+1) {
				return false
			}
		}
	}
	if schema.Items != nil {
		var items []json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return false
		}
		for _, item := range items {
			if !requiredShape(item, *schema.Items, schemas, depth+1) {
				return false
			}
		}
	}
	return true
}

func schemaTypeMatches(data, declaration []byte) bool {
	if len(declaration) == 0 {
		return true
	}
	var single string
	var types []string
	if json.Unmarshal(declaration, &single) == nil {
		types = []string{single}
	} else if json.Unmarshal(declaration, &types) != nil {
		return false
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return false
	}
	for _, name := range types {
		switch name {
		case "object":
			if data[0] == '{' {
				return true
			}
		case "array":
			if data[0] == '[' {
				return true
			}
		case "string":
			if data[0] == '"' {
				return true
			}
		case "boolean":
			if string(data) == "true" || string(data) == "false" {
				return true
			}
		case "null":
			if string(data) == "null" {
				return true
			}
		case "integer":
			if _, err := strconv.ParseInt(string(data), 10, 64); err == nil {
				return true
			}
		case "number":
			if (data[0] == '-' || data[0] >= '0' && data[0] <= '9') && json.Valid(data) {
				return true
			}
		}
	}
	return false
}

func allowsNull(schema wireSchema, schemas map[string]wireSchema, depth int) bool {
	if depth > 64 {
		return false
	}
	if schema.Ref != "" {
		if !strings.HasPrefix(schema.Ref, "#/components/schemas/") {
			return false
		}
		referenced, exists := schemas[strings.TrimPrefix(schema.Ref, "#/components/schemas/")]
		return exists && allowsNull(referenced, schemas, depth+1)
	}
	if !schemaTypeMatches([]byte("null"), schema.Type) {
		return false
	}
	if len(schema.Enum) != 0 {
		present := false
		for _, value := range schema.Enum {
			present = present || string(bytes.TrimSpace(value)) == "null"
		}
		if !present {
			return false
		}
	}
	if len(schema.OneOf) != 0 {
		matches := 0
		for _, branch := range schema.OneOf {
			if allowsNull(branch, schemas, depth+1) {
				matches++
			}
		}
		if matches != 1 {
			return false
		}
	}
	if len(schema.AnyOf) != 0 {
		matched := false
		for _, branch := range schema.AnyOf {
			matched = matched || allowsNull(branch, schemas, depth+1)
		}
		if !matched {
			return false
		}
	}
	return true
}
