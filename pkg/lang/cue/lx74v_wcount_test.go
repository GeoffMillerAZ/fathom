package cue_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The LX-74v count (V-W0 to V-W6, ruling F152-R7) on the LX-74h pool and
// counter as frozen. Opt-in: FATHOM_LX74VW_FROZEN names the directory an
// LX-74h count run wrote (pool.ndjson, lsp.ndjson, product.ndjson), checked
// against the LX-74h receipts. FATHOM_LX74VW_RUNTIME names the directory
// holding the two LX-74b runtime executables. FATHOM_LX74VW_OUT is a new
// directory, outside this repository, for count.json, v.json, w.json and
// the fixtures (they are .cue files). FATHOM_LX74VW_PYTHON is the CPython
// 3.13 executable (default python3.13).
//
// The test reruns the frozen K counter (lx74h-count/count.py) and the frozen
// sizing (lx74v-sizing/v.py) and fails unless count.json and v.json are
// byte-identical to the frozen outputs, then runs lx74v-wcount/w.py. w.py
// counts nothing unless its legacy switch (V-W0) reproduces the sizing's
// figures exactly.
func TestLX74vWCount(t *testing.T) {
	frozen := os.Getenv("FATHOM_LX74VW_FROZEN")
	if frozen == "" {
		t.Skip("FATHOM_LX74VW_FROZEN not set: the LX-74v count is opt-in")
	}
	runtime, out := os.Getenv("FATHOM_LX74VW_RUNTIME"), os.Getenv("FATHOM_LX74VW_OUT")
	if runtime == "" || out == "" {
		t.Fatal("FATHOM_LX74VW_RUNTIME and FATHOM_LX74VW_OUT are required")
	}
	python := os.Getenv("FATHOM_LX74VW_PYTHON")
	if python == "" {
		python = "python3.13"
	}
	for name, want := range map[string]string{"cue-v0.16.1": lx74hCueSHA, "native-lsp": lx74hLSPSHA} {
		lx74vCheck(t, filepath.Join(runtime, name), want)
	}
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

	lx74vRun(t, python, filepath.Join(oracles, "lx74v-sizing", "v.py"), pool, lsp, countJSON,
		"--cue", cueBin, "--lsp-bin", filepath.Join(runtime, "native-lsp"), "--out", out)
	vJSON := filepath.Join(out, "v.json")
	lx74vCheck(t, vJSON, "10dc920a69f1048b857d7048958b553d60218ab3afc3041b92ca229ca23d0e8a")

	reading := lx74vRun(t, python, filepath.Join(oracles, "lx74v-wcount", "w.py"), pool, lsp, countJSON, vJSON,
		"--cue", cueBin, "--out", out)
	t.Logf("LX-74v count: %s", bytes.TrimSpace(reading))
}
