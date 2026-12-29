package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type Exceptions struct {
	SchemaVersion    int               `json:"schemaVersion"`
	ParameterSchemas map[string]string `json:"parameterSchemas"`
}

type parameterOccurrence struct {
	location  string
	name      string
	parameter map[string]any
}

// Normalize only adds reviewed schema fields to a freshly decoded copy.
// Using json.Number prevents JSON integer precision loss.
func Normalize(raw, corrections []byte) ([]byte, error) {
	if _, err := Operations(raw); err != nil {
		return nil, err
	}
	var exceptions Exceptions
	decoder := json.NewDecoder(bytes.NewReader(corrections))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&exceptions); err != nil {
		return nil, fmt.Errorf("decode exceptions: %w", err)
	}
	if exceptions.SchemaVersion != 1 {
		return nil, errors.New("unreviewed contract-exception schema version")
	}
	for key, rule := range exceptions.ParameterSchemas {
		if rule != "consistent-path-occurrences" {
			return nil, fmt.Errorf("unreviewed correction rule %q for %s", rule, key)
		}
	}

	var document map[string]any
	decoder = json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&document); err != nil {
		return nil, err
	}
	occurrences, err := parameters(document)
	if err != nil {
		return nil, err
	}
	proofs := make(map[string][]map[string]any)
	for _, occurrence := range occurrences {
		if schema, ok := occurrence.parameter["schema"].(map[string]any); ok {
			proofs[occurrence.name] = append(proofs[occurrence.name], schema)
		}
	}
	used := make(map[string]bool)
	for _, occurrence := range occurrences {
		key := occurrence.location + "#" + occurrence.name
		_, hasSchema := occurrence.parameter["schema"]
		_, hasContent := occurrence.parameter["content"]
		if hasSchema || hasContent {
			continue
		}
		if exceptions.ParameterSchemas[key] == "" {
			return nil, fmt.Errorf("unreviewed missing parameter schema: %s", key)
		}
		evidence := proofs[occurrence.name]
		if len(evidence) == 0 {
			return nil, fmt.Errorf("no typed evidence for %s", key)
		}
		expected, err := json.Marshal(evidence[0])
		if err != nil {
			return nil, err
		}
		for _, candidate := range evidence[1:] {
			encoded, err := json.Marshal(candidate)
			if err != nil {
				return nil, err
			}
			if !bytes.Equal(encoded, expected) {
				return nil, fmt.Errorf("conflicting typed evidence for %s", key)
			}
		}
		occurrence.parameter["schema"] = evidence[0]
		used[key] = true
	}
	var stale []string
	for key := range exceptions.ParameterSchemas {
		if !used[key] {
			stale = append(stale, key)
		}
	}
	if len(stale) > 0 {
		slices.Sort(stale)
		return nil, fmt.Errorf("stale contract corrections: %s", strings.Join(stale, ", "))
	}
	output, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(output, '\n'), nil
}

func parameters(document map[string]any) ([]parameterOccurrence, error) {
	paths, ok := document["paths"].(map[string]any)
	if !ok {
		return nil, errors.New("invalid paths object")
	}
	var result []parameterOccurrence
	for path, value := range paths {
		item, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid path item %s", path)
		}
		for method, value := range item {
			location := strings.ToUpper(method) + " " + path
			var list any
			if method == "parameters" {
				list = value
				location = "PATH " + path
			} else if slices.Contains([]string{"get", "post", "put", "patch", "delete", "head", "options", "trace"}, method) {
				operation, ok := value.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("invalid operation %s", location)
				}
				list = operation["parameters"]
			} else {
				continue
			}
			if list == nil {
				continue
			}
			array, ok := list.([]any)
			if !ok {
				return nil, fmt.Errorf("invalid parameter list at %s", location)
			}
			for _, value := range array {
				parameter, ok := value.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("invalid parameter at %s", location)
				}
				if _, reference := parameter["$ref"]; reference {
					continue
				}
				if parameter["in"] != "path" {
					if _, hasSchema := parameter["schema"]; !hasSchema && parameter["content"] == nil {
						return nil, fmt.Errorf("unreviewed non-path parameter shape at %s", location)
					}
					continue
				}
				name, ok := parameter["name"].(string)
				if !ok || name == "" {
					return nil, fmt.Errorf("unnamed path parameter at %s", location)
				}
				result = append(result, parameterOccurrence{location, name, parameter})
			}
		}
	}
	slices.SortFunc(result, func(a, b parameterOccurrence) int {
		return strings.Compare(a.location+"#"+a.name, b.location+"#"+b.name)
	})
	return result, nil
}
