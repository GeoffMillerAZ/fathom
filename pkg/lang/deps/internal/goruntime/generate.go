//go:build ignore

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
	const start = "// BEGIN generated Go runtime targets\n"
	const end = "// END generated Go runtime targets\n"

	pin, err := os.ReadFile("packages.txt")
	if err != nil {
		log.Fatal(err)
	}
	paths := strings.Split(strings.TrimSuffix(string(pin), "\n"), "\n")
	if !slices.IsSorted(paths) || len(paths) != len(slices.Compact(slices.Clone(paths))) || slices.Contains(paths, "") {
		log.Fatal("runtime inventory must contain unique nonempty sorted paths")
	}
	targets := make([]string, 0, len(paths))
	for _, path := range paths {
		targets = append(targets, strconv.Quote("go:"+path))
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
	generated := "#GoRuntime: " + strings.Join(targets, " |\n\t") + "\n\n"
	if err := os.WriteFile(schema, []byte(before+start+generated+end+after), 0o644); err != nil {
		log.Fatal(err)
	}
}
