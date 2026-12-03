//go:build ignore

// schema.go rewrites the #RustRuntime block of the dependency-edge schema
// from crates.txt, the way goruntime/generate.go keeps #GoRuntime in sync.
// It needs no toolchain: crates.txt is the pin.
package main

import (
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
)

func main() {
	const schema = "../../../../../schema/dependency-edges/schema.cue"
	const start = "// BEGIN generated Rust runtime targets\n"
	const end = "// END generated Rust runtime targets\n"

	pin, err := os.ReadFile("crates.txt")
	if err != nil {
		log.Fatal(err)
	}
	names := strings.Split(strings.TrimSuffix(string(pin), "\n"), "\n")
	if !slices.IsSorted(names) || len(names) != len(slices.Compact(slices.Clone(names))) || slices.Contains(names, "") {
		log.Fatal("runtime inventory must contain unique nonempty sorted names")
	}
	targets := make([]string, 0, len(names))
	for _, name := range names {
		targets = append(targets, strconv.Quote("rust:"+name))
	}
	data, err := os.ReadFile(schema)
	if err != nil {
		log.Fatal(err)
	}
	before, block, foundStart := strings.Cut(string(data), start)
	_, after, foundEnd := strings.Cut(block, end)
	if !foundStart || !foundEnd {
		log.Fatal("runtime inventory markers are missing from the schema")
	}
	generated := "#RustRuntime: " + strings.Join(targets, " |\n\t") + "\n\n"
	if err := os.WriteFile(schema, []byte(before+start+generated+end+after), 0o644); err != nil {
		log.Fatal(err)
	}
}
