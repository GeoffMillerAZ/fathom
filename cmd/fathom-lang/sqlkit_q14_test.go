package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSQLKitQ14IdenticalGoBodies(t *testing.T) {
	root := t.TempDir()
	// Braces, sink, parentheses and 23 arguments with separators: 50 tokens.
	body50 := "sink(" + strings.Repeat("0,", 22) + "0)"
	// 22 arguments and one unary operator: 49 tokens.
	body49 := "sink(+" + strings.Repeat("0,", 21) + "0)"
	src := "package p\n" +
		"func init() {" + body50 + "}\n" +
		"func init() { /* comment */\n" + body50 + "\n}\n" +
		"func ShortA() {" + body49 + "}\n" +
		"func ShortB() {" + body49 + "}\n" +
		"func Different() {" + strings.Replace(body50, "0", "1", 1) + "}\n"
	if err := os.WriteFile(filepath.Join(root, "p.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	jsonl, errw, code := runCmd(t, "extract", "-rows", "-root", root, "p.go")
	if code != 0 {
		t.Fatalf("extract -rows exit %d: %s", code, errw)
	}
	inProc, errw, code := runCmd(t, "extract", "-rows", "-in-process", "-root", root, "p.go")
	if code != 0 || inProc != jsonl {
		t.Fatalf("in-process and supervised rows differ, exit %d: %s", code, errw)
	}
	if !strings.Contains(kitScript("duckdb", "rows.jsonl"), "CREATE VIEW q14_identical_go_bodies") {
		t.Error("missing Q14 from DuckDB kit")
	}
	for _, engine := range kitEngines {
		t.Run(engine, func(t *testing.T) {
			if engine == "duckdb" {
				requireKitDuckDB(t)
			}
			check := func(name, data string, want ...string) {
				t.Helper()
				query := loadKitQuery(t, engine, data)
				got := query("SELECT path, i, body_token_count, member_count, lower_bound FROM q14_identical_go_bodies ORDER BY path, i")
				if !slices.Equal(got, want) {
					t.Errorf("%s: got %v, want %v", name, got, want)
				}
			}
			check("reload", jsonl+strings.TrimSpace(jsonl), "p.go|0|50|2|0", "p.go|1|50|2|0")
			check("legacy", strings.ReplaceAll(jsonl, `,"body_token_count":50`, ""))
			check("non-Go", strings.ReplaceAll(jsonl, `"dialect":"go"`, `"dialect":"python"`))
			check("conflict", jsonl+strings.Replace(jsonl, `"name":"init"`, `"name":"conflict"`, 1))
			lower := []string{"p.go|0|50|2|1", "p.go|1|50|2|1"}
			check("incomplete", strings.Replace(jsonl, `"incomplete":false`, `"incomplete":true`, 1), lower...)
			check("mixed", strings.Replace(jsonl, `,"body_token_count":49`, "", 1), lower...)
			for _, count := range []string{`"50"`, "50.1", "0", "-1", "null", "9223372036854775808"} {
				check(count, strings.ReplaceAll(jsonl, `"body_token_count":49`, `"body_token_count":`+count), lower...)
			}
		})
	}
}

// TestSQLKitQ14Corpus compares every column with a Go grouping of an
// unmodified, complete development export. The scanner comparison for the
// underlying fingerprints is a separate LX-49a measurement.
func TestSQLKitQ14Corpus(t *testing.T) {
	file := os.Getenv("FATHOM_LX49_GO_ROWS")
	if file == "" {
		t.Skip("set FATHOM_LX49_GO_ROWS to a pinned Go subject's extract -rows file")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		Row, Path, Dialect, Key, Skipped string
		I                                int
		Incomplete                       bool
		HasResult                        bool   `json:"has_result"`
		Fingerprint                      string `json:"body_fingerprint"`
		Tokens                           int    `json:"body_token_count"`
	}
	type group struct {
		hash   string
		tokens int
	}
	members := map[group][]row{}
	jsonl := string(data)
	for line := range strings.SplitSeq(strings.TrimSuffix(jsonl, "\n"), "\n") {
		var r row
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		switch r.Row {
		case "file":
			if r.Dialect != "go" || r.Incomplete || r.Skipped != "" || !r.HasResult {
				t.Fatalf("need a complete Go export: %s", line)
			}
		case "symbol":
			if r.Fingerprint != "" && r.Tokens >= 50 {
				g := group{r.Fingerprint, r.Tokens}
				members[g] = append(members[g], r)
			}
		}
	}
	var want []string
	groups := 0
	for g, rows := range members {
		if len(rows) < 2 {
			continue
		}
		groups++
		for _, r := range rows {
			want = append(want, fmt.Sprintf("%s|%d|%s|%s|%d|%d|0", r.Path, r.I, r.Key, g.hash, g.tokens, len(rows)))
		}
	}
	if len(want) < 5 {
		t.Fatalf("B3 needs at least 5 expected rows, got %d", len(want))
	}
	slices.Sort(want)
	for _, engine := range kitEngines {
		t.Run(engine, func(t *testing.T) {
			if engine == "duckdb" {
				requireKitDuckDB(t)
			}
			query := loadKitQuery(t, engine, jsonl)
			got := query(`SELECT path, i, "key", body_fingerprint, body_token_count, member_count, lower_bound FROM q14_identical_go_bodies`)
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Fatalf("Q14 differs from the Go grouping (%d vs %d members)", len(got), len(want))
			}
			t.Logf("B3 %s Q14: %d groups, %d members equal", engine, groups, len(got))
		})
	}
}
