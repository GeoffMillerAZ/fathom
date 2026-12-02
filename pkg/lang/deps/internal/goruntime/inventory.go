// Package goruntime owns the pinned portable Go runtime package inventory.
package goruntime

import (
	_ "embed"
	"slices"
	"strings"
)

//go:generate go run generate.go

// The pin covers Go 1.27.4's non-cgo ports in default and nojsonv2 modes.
//
//go:embed packages.txt
var inventory string

var paths = strings.Split(strings.TrimSuffix(inventory, "\n"), "\n")

// ContainsTarget reports membership for a wire-format Go runtime identity.
func ContainsTarget(target string) bool {
	path, ok := strings.CutPrefix(target, "go:")
	if !ok {
		return false
	}
	_, ok = slices.BinarySearch(paths, path)
	return ok
}

// Paths returns a copy for comparing the pin with the native toolchain.
func Paths() []string { return slices.Clone(paths) }
