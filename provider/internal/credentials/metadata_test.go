package credentials

import (
	"strings"
	"testing"
)

func snapshot(scope Scope, records ...Metadata) Snapshot {
	return Snapshot{Scope: scope, Records: records, Complete: true}
}

func TestCorrelationRequiresExactlyOneFreshScopedMetadataID(t *testing.T) {
	scope := Scope{Deploy, "happy-cloud"}
	before := snapshot(scope, Metadata{ID: "0", Name: "unrelated"})
	after := snapshot(scope, Metadata{ID: "0", Name: "unrelated"}, Metadata{ID: "1", Name: "new"})
	record, err := CorrelateCreated(before, after, "new")
	if err != nil || record.ID != "1" {
		t.Fatalf("fresh credential was not correlated: %v", err)
	}
	for _, test := range []struct {
		name          string
		before, after Snapshot
		target        string
	}{
		{"preexisting-name", after, after, "new"},
		{"incomplete-before", Snapshot{Scope: scope}, after, "new"},
		{"incomplete-after", before, Snapshot{Scope: scope}, "new"},
		{"changed-scope", before, snapshot(Scope{Deploy, "other"}, Metadata{ID: "1", Name: "new"}), "new"},
		{"no-match", before, before, "new"},
		{"concurrent-duplicate", before, snapshot(scope, Metadata{ID: "1", Name: "new"}, Metadata{ID: "2", Name: "new"}), "new"},
		{"renamed-old-ID", before, snapshot(scope, Metadata{ID: "0", Name: "new"}), "new"},
		{"duplicate-ID", before, snapshot(scope, Metadata{ID: "1", Name: "new"}, Metadata{ID: "1", Name: "other"}), "new"},
		{"invalid-ID", before, snapshot(scope, Metadata{ID: "sentinel-token", Name: "new"}), "new"},
		{"invalid-name", before, after, ""},
		{"invalid-scope", snapshot(Scope{Team, "bad"}), after, "new"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := CorrelateCreated(test.before, test.after, test.target); err == nil || strings.Contains(err.Error(), "sentinel-token") {
				t.Fatal("unverified metadata correlation succeeded or leaked")
			}
		})
	}
}

func TestLookupDoesNotInferGlobalAbsenceFromMemberVisibility(t *testing.T) {
	for _, scope := range []Scope{{Deploy, "cloud"}, {Preview, "1"}, {Personal, ""}, {Team, "1"}} {
		id := Identity{scope, "1"}
		record, found, err := Lookup(snapshot(scope, Metadata{ID: "1", Name: "owned"}), id)
		if err != nil || !found || record.Name != "owned" {
			t.Fatal("exact scoped metadata not found")
		}
		_, found, err = Lookup(snapshot(scope, Metadata{ID: "2", Name: "owned"}), id)
		if found || ((scope.Kind == Personal || scope.Kind == Team) != (err != nil)) {
			t.Fatal("member visibility treated as global absence")
		}
	}
	for _, test := range []struct {
		s  Snapshot
		id Identity
	}{
		{snapshot(Scope{Deploy, "cloud"}), Identity{Scope{Deploy, "cloud"}, "bad"}},
		{Snapshot{Scope: Scope{Deploy, "cloud"}}, Identity{Scope{Deploy, "cloud"}, "1"}},
		{snapshot(Scope{Deploy, "other"}), Identity{Scope{Deploy, "cloud"}, "1"}},
	} {
		if _, _, err := Lookup(test.s, test.id); err == nil {
			t.Fatal("lookup accepted unverified scope/identity/completeness")
		}
	}
}
