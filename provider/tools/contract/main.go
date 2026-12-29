// Command contract deliberately refreshes or verifies the pinned Management API.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/l3dev/pulumi-convex/provider/internal/contract"
)

func main() {
	refresh := flag.Bool("refresh", false, "explicitly fetch the upstream contract")
	normalize := flag.Bool("normalize", false, "write the reviewed normalized contract without network access")
	checkGenerated := flag.Bool("check-generated", false, "verify normalized contract and HTTP client without rewriting source")
	directory := flag.String("directory", "api", "contract artifact directory")
	flag.Parse()
	if err := run(*directory, *refresh, *normalize, *checkGenerated); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(directory string, refresh, normalize, checkGenerated bool) error {
	if checkGenerated && (refresh || normalize) {
		return fmt.Errorf("read-only generation checking cannot be combined with refresh or normalize")
	}
	if refresh {
		if err := fetch(directory); err != nil {
			return err
		}
	}
	count, err := contract.Verify(directory)
	if err != nil {
		return err
	}
	if normalize {
		raw, err := os.ReadFile(filepath.Join(directory, "management-openapi.json"))
		if err != nil {
			return err
		}
		corrections, err := os.ReadFile(filepath.Join(directory, "contract-exceptions.json"))
		if err != nil {
			return err
		}
		normalized, err := contract.Normalize(raw, corrections)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(directory, "management-openapi.normalized.json"), normalized, 0o644); err != nil {
			return err
		}
	}
	if checkGenerated {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := contract.CheckGenerated(ctx, filepath.Dir(directory)); err != nil {
			return err
		}
	}
	_, err = fmt.Printf("Verified pinned contract and %d operation mappings (not implementation/live verification).\n", count)
	return err
}

func fetch(directory string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, contract.SourceURL, nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch contract: HTTP %d", response.StatusCode)
	}
	const maximumBytes = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(response.Body, maximumBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maximumBytes {
		return fmt.Errorf("contract exceeds %d byte limit", maximumBytes)
	}
	operations, err := contract.Operations(raw)
	if err != nil {
		return err
	}
	mapping, err := os.ReadFile(filepath.Join(directory, "operations.json"))
	if err != nil {
		return err
	}
	inventory, err := contract.ReadInventory(mapping)
	if err != nil {
		return err
	}
	if err := contract.Match(operations, inventory); err != nil {
		return fmt.Errorf("review operation mappings before refreshing the snapshot: %w", err)
	}
	metadata, err := json.MarshalIndent(contract.Provenance{
		SourceURL: contract.SourceURL,
		FetchedAt: time.Now().UTC(),
		SHA256:    contract.Checksum(raw),
		Bytes:     len(raw),
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	// Never reserialize raw: provenance covers the exact retrieved bytes.
	if err := os.WriteFile(filepath.Join(directory, "management-openapi.json"), raw, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, "provenance.json"), append(metadata, '\n'), 0o644)
}
