package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	lp269dOracle  = "../../calibration/oracles/lang-library/lp2-69d"
	lp269dReading = "../../docs/bench/readings/library-platform/lp2-69d-wrappers.md"
)

type lp269dRun struct {
	Exit   int    `json:"exit"`
	SHA256 string `json:"sha256"`
}

type lp269dInstall struct {
	Platform   string            `json:"platform"`
	CLibrary   string            `json:"c_library"`
	NetworkOff bool              `json:"network_off"`
	Versions   map[string]string `json:"versions"`
	Commands   []struct {
		Args           []string
		Bare, Pip, NPM lp269dRun
	} `json:"commands"`
	Refusals []struct {
		Tool          string `json:"tool"`
		Exit          int    `json:"exit"`
		WrongPlatform bool   `json:"wrong_platform"`
	} `json:"refusals"`
}

type lp269dTypes struct {
	TypeScript string `json:"typescript"`
	Mypy       string `json:"mypy"`
	Accepted   []struct {
		Golden string `json:"golden"`
		Schema string `json:"schema"`
		TSC    bool   `json:"tsc_accepts"`
		Mypy   bool   `json:"mypy_accepts"`
	} `json:"accepted"`
	Wrong []struct {
		Schema  string `json:"schema"`
		Kind    string `json:"kind"`
		HasEnum bool   `json:"schema_has_enum"`
		TSC     bool   `json:"tsc_rejects"`
		Mypy    bool   `json:"mypy_rejects"`
	} `json:"wrong"`
}

// lp269dRead decodes one committed file, and reports false when it is not there.
func lp269dRead(t *testing.T, name string, into any) bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(lp269dOracle, name))
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return true
}

// Every record that is there must meet the bar. A platform with no record fails the verdict of the reading.
func TestLP269dWrappersRecord(t *testing.T) {
	var pins map[string]string
	var types lp269dTypes
	if !lp269dRead(t, "pins.json", &pins) || !lp269dRead(t, "records/types.json", &types) {
		t.Fatal("pins or types record missing")
	}
	lp269dGradeTypes(t, types, pins)

	var missing []string
	for _, p := range []struct{ file, platform, libc string }{
		{"darwin-arm64", "darwin-arm64", "libSystem"},
		{"linux-amd64-glibc", "linux-amd64", "glibc"},
		{"linux-amd64-musl", "linux-amd64", "musl"},
	} {
		var r lp269dInstall
		if !lp269dRead(t, "records/"+p.file+".json", &r) {
			missing = append(missing, p.file)
			continue
		}
		if r.Platform != p.platform || r.CLibrary != p.libc || !r.NetworkOff {
			t.Errorf("%s: platform %s, C library %s, network off %v", p.file, r.Platform, r.CLibrary, r.NetworkOff)
		}
		if r.Versions["pip"] != pins["pip"] || r.Versions["npm"] != pins["npm"] {
			t.Errorf("%s: pip or npm is not the pinned version", p.file)
		}
		if len(r.Commands) < 20 {
			t.Errorf("%s: %d commands, want 20", p.file, len(r.Commands))
		}
		for _, c := range r.Commands {
			if c.Bare.SHA256 == "" || c.Pip != c.Bare || c.NPM != c.Bare {
				t.Errorf("%s: %v differs from the bare binary", p.file, c.Args)
			}
		}
		refused := map[string]int{}
		for _, f := range r.Refusals {
			if f.Exit == 0 || !f.WrongPlatform {
				t.Errorf("%s: %s did not refuse an archive for its platform", p.file, f.Tool)
			}
			refused[f.Tool]++
		}
		if refused["pip"] < 3 || refused["npm"] < 3 {
			t.Errorf("%s: refusals %v, want three per tool", p.file, refused)
		}
	}

	reading, err := os.ReadFile(lp269dReading)
	if err != nil {
		t.Fatal(err)
	}
	verdict, _, _ := strings.Cut(string(reading), "\n")
	switch verdict {
	case "LP2-69d verdict: PASS":
		if len(missing) > 0 {
			t.Errorf("the reading passes with no record for %v", missing)
		}
	case "LP2-69d verdict: MISS":
	default:
		t.Errorf("first line %q is no verdict", verdict)
	}
	for _, name := range missing {
		if !strings.Contains(string(reading), name) || !strings.Contains(string(reading), "wrappers-reading.yml") {
			t.Errorf("the reading does not name %s and the workflow that reads it", name)
		}
	}
}

func lp269dGradeTypes(t *testing.T, r lp269dTypes, pins map[string]string) {
	t.Helper()
	if r.TypeScript != pins["typescript"] || r.Mypy != pins["mypy"] {
		t.Error("types: typescript or mypy is not the pinned version")
	}
	schemas := map[string]bool{}
	for _, a := range r.Accepted {
		if !a.TSC || !a.Mypy {
			t.Errorf("types: %s is refused under %s", a.Golden, a.Schema)
		}
		schemas[a.Schema] = true
	}
	if len(schemas) < 20 {
		t.Errorf("types: %d schemas, want 20", len(schemas))
	}
	kinds, hasEnum := map[string][]string{}, map[string]bool{}
	var tsc, mypy int
	for _, w := range r.Wrong {
		kinds[w.Schema] = append(kinds[w.Schema], w.Kind)
		hasEnum[w.Schema] = w.HasEnum
		if w.TSC {
			tsc++
		}
		if w.Mypy {
			mypy++
		}
	}
	for schema, got := range kinds {
		third := "second-wrong-type"
		if hasEnum[schema] {
			third = "unknown-enum"
		}
		want := []string{"missing-required", third, "wrong-type"}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("types: wrong documents for %s are %v, want %v", schema, got, want)
		}
	}
	n := len(r.Wrong)
	if n < 60 || tsc*100 < n*95 || mypy*100 < n*95 {
		t.Errorf("types: of %d wrong documents tsc rejects %d and mypy %d", n, tsc, mypy)
	}
}
