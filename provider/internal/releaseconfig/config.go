// Package releaseconfig holds reviewed distribution identity, not publication
// authorization. The JSON is shared with offline artifact preparation tooling.
package releaseconfig

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"regexp"
	"strings"
)

//go:embed config.json
var embedded []byte

type Config struct {
	SchemaVersion      int    `json:"schemaVersion"`
	CandidateVersion   string `json:"candidateVersion"`
	Repository         string `json:"repository"`
	PluginDownloadURL  string `json:"pluginDownloadURL"`
	NPMPackage         string `json:"npmPackage"`
	ProvenanceWorkflow string `json:"provenanceWorkflow"`
	DefaultBranch      string `json:"defaultBranch"`
}

func Load() (Config, error) { return decode(embedded) }

func decode(data []byte) (Config, error) {
	var config Config
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return config, errors.New("invalid release configuration JSON")
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return config, errors.New("release configuration requires one JSON document")
	}
	repository, err := url.Parse(config.Repository)
	if err != nil || repository.Scheme != "https" || repository.Host != "github.com" ||
		repository.User != nil || repository.RawQuery != "" || repository.Fragment != "" ||
		!regexp.MustCompile(`^/[A-Za-z0-9_-]+/[A-Za-z0-9_-]+$`).MatchString(repository.Path) {
		return config, errors.New("release repository requires a canonical HTTPS GitHub owner/repository URL")
	}
	if config.SchemaVersion != 1 || config.NPMPackage != "@l3dev/pulumi-convex" ||
		!regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`).MatchString(config.CandidateVersion) ||
		config.PluginDownloadURL != config.Repository+"/releases/download/v${VERSION}" ||
		config.ProvenanceWorkflow != ".github/workflows/candidate.yml" ||
		config.DefaultBranch == "" || strings.ContainsAny(config.DefaultBranch, " \t\r\n:") {
		return config, errors.New("missing or inconsistent release version, archive host, npm identity or provenance inputs")
	}
	return config, nil
}
