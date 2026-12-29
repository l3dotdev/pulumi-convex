package credentials

import (
	"fmt"
	"strings"
	"testing"
)

func mustSecret(t *testing.T, id Identity, value string) Secret {
	t.Helper()
	secret, err := BindSecret(id, value)
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

func TestPriorSecretRetentionAndMetadataOnlyImport(t *testing.T) {
	id := Identity{Scope{Deploy, "cloud"}, "1"}
	prior := mustSecret(t, id, "prod:cloud|sentinel-owned")
	for range 3 {
		record, found, err := Lookup(snapshot(id.Scope, Metadata{ID: "1", Name: "metadata-only"}), id)
		if err != nil || !found || record.ID != "1" {
			t.Fatal("refresh metadata missing")
		}
		value, known := prior.For(id)
		if !known || value != "prod:cloud|sentinel-owned" {
			t.Fatal("refresh did not retain the bound one-time secret")
		}
	}
	for _, other := range []Identity{{Scope{Deploy, "other"}, "1"}, {Scope{Deploy, "cloud"}, "2"}, {Scope{Preview, "1"}, "1"}} {
		if value, known := prior.For(other); known || value != "" {
			t.Fatal("prior secret was transferred to another identity")
		}
	}
	if value, known := (Secret{}).For(id); known || value != "" {
		t.Fatal("metadata-only import fabricated a usable secret")
	}
	for _, value := range []string{"", "sentinel bad", "sentinel\nbad"} {
		if _, err := BindSecret(id, value); err == nil || strings.Contains(err.Error(), "sentinel") {
			t.Fatal("invalid one-time secret accepted or leaked")
		}
	}
	if _, err := BindSecret(Identity{}, "sentinel"); err == nil {
		t.Fatal("unverified identity received secret")
	}
}

func TestDeletionSelectorsRequireExactIdentityAndUniqueName(t *testing.T) {
	id := Identity{Scope{Deploy, "cloud"}, "1"}
	active := Active{Secret: "bootstrap-independent"}
	unique := snapshot(id.Scope, Metadata{ID: "1", Name: "owned-name"})
	selector, absent, err := DeletionSelector(unique, id, Secret{}, active)
	if err != nil || absent || selector.BySecret || selector.Value() != "owned-name" {
		t.Fatal("metadata-only import did not resolve a verified name")
	}
	duplicates := snapshot(id.Scope, Metadata{ID: "1", Name: "duplicate"}, Metadata{ID: "2", Name: "duplicate"})
	if _, _, err := DeletionSelector(duplicates, id, Secret{}, active); err == nil {
		t.Fatal("ambiguous imported name was accepted as selector")
	}
	prior := mustSecret(t, id, "prod:cloud|sentinel-owned")
	selector, absent, err = DeletionSelector(duplicates, id, prior, active)
	if err != nil || absent || !selector.BySecret || selector.Value() != "prod:cloud|sentinel-owned" {
		t.Fatal("precise stored secret did not disambiguate name collision")
	}
	for _, scope := range []Scope{{Deploy, "cloud"}, {Preview, "1"}, {Personal, ""}, {Team, "1"}} {
		target := Identity{scope, "1"}
		invisible := snapshot(scope, Metadata{ID: "2", Name: "same-name"})
		_, absent, err = DeletionSelector(invisible, target, Secret{}, active)
		member := scope.Kind == Personal || scope.Kind == Team
		if member && (err == nil || absent) || !member && (err != nil || !absent) {
			t.Fatal("absence/visibility deletion guard failed")
		}
		if member {
			selector, absent, err = DeletionSelector(invisible, target, mustSecret(t, target, "sentinel-owned"), active)
			if err != nil || absent || !selector.BySecret {
				t.Fatal("held secret did not provide a precise selector without assuming global absence")
			}
		}
	}
	for _, s := range []Snapshot{
		{Scope: id.Scope},
		snapshot(Scope{Deploy, "other"}),
		snapshot(id.Scope, Metadata{ID: "1"}),
		snapshot(id.Scope, Metadata{ID: "1", Name: "bad\nname"}),
	} {
		if _, _, err := DeletionSelector(s, id, Secret{}, active); err == nil {
			t.Fatal("unverified deletion selector accepted")
		}
	}
}

func TestActiveProviderCredentialCannotBeRevoked(t *testing.T) {
	id := Identity{Scope{Deploy, "cloud"}, "1"}
	s := snapshot(id.Scope, Metadata{ID: "1", Name: "owned"})
	for _, test := range []struct {
		name   string
		prior  Secret
		active Active
	}{
		{"unresolved", Secret{}, Active{}},
		{"known-identity", Secret{}, Active{Secret: "bootstrap", VerifiedIdentity: &id}},
		{"malformed-established-identity", Secret{}, Active{Secret: "bootstrap", VerifiedIdentity: &Identity{}}},
		{"exact-secret", mustSecret(t, id, "sentinel-active"), Active{Secret: "sentinel-active"}},
		{"routed-child", mustSecret(t, id, "prod:cloud|sentinel-active"), Active{Secret: "sentinel-active"}},
		{"routed-parent", mustSecret(t, id, "sentinel-active"), Active{Secret: "prod:cloud|sentinel-active"}},
		{"alternate-route", mustSecret(t, id, "prod:cloud|sentinel-active"), Active{Secret: "project:team:project|sentinel-active"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, _, err := DeletionSelector(s, id, test.prior, test.active); err == nil || strings.Contains(err.Error(), "sentinel-active") {
				t.Fatal("active-token revocation was not safely rejected")
			}
		})
	}
	misleading := snapshot(id.Scope, Metadata{ID: "1", Name: "sentinel-active"})
	if _, _, err := DeletionSelector(misleading, id, Secret{}, Active{Secret: "sentinel-active"}); err == nil {
		t.Fatal("active material disguised as name was not protected")
	}
	other := Identity{Scope{Deploy, "cloud"}, "2"}
	if _, _, err := DeletionSelector(s, id, Secret{}, Active{Secret: "bootstrap", VerifiedIdentity: &other}); err != nil {
		t.Fatal("unrelated verified bootstrap identity blocked deletion")
	}
}

func TestSecretWrappersAndRoutingComparisonDoNotExposeMaterial(t *testing.T) {
	id := Identity{Scope{Deploy, "cloud"}, "1"}
	secret := mustSecret(t, id, "sentinel-owned")
	selector, _, err := DeletionSelector(snapshot(id.Scope, Metadata{ID: "1", Name: "owned"}), id, secret, Active{Secret: "bootstrap"})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{secret, selector, Active{Secret: "sentinel-owned"}} {
		if strings.Contains(fmt.Sprintf("%v %+v %#v", value, value, value), "sentinel-owned") {
			t.Fatal("debug formatting leaked a credential")
		}
	}
	for _, value := range []string{"opaque", "prod:cloud|", "prod:cloud|a|b", "bad:x|a", "dev:x:y|a", "prod:|a", "prod:bad name|a", "a:b:c:d|a", "x|a"} {
		if routedToken(value) != value {
			t.Fatal("unknown routing format was reinterpreted")
		}
	}
	for _, value := range []string{"dev:cloud|a", "prod:cloud|a", "custom:cloud|a", "preview:team:project|a", "project:team:project|a"} {
		if !equalSecret(value, "a") {
			t.Fatal("known routing alias did not compare against active secret")
		}
	}
	if equalSecret("", "") || equalSecret("a", "b") {
		t.Fatal("empty or different credentials compared equal")
	}
}
