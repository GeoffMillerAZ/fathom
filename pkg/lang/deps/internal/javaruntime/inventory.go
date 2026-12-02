// Package javaruntime owns the pinned Java SE runtime package inventory.
package javaruntime

import (
	_ "embed"
	"slices"
	"strings"
)

//go:generate go run generate.go

// Version is the JDK the inventory was generated from. The list is every
// package java.se and its transitive requirements export without
// qualification, which the Java SE 21 specification fixes for every build.
const Version = "21.0.13.1"

//go:embed packages.txt
var inventory string

var packages = strings.Split(strings.TrimSuffix(inventory, "\n"), "\n")

// Contains reports whether name is exactly an inventory package.
func Contains(name string) bool {
	_, ok := slices.BinarySearch(packages, name)
	return ok
}

// Packages returns a copy for comparing the pin with a native JDK.
func Packages() []string { return slices.Clone(packages) }
