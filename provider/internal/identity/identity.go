// Package identity implements non-secret, canonical Pulumi import identities.
package identity

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Kind string

const (
	CustomDomain               Kind = "domain"
	DefaultEnvironmentVariable Kind = "default-variable"
	DeployKey                  Kind = "deploy-key"
	PreviewDeployKey           Kind = "preview-key"
	TeamAccessToken            Kind = "team-token"
	CustomRole                 Kind = "custom-role"
)

const maximumIdentityBytes = 16384

var errIdentity = errors.New("invalid resource identity; use the documented v1 import grammar and non-secret metadata")

func ParseInteger(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 0 || strconv.FormatInt(id, 10) != value {
		return 0, errors.New("ID must be a canonical nonnegative decimal int64 string")
	}
	return id, nil
}

func FormatInteger(id int64) (string, error) {
	if id < 0 {
		return "", errors.New("API ID must be a nonnegative int64")
	}
	return strconv.FormatInt(id, 10), nil
}

// SafeTimestamp is the sole conversion to JavaScript's numeric timestamp range.
// IDs never use this conversion; they remain decimal strings in the public API.
func SafeTimestamp(milliseconds int64) (float64, error) {
	const maximum = int64(1<<53 - 1)
	if milliseconds < -maximum || milliseconds > maximum {
		return 0, errors.New("timestamp is outside JavaScript's exact integer range")
	}
	return float64(milliseconds), nil
}

// Encode accepts only the metadata tuple for the given resource kind. Credential
// components are metadata IDs, not names, bearer values, or deploy key secrets.
func Encode(kind Kind, components ...string) (string, error) {
	if !validComponents(kind, components) {
		return "", errIdentity
	}
	segments := []string{"v1", string(kind)}
	for _, component := range components {
		segments = append(segments, url.PathEscape(component))
	}
	value := strings.Join(segments, "/")
	if len(value) > maximumIdentityBytes {
		return "", errIdentity
	}
	return value, nil
}

func Decode(kind Kind, value string) ([]string, error) {
	if len(value) > maximumIdentityBytes {
		return nil, errIdentity
	}
	segments := strings.Split(value, "/")
	if len(segments) < 3 || segments[0] != "v1" || segments[1] != string(kind) {
		return nil, errIdentity
	}
	components := make([]string, len(segments)-2)
	for i, segment := range segments[2:] {
		component, err := url.PathUnescape(segment)
		if err != nil || url.PathEscape(component) != segment {
			return nil, errIdentity
		}
		components[i] = component
	}
	if !validComponents(kind, components) {
		return nil, errIdentity
	}
	return components, nil
}

func validComponents(kind Kind, components []string) bool {
	count := 2
	switch kind {
	case CustomDomain, DefaultEnvironmentVariable:
		count = 3
	case DeployKey, PreviewDeployKey, TeamAccessToken, CustomRole:
	default:
		return false
	}
	if len(components) != count {
		return false
	}
	for _, component := range components {
		if component == "" || len(component) > 4096 || !utf8.ValidString(component) ||
			strings.ContainsFunc(component, unicode.IsControl) {
			return false
		}
	}
	switch kind {
	case CustomDomain:
		return components[1] == "convexCloud" || components[1] == "convexSite"
	case DefaultEnvironmentVariable:
		if _, err := ParseInteger(components[0]); err != nil {
			return false
		}
		switch components[1] {
		case "dev", "prod", "preview", "custom":
			return true
		default:
			return false
		}
	case DeployKey:
		_, err := ParseInteger(components[1])
		return err == nil
	case PreviewDeployKey, TeamAccessToken, CustomRole:
		_, scopeErr := ParseInteger(components[0])
		_, metadataErr := ParseInteger(components[1])
		return scopeErr == nil && metadataErr == nil
	default:
		return false
	}
}
