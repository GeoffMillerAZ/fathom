// Package goruntime owns the pinned Go standard library inventories.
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

// These public packages appear in default Go 1.27.4 listings for at least one
// shipped port or cgo mode and are outside the portable runtime inventory.
//
//go:embed port-packages.txt
var portInventory string

var portPaths = strings.Split(strings.TrimSuffix(portInventory, "\n"), "\n")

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

// ContainsOnAnyPort reports whether needs can attribute a public package to
// the pinned toolchain on a shipped port.
func ContainsOnAnyPort(path string) bool {
	if _, found := slices.BinarySearch(paths, path); found {
		return true
	}
	_, found := slices.BinarySearch(portPaths, path)
	return found
}
