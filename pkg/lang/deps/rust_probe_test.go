package deps

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/rustruntime"
)

// TestRustClosedListProbe (LX-14 O3) probes each closed-list name under the
// pinned toolchain: every E4 prelude name and primitive per edition, and every
// E8 expression macro, must import unqualified with `use NAME as _;`, and a
// prelude name must fail under `#![no_implicit_prelude]` (it comes from the
// prelude, not the language), except a name a built-in derive macro shares.
// The sysroot names (D1) other than `test` (feature-gated on stable) must
// link as `extern crate`. Opt-in:
// FATHOM_LX14_RUSTC names a rustc 1.98.1 binary. The library itself never runs
// a tool.
func TestRustClosedListProbe(t *testing.T) {
	rustc := os.Getenv("FATHOM_LX14_RUSTC")
	if rustc == "" {
		t.Skip("set FATHOM_LX14_RUSTC to a rustc 1.98.1 binary to probe the closed lists")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	version, err := exec.CommandContext(ctx, rustc, "--version").Output()
	if err != nil || !strings.HasPrefix(string(version), "rustc 1.98.1 ") {
		t.Fatalf("rustc version %q, want 1.98.1: %v", version, err)
	}
	dir := t.TempDir()
	compiles := func(edition, body string) bool {
		src := filepath.Join(dir, "probe.rs")
		if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, rustc, "--edition", edition, "--crate-type", "lib", "--emit=metadata",
			"-o", filepath.Join(dir, "probe.rmeta"), src)
		return cmd.Run() == nil
	}
	for _, edition := range []string{"2018", "2021", "2024"} {
		var names []string
		for name := range rustPrelude2018 {
			names = append(names, name)
		}
		if edition >= "2021" {
			for name := range rustPrelude2021 {
				names = append(names, name)
			}
		}
		if edition >= "2024" {
			for name := range rustPrelude2024 {
				names = append(names, name)
			}
		}
		for _, name := range names {
			if !compiles(edition, fmt.Sprintf("#[allow(unused_imports)] use %s as _;\n", name)) {
				t.Errorf("edition %s: prelude name %s does not import unqualified", edition, name)
			}
			// A built-in derive macro of the same name resolves without the
			// prelude, so the control reads only the other names.
			if !rustListedDerives[name] && compiles(edition, fmt.Sprintf("#![no_implicit_prelude]\n#[allow(unused_imports)] use %s as _;\n", name)) {
				t.Errorf("edition %s: %s resolves without the prelude", edition, name)
			}
		}
		for name := range rustPrimitives {
			if !compiles(edition, fmt.Sprintf("#![no_implicit_prelude]\n#[allow(unused_imports)] use %s as _;\n", name)) {
				t.Errorf("edition %s: primitive %s does not resolve without the prelude", edition, name)
			}
		}
		for name := range rustListedMacros {
			if !compiles(edition, fmt.Sprintf("#[allow(unused_imports)] use %s as _;\n", name)) {
				t.Errorf("edition %s: macro %s does not import unqualified", edition, name)
			}
		}
	}
	// Names outside a list stay outside: one negative control per list.
	if compiles("2021", "#[allow(unused_imports)] use Future as _;\n") {
		t.Error("Future resolves in 2021: the 2024 prelude list would be too narrow")
	}
	if compiles("2018", "#[allow(unused_imports)] use TryFrom as _;\n") {
		t.Error("TryFrom resolves in 2018: the 2021 prelude list would be too narrow")
	}
	sysroot, err := exec.CommandContext(ctx, rustc, "--print", "sysroot").Output()
	if err != nil {
		t.Fatal(err)
	}
	host, err := exec.CommandContext(ctx, rustc, "--print", "host-tuple").Output()
	if err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(strings.TrimSpace(string(sysroot)), "lib", "rustlib", strings.TrimSpace(string(host)), "lib")
	for _, name := range rustruntime.Crates() {
		if m, _ := filepath.Glob(filepath.Join(lib, "lib"+name+"-*.rlib")); len(m) == 0 {
			t.Errorf("sysroot crate %s is not under lib/rustlib (%s)", name, lib)
		}
		if !compiles("2021", fmt.Sprintf("extern crate %s;\n", name)) && name != "test" {
			t.Errorf("sysroot crate %s does not link (sysroot %s)", name, strings.TrimSpace(string(sysroot)))
		}
	}
}
