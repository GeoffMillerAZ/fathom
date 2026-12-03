// Package rustruntime owns the pinned Rust sysroot crate inventory (LX-14 D1).
package rustruntime

import (
	_ "embed"
	"slices"
	"strings"
)

//go:generate go run generate.go
//go:generate go run schema.go

// The pin is the closed list of sysroot crates a Rust file names without a
// dependency key, checked against rustc 1.98.1's sysroot (lib/rustlib) by
// generate.go. Ruling D1 fixes it at these five names.
//
//go:embed crates.txt
var inventory string

var crates = strings.Split(strings.TrimSuffix(inventory, "\n"), "\n")

// Contains reports whether name is a pinned sysroot crate.
func Contains(name string) bool {
	_, ok := slices.BinarySearch(crates, name)
	return ok
}

// ContainsTarget reports membership for a wire-format Rust runtime identity.
func ContainsTarget(target string) bool {
	name, ok := strings.CutPrefix(target, "rust:")
	return ok && Contains(name)
}

// Crates returns a copy for comparing the pin with the native toolchain.
func Crates() []string { return slices.Clone(crates) }
