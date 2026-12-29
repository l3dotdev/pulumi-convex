package releaseconfig

import (
	"encoding/json"
	"testing"
)

func TestReviewedReleaseIdentityAndMissingInputRejection(t *testing.T) {
	t.Parallel()
	config, err := Load()
	if err != nil || config.Repository != "https://github.com/l3dotdev/pulumi-convex" ||
		config.CandidateVersion != "1.0.0" || config.PluginDownloadURL != config.Repository+"/releases/download/v${VERSION}" {
		t.Fatal("reviewed distribution metadata changed", err)
	}
	for _, field := range []string{"schemaVersion", "candidateVersion", "repository", "pluginDownloadURL", "npmPackage", "provenanceWorkflow", "defaultBranch"} {
		var value map[string]any
		if err := json.Unmarshal(embedded, &value); err != nil {
			t.Fatal(err)
		}
		delete(value, field)
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := decode(raw); err == nil {
			t.Fatalf("missing %s accepted", field)
		}
	}
	for _, raw := range [][]byte{[]byte("invalid"), append(append([]byte{}, embedded...), []byte("\n{}")...)} {
		if _, err := decode(raw); err == nil {
			t.Fatal("malformed/multiple documents accepted")
		}
	}
	for _, repository := range []string{"", "http://github.com/owner/repo", "https://user:token@github.com/owner/repo", "https://github.com/owner/repo?token=x", "https://github.com/owner/repo#fragment", "https://github.com/owner/../repo", "https://gitlab.com/owner/repo"} {
		changed := config
		changed.Repository = repository
		raw, err := json.Marshal(changed)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := decode(raw); err == nil {
			t.Fatal("noncanonical release source accepted")
		}
	}
}
