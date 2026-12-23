package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLockfileVerb(t *testing.T) {
	const file = "../../pkg/lang/deps/testdata/lockfile/project/package-lock.json"
	out, stderr, code := runCmd(t, "lockfile", file)
	if code != 0 {
		t.Fatalf("lockfile exit %d: %s", code, stderr)
	}
	if again, _, _ := runCmd(t, "lockfile", file); again != out {
		t.Error("lockfile is not byte-stable")
	}
	if err := validator(t, "lockfile")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(t.TempDir(), "npm-shrinkwrap.json")
	if err := os.WriteFile(old, []byte(`{"lockfileVersion":1,"dependencies":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code = runCmd(t, "lockfile", old)
	if code != 1 || !strings.Contains(out, `"refused":"version-1"`) || strings.Contains(out, `"entries"`) {
		t.Errorf("version 1 exit %d: %s", code, out)
	}
	if err := validator(t, "lockfile")([]byte(out)); err != nil {
		t.Error(err)
	}
	if _, _, code := runCmd(t, "lockfile"); code != 2 {
		t.Errorf("lockfile with no FILE exit %d, want 2", code)
	}
	const cargo = "../../pkg/lang/deps/testdata/cargolock/project/Cargo.lock"
	out, stderr, code = runCmd(t, "lockfile", cargo)
	if code != 0 || !strings.Contains(out, `"format":"cargo","reading":"measured"`) || strings.Contains(out, "github.com/rust-lang") {
		t.Fatalf("Cargo.lock exit %d: %s%s", code, out, stderr)
	}
	if again, _, _ := runCmd(t, "lockfile", cargo); again != out {
		t.Error("lockfile is not byte-stable on Cargo.lock")
	}
	if err := validator(t, "lockfile")([]byte(out)); err != nil {
		t.Error(err)
	}
	bad := filepath.Join(t.TempDir(), "Cargo.lock")
	if err := os.WriteFile(bad, []byte("version = 9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code = runCmd(t, "lockfile", bad)
	if code != 1 || !strings.Contains(out, `"refused":"unsupported-version"`) || strings.Contains(out, `"entries"`) {
		t.Errorf("unknown Cargo.lock version exit %d: %s", code, out)
	}
	if err := validator(t, "lockfile")([]byte(out)); err != nil {
		t.Error(err)
	}
}
