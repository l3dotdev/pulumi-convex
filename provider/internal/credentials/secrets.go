package credentials

import (
	"crypto/subtle"
	"errors"
	"strings"
	"unicode"
)

// Secret retains a one-time value only for the exact verified identity to which
// its creation was correlated. The zero value is a metadata-only import.
type Secret struct {
	identity Identity
	value    string
}

func (Secret) String() string   { return "<redacted credential secret>" }
func (Secret) GoString() string { return "<redacted credential secret>" }

func BindSecret(id Identity, value string) (Secret, error) {
	if err := id.Validate(); err != nil {
		return Secret{}, err
	}
	if value == "" || strings.ContainsFunc(value, func(char rune) bool { return unicode.IsSpace(char) || unicode.IsControl(char) }) {
		return Secret{}, errors.New("credential creation returned no usable secret; inspect remote state before retrying")
	}
	return Secret{identity: id, value: value}, nil
}

// For returns unavailable for another identity; it never fabricates a usable
// placeholder or silently transfers an old credential to another scope.
func (s Secret) For(id Identity) (string, bool) {
	if s.value == "" || s.identity != id {
		return "", false
	}
	return s.value, true
}

type Active struct {
	Secret string
	// Set only from verified API metadata, not an unverified token payload.
	VerifiedIdentity *Identity
}

func (Active) String() string   { return "<redacted active provider credential>" }
func (Active) GoString() string { return "<redacted active provider credential>" }

func routedToken(value string) string {
	prefix, token, hasPrefix := strings.Cut(value, "|")
	if !hasPrefix || token == "" || strings.Contains(token, "|") {
		return value
	}
	parts := strings.Split(prefix, ":")
	if len(parts) != 2 && len(parts) != 3 {
		return value
	}
	switch parts[0] {
	case "dev", "prod", "custom":
		if len(parts) != 2 {
			return value
		}
	case "preview", "project":
	default:
		return value
	}
	for _, part := range parts[1:] {
		if part == "" || strings.ContainsFunc(part, func(char rune) bool { return unicode.IsSpace(char) || unicode.IsControl(char) }) {
			return value
		}
	}
	return token
}

func equalSecret(a, b string) bool {
	return a != "" && b != "" && subtle.ConstantTimeCompare([]byte(routedToken(a)), []byte(routedToken(b))) == 1
}

func guardActive(id Identity, secret Secret, active Active) error {
	if active.Secret == "" {
		return errors.New("active provider credential must be resolved before credential deletion")
	}
	if active.VerifiedIdentity != nil {
		if err := active.VerifiedIdentity.Validate(); err != nil {
			return err
		}
		if *active.VerifiedIdentity == id {
			return errors.New("refusing to revoke the active provider credential; use an independently managed bootstrap credential")
		}
	}
	if value, known := secret.For(id); known && equalSecret(value, active.Secret) {
		return errors.New("refusing to revoke the active provider credential or its routing alias; use an independent bootstrap credential")
	}
	return nil
}

type Selector struct {
	value    string
	BySecret bool
}

func (Selector) String() string   { return "<redacted credential deletion selector>" }
func (Selector) GoString() string { return "<redacted credential deletion selector>" }
func (s Selector) Value() string  { return s.value }

// DeletionSelector never blindly submits a listed ID as a delete selector.
// Known bound secrets are precise even when duplicate names exist. Without a
// secret, the exact ID must resolve to one unambiguous current visible name.
// A held, previously correlated secret can target an invisible member-scoped
// credential without pretending it was globally absent or guessing a name.
func DeletionSelector(s Snapshot, id Identity, prior Secret, active Active) (Selector, bool, error) {
	if err := s.validateTarget(id); err != nil {
		return Selector{}, false, err
	}
	if err := guardActive(id, prior, active); err != nil {
		return Selector{}, false, err
	}
	record, found := findRecord(s, id.MetadataID)
	value, knownSecret := prior.For(id)
	if !found {
		if !memberScoped(s.Scope.Kind) {
			return Selector{}, true, nil
		}
		if knownSecret {
			return Selector{value: value, BySecret: true}, false, nil
		}
		return Selector{}, false, errors.New("credential is invisible to the current member; refusing to infer absence or delete a same-named visible credential")
	}
	if knownSecret {
		return Selector{value: value, BySecret: true}, false, nil
	}
	if err := ValidateName(record.Name); err != nil {
		return Selector{}, false, errors.New("metadata-only credential has no usable name selector; deletion requires explicit remediation")
	}
	matches := 0
	for _, candidate := range s.Records {
		if candidate.Name == record.Name {
			matches++
		}
	}
	if matches != 1 {
		return Selector{}, false, errors.New("credential name is ambiguous; refusing to revoke another credential")
	}
	// A selector name is metadata, but must not itself target the configured
	// bootstrap token if a caller supplied that token as a misleading name.
	if equalSecret(record.Name, active.Secret) {
		return Selector{}, false, errors.New("credential name resolves to the active provider authentication material; refusing deletion")
	}
	return Selector{value: record.Name}, false, nil
}
