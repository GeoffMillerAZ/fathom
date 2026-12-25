package view

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// tomlOracle is one line of oracle.py: the tables tomllib reads in a file as [name, first line, last line].
type tomlOracle struct {
	Path   string   `json:"path"`
	Error  string   `json:"error"`
	Tables [][3]any `json:"tables"`
	Bad    []string `json:"bad"`
}

func tomlRows(syms []lang.Symbol) []string {
	rows := []string{}
	for _, s := range syms {
		row, _ := json.Marshal([3]any{s.Name, s.Line, s.EndLine})
		rows = append(rows, string(row))
	}
	slices.Sort(rows)
	return rows
}

func tomlOracleRows(tables [][3]any) []string {
	rows := []string{}
	for _, t := range tables {
		row, _ := json.Marshal(t)
		rows = append(rows, string(row))
	}
	slices.Sort(rows)
	return rows
}

func tomlRead(t *testing.T, r *lang.Reader, p string, src []byte) (lang.Result, string) {
	t.Helper()
	res, err := r.Extract(context.Background(), lang.File{Path: p, Src: src})
	if err != nil || !TOMLTableCandidate(p, res) {
		t.Fatalf("%s: not a candidate: %v %q", p, err, res.Skipped)
	}
	return TOMLTables(context.Background(), res, src)
}

// The record is what calibration/oracles/lang-library/lp2-177/oracle.py printed for testdata/tomltables.
func TestTOMLTableRangesAgreeWithTomllib(t *testing.T) {
	record, err := os.ReadFile("testdata/tomltables/tomllib.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(record)), "\n") {
		var want tomlOracle
		if err := json.Unmarshal([]byte(line), &want); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join("testdata/tomltables", want.Path))
		if err != nil {
			t.Fatal(err)
		}
		got, reason := tomlTableSymbols(src)
		if reason != "" || want.Error != "" || len(want.Bad) != 0 || len(want.Tables) == 0 {
			t.Fatalf("%s: reason %q, oracle %q %v", want.Path, reason, want.Error, want.Bad)
		}
		if g, w := tomlRows(got), tomlOracleRows(want.Tables); !slices.Equal(g, w) {
			t.Errorf("%s:\n got %v\nwant %v", want.Path, g, w)
		}
	}
}

func TestTOMLTablesAt(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	cargo := "[package]\nname = \"x\"\n\n[dependencies]\nserde = \"1\"\nlog = { version = \"1\" }\n\n[dependencies.tokio]\nversion = \"1\"\n"
	for _, c := range []struct {
		path, src string
		line      int
		name      string
		status    Status
	}{
		{"Cargo.toml", cargo, 8, "dependencies.tokio", StatusFound},
		{"Cargo.toml", cargo, 9, "dependencies.tokio", StatusFound},
		{"Cargo.toml", cargo, 6, "dependencies", StatusFound}, // an inline table only names its holder
		{"Cargo.toml", cargo, 2, "x", StatusFound},            // the reader's symbol starts on the header line
		{"data.toml", "a = 1\n[t]\nb = 2\n", 3, "t", StatusFound},
		{"data.toml", "a = 1\n[t]\nb = 2\n", 1, "", StatusNone},
		{"data.toml", "[t]\n[t]\n", 1, "", StatusUnknown},
		{"Cargo.toml", "[package]\nname = \"x\"\n[dependencies]\na = \n", 3, "x", StatusUnknown},
	} {
		got, _ := tomlRead(t, r, c.path, []byte(c.src))
		s, status := NewIndex(got).Enclosing(c.line)
		if status != c.status || status == StatusFound && s.Name != c.name {
			t.Errorf("%s:%d = %q %s, want %q %s", c.path, c.line, s.Name, status, c.name, c.status)
		}
	}
	// A reader symbol that ends before its table does not leave the table out.
	short := lang.Result{Dialect: "cargo", Symbols: []lang.Symbol{{Name: "w", Line: 1, EndLine: 1}}}
	merged, _ := TOMLTables(context.Background(), short, []byte("[t]\nb = 2\n"))
	if s, status := NewIndex(merged).Enclosing(2); status != StatusFound || s.Name != "t" {
		t.Errorf("short reader symbol: line 2 = %q %s", s.Name, status)
	}
	got, reason := tomlRead(t, r, "sub/data.toml", []byte("[t]\nb = 2\n"))
	if reason != "" || len(got.Symbols) != 1 || got.Symbols[0].Kind != "TOMLTable" || got.Symbols[0].Canonical != "section" {
		t.Errorf("symbols %+v, reason %q", got.Symbols, reason)
	}
	for name, src := range map[string]string{"duplicate": "[t]\n[t]\n", "syntax": "[t\n", "deep": "a = " + strings.Repeat("[", 20000)} {
		got, reason := tomlRead(t, r, "data.toml", []byte(src))
		// The Reader's own limits may stop the deep file before the decoder's guard does.
		if reason != TOMLRefused && !(name == "deep" && reason == TOMLUnread) || !got.Incomplete || !slices.Contains(got.Notes, reason) {
			t.Errorf("%s: reason %q, incomplete %v, notes %v", name, reason, got.Incomplete, got.Notes)
		}
	}
}
