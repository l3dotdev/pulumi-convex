package credentials

import (
	"errors"

	"github.com/l3dev/pulumi-convex/provider/internal/identity"
)

type Metadata struct {
	ID             string
	Name           string
	CreationTime   int64
	ExpiresAt      *int64
	CreatorID      *string
	Managed        bool
	AllowedActions []string
	LastUsedTime   *int64
	SsoTeamID      *string
}

type Snapshot struct {
	Scope   Scope
	Records []Metadata
	// Complete means all declared pages and visibility filters were handled.
	// Preview-key callers must include managed keys to establish this fact.
	Complete bool
}

func (s Snapshot) validate() error {
	if err := s.Scope.Validate(); err != nil {
		return err
	}
	if !s.Complete {
		return errors.New("credential metadata listing is incomplete; ownership or absence cannot be established")
	}
	seen := map[string]bool{}
	for _, record := range s.Records {
		if _, err := identity.ParseInteger(record.ID); err != nil {
			return err
		}
		if seen[record.ID] {
			return errors.New("duplicate credential metadata identity; refusing ambiguous ownership")
		}
		seen[record.ID] = true
	}
	return nil
}

func (s Snapshot) validateTarget(id Identity) error {
	if err := id.Validate(); err != nil {
		return err
	}
	if err := s.validate(); err != nil {
		return err
	}
	if s.Scope != id.Scope {
		return errors.New("credential metadata scope does not match its recorded identity")
	}
	return nil
}

func memberScoped(kind Kind) bool {
	return kind == Personal || kind == Team
}

func findRecord(s Snapshot, id string) (Metadata, bool) {
	for _, record := range s.Records {
		if record.ID == id {
			return record, true
		}
	}
	return Metadata{}, false
}

// Lookup never turns an invisible member-scoped identity into global absence.
// The resource must retain old state and report the access/visibility problem.
func Lookup(s Snapshot, id Identity) (Metadata, bool, error) {
	if err := s.validateTarget(id); err != nil {
		return Metadata{}, false, err
	}
	record, found := findRecord(s, id.MetadataID)
	if !found && memberScoped(s.Scope.Kind) {
		return Metadata{}, false, errors.New("credential is not visible in the current member's listing; global absence cannot be established")
	}
	return record, found, nil
}

func EnsureNameAvailable(s Snapshot, name string) error {
	if err := s.validate(); err != nil {
		return err
	}
	if err := ValidateName(name); err != nil {
		return err
	}
	for _, record := range s.Records {
		if record.Name == name {
			return errors.New("credential name is already in use in the visible scope; choose a unique name or import verified metadata")
		}
	}
	return nil
}

// CorrelateCreated binds a successful create response to exactly one fresh
// metadata ID. It does not infer ownership from a name that already existed, a
// changed scope, a partial page, or an ambiguous concurrent name collision.
func CorrelateCreated(before, after Snapshot, name string) (Metadata, error) {
	if err := EnsureNameAvailable(before, name); err != nil {
		return Metadata{}, err
	}
	if err := after.validate(); err != nil {
		return Metadata{}, err
	}
	if before.Scope != after.Scope {
		return Metadata{}, errors.New("credential creation metadata changed scope; inspect the uncertain outcome before retrying")
	}
	var result Metadata
	matches := 0
	for _, record := range after.Records {
		if record.Name == name {
			result = record
			matches++
		}
	}
	if matches != 1 {
		return Metadata{}, errors.New("created credential cannot be uniquely correlated to metadata; inspect the uncertain outcome before retrying")
	}
	if _, existed := findRecord(before, result.ID); existed {
		return Metadata{}, errors.New("credential creation resolved to pre-existing metadata; independent ownership is unverified")
	}
	return result, nil
}
