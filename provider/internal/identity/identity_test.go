package identity

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestIntegerIdentityBounds(t *testing.T) {
	t.Parallel()
	for _, fixture := range []struct {
		text string
		id   int64
	}{{"0", 0}, {"1", 1}, {"9007199254740993", 9007199254740993}, {"9223372036854775807", math.MaxInt64}} {
		id, err := ParseInteger(fixture.text)
		if err != nil || id != fixture.id {
			t.Fatalf("parse precision: %v", err)
		}
		text, err := FormatInteger(id)
		if err != nil || text != fixture.text {
			t.Fatalf("format round trip: %v", err)
		}
	}
	for _, invalid := range []string{"", "-0", "-1", "+1", "01", "1.0", "1e3", " 1", "1 ", "9223372036854775808", "sentinel-secret"} {
		if _, err := ParseInteger(invalid); err == nil || strings.Contains(err.Error(), "sentinel-secret") {
			t.Fatal("invalid integer ID accepted or echoed")
		}
	}
	for _, invalid := range []int64{-1, math.MinInt64} {
		if _, err := FormatInteger(invalid); err == nil {
			t.Fatal("negative API ID accepted")
		}
	}
}

func TestCompositeIdentityRoundTrips(t *testing.T) {
	t.Parallel()
	for _, fixture := range []struct {
		kind  Kind
		parts []string
	}{
		{CustomDomain, []string{"cloud-name", "convexSite", "app.example.com"}},
		{DefaultEnvironmentVariable, []string{"9223372036854775807", "prod", "NAME/with%spaces + ü"}},
		{DeployKey, []string{"cloud-name", "9007199254740993"}},
		{PreviewDeployKey, []string{"123", "456"}},
		{TeamAccessToken, []string{"123", "456"}},
		{CustomRole, []string{"123", "456"}},
		{CustomRole, []string{"0", "0"}},
	} {
		encoded, err := Encode(fixture.kind, fixture.parts...)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := Decode(fixture.kind, encoded)
		if err != nil || !reflect.DeepEqual(decoded, fixture.parts) {
			t.Fatalf("composite round trip: %v", err)
		}
	}
	encoded, err := Encode(DefaultEnvironmentVariable, "123", "prod", "A/B% +ü")
	if err != nil || encoded != "v1/default-variable/123/prod/A%2FB%25%20+%C3%BC" {
		t.Fatalf("canonical percent escaping: %v", err)
	}
}

func TestCompositeIdentityRejections(t *testing.T) {
	t.Parallel()
	for _, fixture := range []struct {
		kind Kind
		text string
	}{
		{DeployKey, "v2/deploy-key/cloud/123"},
		{DeployKey, "v1/preview-key/123/456"},
		{DeployKey, "v1/deploy-key/cloud"},
		{DeployKey, "v1/deploy-key/cloud/123/extra"},
		{DeployKey, "v1/deploy-key//123"},
		{DeployKey, "v1/deploy-key/cloud/sentinel-secret"},
		{DeployKey, "v1/deploy-key/cloud/01"},
		{DeployKey, "v1/deploy-key/%ZZ/123"},
		{DeployKey, "v1/deploy-key/%61/123"},
		{DeployKey, "v1/deploy-key/%2f/123"},
		{DeployKey, "v1/deploy-key/%00/123"},
		{DeployKey, "v1/deploy-key/%ff/123"},
		{CustomDomain, "v1/domain/cloud/site/example.com"},
		{DefaultEnvironmentVariable, "v1/default-variable/123/local/NAME"},
		{CustomRole, "v1/custom-role/-1/123"},
		{CustomRole, "v1/custom-role/123/-1"},
		{Kind("unknown"), "v1/unknown/a/b"},
		{CustomDomain, strings.Repeat("x", maximumIdentityBytes+1)},
	} {
		if _, err := Decode(fixture.kind, fixture.text); err == nil || strings.Contains(err.Error(), "sentinel-secret") {
			t.Fatal("malformed composite accepted or echoed")
		}
	}
	for _, parts := range [][]string{
		{"1", "prod", ""}, {"1", "prod", "has\ncontrol"},
		{"1", "prod", string([]byte{0xff})}, {"1", "prod", strings.Repeat("x", 4097)},
	} {
		if _, err := Encode(DefaultEnvironmentVariable, parts...); err == nil {
			t.Fatal("invalid metadata component accepted")
		}
	}
	if _, err := Encode(CustomDomain, strings.Repeat("%", 4096), "convexCloud", strings.Repeat("%", 4096)); err == nil {
		t.Fatal("oversized escaped identity accepted")
	}
	if _, err := Encode(Kind("unknown"), "a", "b"); err == nil {
		t.Fatal("unknown identity kind accepted")
	}
	if _, err := Encode(DefaultEnvironmentVariable, "01", "prod", "NAME"); err == nil {
		t.Fatal("noncanonical scope ID accepted")
	}
}

func TestSafeTimestamps(t *testing.T) {
	t.Parallel()
	for _, value := range []int64{0, 1, -1, 1<<53 - 1, -(1<<53 - 1)} {
		result, err := SafeTimestamp(value)
		if err != nil || int64(result) != value {
			t.Fatalf("safe timestamp rejected: %v", err)
		}
	}
	for _, value := range []int64{1 << 53, -(1 << 53), math.MaxInt64, math.MinInt64} {
		if _, err := SafeTimestamp(value); err == nil {
			t.Fatal("lossy timestamp accepted")
		}
	}
}

func FuzzCompositeIdentity(f *testing.F) {
	for _, name := range []string{"NAME", "path/name", "% + ü", "\x00", "", string([]byte{0xff})} {
		f.Add(name)
	}
	f.Fuzz(func(t *testing.T, name string) {
		id, err := Encode(DefaultEnvironmentVariable, "123", "prod", name)
		if err != nil {
			return
		}
		parts, err := Decode(DefaultEnvironmentVariable, id)
		if err != nil || parts[2] != name {
			t.Fatalf("accepted metadata did not round trip: %v", err)
		}
	})
}

func FuzzIntegerIdentity(f *testing.F) {
	for _, text := range []string{"0", "1", "9223372036854775807", "9223372036854775808", "01", "", "-1"} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		id, err := ParseInteger(text)
		if err != nil {
			return
		}
		encoded, err := FormatInteger(id)
		if err != nil || encoded != text {
			t.Fatalf("integer identity failed round trip: %v", err)
		}
	})
}
