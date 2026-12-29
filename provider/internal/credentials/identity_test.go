package credentials

import (
	"bytes"
	"strings"
	"testing"
)

func TestCredentialIdentityRoundTrips(t *testing.T) {
	for _, test := range []struct {
		id   Identity
		text string
	}{
		{Identity{Scope{Deploy, "happy-cloud"}, "0"}, "v1/deploy-key/happy-cloud/0"},
		{Identity{Scope{Preview, "9223372036854775807"}, "9007199254740993"}, "v1/preview-key/9223372036854775807/9007199254740993"},
		{Identity{Scope{Personal, ""}, "0"}, "0"},
		{Identity{Scope{Team, "0"}, "9223372036854775807"}, "v1/team-token/0/9223372036854775807"},
	} {
		encoded, err := test.id.Encode()
		if err != nil || encoded != test.text {
			t.Fatalf("credential identity encoding failed: %v", err)
		}
		decoded, err := Decode(test.id.Scope.Kind, test.text)
		if err != nil || decoded != test.id {
			t.Fatalf("credential identity round trip failed: %v", err)
		}
	}
}

func TestCredentialIdentityRejectsMalformedAndSecretMaterial(t *testing.T) {
	for _, scope := range []Scope{
		{Kind: "unknown"}, {Personal, "1"}, {Preview, "-1"}, {Team, "01"},
		{Deploy, ""}, {Deploy, "."}, {Deploy, ".."}, {Deploy, strings.Repeat("a", 257)},
		{Deploy, "prod:cloud|sentinel-token"}, {Deploy, "bad/path"}, {Deploy, "bad%2Fpath"},
		{Deploy, "bad\\path"}, {Deploy, "bad?query"}, {Deploy, "bad#fragment"}, {Deploy, "bad name"},
	} {
		id := Identity{scope, "1"}
		if _, err := id.Encode(); err == nil {
			t.Fatal("invalid credential scope was encoded")
		}
	}
	for _, test := range []struct {
		kind Kind
		text string
	}{
		{Personal, "-1"}, {Personal, "01"}, {Personal, "9223372036854775808"}, {Personal, "sentinel-token"},
		{Deploy, "v1/deploy-key/prod%3Acloud%7Csentinel-token/1"},
		{Preview, "v1/preview-key/01/1"}, {Team, "v1/team-token/1/sentinel-token"},
		{Team, "v1/preview-key/1/1"}, {"unknown", "1"},
	} {
		_, err := Decode(test.kind, test.text)
		if err == nil || strings.Contains(err.Error(), "sentinel-token") {
			t.Fatal("malformed credential identity was accepted or leaked")
		}
	}
	if _, err := (Identity{Scope{Personal, ""}, "sentinel-token"}).Encode(); err == nil {
		t.Fatal("secret encoded as metadata ID")
	}
}

func TestUniqueDefaultNamesAndValidation(t *testing.T) {
	for _, logical := range []string{"My Key", "日本語", "", strings.Repeat("x", 100)} {
		first, err := generatedName(logical, bytes.NewReader(make([]byte, 12)))
		if err != nil || ValidateName(first) != nil || len(first) > 64 || strings.Contains(first, " ") {
			t.Fatal("generated credential name is not bounded public metadata")
		}
		second, err := generatedName(logical, bytes.NewReader(bytes.Repeat([]byte{1}, 12)))
		if err != nil || first == second {
			t.Fatal("generated names do not vary with create-time randomness")
		}
	}
	first, err := GeneratedName("resource")
	if err != nil {
		t.Fatal(err)
	}
	second, err := GeneratedName("resource")
	if err != nil || first == second {
		t.Fatal("independent default credential names collided")
	}
	if _, err := generatedName("resource", bytes.NewReader(nil)); err == nil {
		t.Fatal("entropy failure was ignored")
	}
	for _, name := range []string{"", strings.Repeat("a", 4097), "bad\nname", string([]byte{0xff})} {
		if ValidateName(name) == nil {
			t.Fatal("invalid credential name accepted")
		}
	}
	if ValidateName("public Unicode metadata 日本語") != nil {
		t.Fatal("valid credential metadata rejected")
	}
}
