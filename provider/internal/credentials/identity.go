// Package credentials implements shared ownership safeguards for independently
// managed credentials. It never mints, discovers, or revokes credentials itself.
package credentials

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/l3dev/pulumi-convex/provider/internal/identity"
)

type Kind string

const (
	Deploy   Kind = "deploy-key"
	Preview  Kind = "preview-key"
	Personal Kind = "personal-token"
	Team     Kind = "team-token"
)

type Scope struct {
	Kind Kind
	// Deployment name, project ID, or team ID. Personal is implicitly scoped
	// to the authenticated user and uses an empty Value.
	Value string
}

type Identity struct {
	Scope      Scope
	MetadataID string
}

func (s Scope) Validate() error {
	switch s.Kind {
	case Deploy:
		if s.Value == "" || len(s.Value) > 256 || s.Value == "." || s.Value == ".." ||
			strings.ContainsAny(s.Value, "/\\?#%|:") || url.PathEscape(s.Value) != s.Value {
			return errors.New("deploy-key scope must be an unescaped non-secret deployment name")
		}
	case Preview, Team:
		if _, err := identity.ParseInteger(s.Value); err != nil {
			return err
		}
	case Personal:
		if s.Value != "" {
			return errors.New("personal-token scope is the authenticated user, not a caller-supplied account selector")
		}
	default:
		return errors.New("unknown managed credential family")
	}
	return nil
}

func (id Identity) Validate() error {
	if err := id.Scope.Validate(); err != nil {
		return err
	}
	_, err := identity.ParseInteger(id.MetadataID)
	return err
}

func (id Identity) Encode() (string, error) {
	if err := id.Validate(); err != nil {
		return "", err
	}
	switch id.Scope.Kind {
	case Personal:
		return id.MetadataID, nil
	case Deploy:
		return identity.Encode(identity.DeployKey, id.Scope.Value, id.MetadataID)
	case Preview:
		return identity.Encode(identity.PreviewDeployKey, id.Scope.Value, id.MetadataID)
	case Team:
		return identity.Encode(identity.TeamAccessToken, id.Scope.Value, id.MetadataID)
	default:
		return "", errors.New("unknown managed credential family")
	}
}

func Decode(kind Kind, text string) (Identity, error) {
	codec := identity.Kind("")
	switch kind {
	case Personal:
		id := Identity{Scope: Scope{Kind: Personal}, MetadataID: text}
		return id, id.Validate()
	case Deploy:
		codec = identity.DeployKey
	case Preview:
		codec = identity.PreviewDeployKey
	case Team:
		codec = identity.TeamAccessToken
	default:
		return Identity{}, errors.New("unknown managed credential family")
	}
	parts, err := identity.Decode(codec, text)
	if err != nil {
		return Identity{}, err
	}
	id := Identity{Scope: Scope{Kind: kind, Value: parts[0]}, MetadataID: parts[1]}
	return id, id.Validate()
}

func ValidateName(name string) error {
	if name == "" || len(name) > 4096 || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return errors.New("credential name must be nonempty UTF-8 metadata without control characters and at most 4096 bytes")
	}
	return nil
}

// GeneratedName accepts only a public logical resource name, never a token,
// secret, or secret-derived fingerprint. Call once during an actual create;
// preserve the observed name in state rather than regenerating it on refresh.
func GeneratedName(logicalName string) (string, error) {
	return generatedName(logicalName, rand.Reader)
}

func generatedName(logicalName string, entropy io.Reader) (string, error) {
	var prefix strings.Builder
	for _, char := range strings.ToLower(logicalName) {
		if prefix.Len() >= 32 {
			break
		}
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '-' {
			prefix.WriteRune(char)
		} else {
			prefix.WriteByte('-')
		}
	}
	name := strings.Trim(prefix.String(), "-")
	if name == "" {
		name = "credential"
	}
	nonce := make([]byte, 12)
	if _, err := io.ReadFull(entropy, nonce); err != nil {
		return "", errors.New("cannot allocate a unique credential name")
	}
	return "pulumi-" + name + "-" + hex.EncodeToString(nonce), nil
}
