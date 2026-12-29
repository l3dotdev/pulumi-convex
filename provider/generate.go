// Package convex contains provider code-generation entry points.
package convex

//go:generate go run ./tools/contract -normalize
//go:generate go tool oapi-codegen --config api/oapi-codegen.yaml api/management-openapi.normalized.json
