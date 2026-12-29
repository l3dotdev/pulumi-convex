// Package contractdata supplies the immutable pinned wire contract to adapters.
package contractdata

import _ "embed"

//go:embed management-openapi.normalized.json
var snapshot string

//go:embed operations.json
var inventory string

func Snapshot() string { return snapshot }

func Inventory() string { return inventory }
