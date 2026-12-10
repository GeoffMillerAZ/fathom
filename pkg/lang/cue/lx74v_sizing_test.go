package cue_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The LX-74v sizing count (V1 to V5, ruling F139-R5) on the LX-74h pool and
// counter as frozen. Opt-in: FATHOM_LX74V_FROZEN names the directory an
// LX-74h count run wrote (pool.ndjson, lsp.ndjson, product.ndjson), checked
// against the LX-74h receipts below. FATHOM_LX74V_RUNTIME names the directory
// holding the two LX-74b runtime executables, checked as TestLX74hCount
// checks them. FATHOM_LX74V_OUT is a new directory, outside this repository,
// for count.json, v.json and the V5 fixtures. FATHOM_LX74V_PYTHON is the
// CPython 3.13 executable (default python3.13).
//
// The test reruns the frozen K counter (lx74h-count/count.py) on the frozen
// inputs and fails unless its count.json is byte-identical to the LX-74h
// count, then runs lx74v-sizing/v.py, which recomputes the K3 list-element
// and K11 figures and checks them against that count before reading V1 to V5.
func TestLX74vSizing(t *testing.T) {
	frozen := os.Getenv("FATHOM_LX74V_FROZEN")
	if frozen == "" {
		t.Skip("FATHOM_LX74V_FROZEN not set: the LX-74v sizing count is opt-in")
	}
	runtime, out := os.Getenv("FATHOM_LX74V_RUNTIME"), os.Getenv("FATHOM_LX74V_OUT")
	if runtime == "" || out == "" {
		t.Fatal("FATHOM_LX74V_RUNTIME and FATHOM_LX74V_OUT are required")
	}
	python := os.Getenv("FATHOM_LX74V_PYTHON")
	if python == "" {
		python = "python3.13"
	}
	for name, want := range map[string]string{"cue-v0.16.1": lx74hCueSHA, "native-lsp": lx74hLSPSHA} {
		lx74vCheck(t, filepath.Join(runtime, name), want)
	}
	// The LX-74h receipts: frozen pool, native receipts, reader facts, count.
	inputs := map[string]string{
		"pool.ndjson":    "92ccca803a4c3d7063943a80148d9a0358c4f446ad2dc5d85e5d21c5fe5603aa",
		"lsp.ndjson":     "9f42da8786dafe80d001b80ee63f45bba712889f4bb87c43b0818fd8a2769685",
		"product.ndjson": "3d92350ac6e21b3b14a92410fd066b00a1465b43f65d4fa7dbb304f9b8f188c8",
	}
	for name, want := range inputs {
		lx74vCheck(t, filepath.Join(frozen, name), want)
	}
	if err := os.Mkdir(out, 0o700); err != nil {
		t.Fatal(err)
	}
	self := strings.TrimSpace(lx74hGit(t, ".", "rev-parse", "--show-toplevel"))
	oracles := filepath.Join(self, "calibration", "oracles", "lang-library")
	pool, lsp := filepath.Join(frozen, "pool.ndjson"), filepath.Join(frozen, "lsp.ndjson")
	cueBin := filepath.Join(runtime, "cue-v0.16.1")

	lx74vRun(t, python, filepath.Join(oracles, "lx74h-count", "count.py"), pool, lsp,
		filepath.Join(frozen, "product.ndjson"), "--cue", cueBin, "--out", out)
	countJSON := filepath.Join(out, "count.json")
	lx74vCheck(t, countJSON, "5c35083c9c443836b161b9d35140d94cf919e538ea6fdcf5ce32fe27ffe37989")

	verdict := lx74vRun(t, python, filepath.Join(oracles, "lx74v-sizing", "v.py"), pool, lsp, countJSON,
		"--cue", cueBin, "--lsp-bin", filepath.Join(runtime, "native-lsp"), "--out", out)
	t.Logf("LX-74v sizing: %s", bytes.TrimSpace(verdict))
}

func lx74vCheck(t *testing.T, name, want string) {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if got := lx74hDigest(raw); got != want {
		t.Fatalf("%s digest %s, want %s", filepath.Base(name), got, want)
	}
}

func lx74vRun(t *testing.T, python, script string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command(python, append([]string{"-B", script}, args...)...)
	cmd.Stderr = os.Stderr
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", filepath.Base(script), err)
	}
	return got
}
