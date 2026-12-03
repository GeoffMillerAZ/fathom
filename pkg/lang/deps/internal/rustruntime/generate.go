//go:build ignore

// generate.go rewrites crates.txt from the sysroot of the pinned toolchain.
// Run it with RUSTUP_TOOLCHAIN=1.98.1 and rustc on PATH. It keeps the closed
// list ruling D1 names and refuses to write when any of them is missing from
// the sysroot, so the pin never names a crate the toolchain lacks.
package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The closed list (ruling D1). The sysroot carries more rlibs, every other
// one unstable and reachable only behind a feature gate.
var closed = []string{"alloc", "core", "proc_macro", "std", "test"}

func main() {
	if os.Getenv("RUSTUP_TOOLCHAIN") != "1.98.1" {
		log.Fatal("set RUSTUP_TOOLCHAIN=1.98.1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	version, err := exec.CommandContext(ctx, "rustc", "--version").Output()
	if err != nil || !strings.HasPrefix(string(version), "rustc 1.98.1 ") {
		log.Fatalf("rustc 1.98.1 required, got %q (%v)", version, err)
	}
	sysroot, err := exec.CommandContext(ctx, "rustc", "--print", "sysroot").Output()
	if err != nil {
		log.Fatal(err)
	}
	host, err := exec.CommandContext(ctx, "rustc", "--print", "host-tuple").Output()
	if err != nil {
		log.Fatal(err)
	}
	lib := filepath.Join(strings.TrimSpace(string(sysroot)), "lib", "rustlib", strings.TrimSpace(string(host)), "lib")
	var found []string
	for _, name := range closed {
		matches, err := filepath.Glob(filepath.Join(lib, "lib"+name+"-*.rlib"))
		if err != nil || len(matches) == 0 {
			log.Fatalf("%s is not in the sysroot at %s", name, lib)
		}
		found = append(found, name)
	}
	slices.Sort(found)
	if err := os.WriteFile("crates.txt", []byte(strings.Join(found, "\n")+"\n"), 0o644); err != nil {
		log.Fatal(err)
	}
}
