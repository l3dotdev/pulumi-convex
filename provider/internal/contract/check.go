package contract

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
)

func CheckNormalized(directory string) error {
	raw, err := os.ReadFile(filepath.Join(directory, "management-openapi.json"))
	if err != nil {
		return err
	}
	corrections, err := os.ReadFile(filepath.Join(directory, "contract-exceptions.json"))
	if err != nil {
		return err
	}
	expected, err := Normalize(raw, corrections)
	if err != nil {
		return err
	}
	actual, err := os.ReadFile(filepath.Join(directory, "management-openapi.normalized.json"))
	if err != nil {
		return err
	}
	if !bytes.Equal(expected, actual) {
		return errors.New("normalized API contract is stale; run pnpm generate:api")
	}
	return nil
}

// CheckGenerated is entirely read-only with respect to the checkout.
func CheckGenerated(ctx context.Context, providerDirectory string) error {
	apiDirectory := filepath.Join(providerDirectory, "api")
	if _, err := Verify(apiDirectory); err != nil {
		return err
	}
	if err := CheckNormalized(apiDirectory); err != nil {
		return err
	}
	return CheckClient(ctx, providerDirectory)
}
