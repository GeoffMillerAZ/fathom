package main

import (
	"os"
	"path/filepath"
	"reflect"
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
	const query = "SELECT path, i, body_token_count, member_count, lower_bound FROM q14_identical_go_bodies ORDER BY path, i"
	db := openKit(t, jsonl+strings.TrimSpace(jsonl))
	want := []string{"p.go|0|50|2|0", "p.go|1|50|2|0"}
	if got := queryRows(t, db, query); !reflect.DeepEqual(got, want) {
		t.Fatalf("Q14: got %v, want %v", got, want)
	}

	legacy := strings.ReplaceAll(jsonl, `,"body_token_count":50`, "")
	if got := queryRows(t, openKit(t, legacy), query); len(got) != 0 {
		t.Fatalf("legacy rows without counts joined: %v", got)
	}
	other := strings.ReplaceAll(jsonl, `"dialect":"go"`, `"dialect":"python"`)
	if got := queryRows(t, openKit(t, other), query); len(got) != 0 {
		t.Fatalf("non-Go rows joined: %v", got)
	}
	stopped := strings.Replace(jsonl, `"incomplete":false`, `"incomplete":true`, 1)
	if got := queryRows(t, openKit(t, stopped), query); !reflect.DeepEqual(got, []string{"p.go|0|50|2|1", "p.go|1|50|2|1"}) {
		t.Fatalf("Q14 did not disclose the incomplete read: %v", got)
	}
	conflict := jsonl + strings.Replace(jsonl, `"name":"init"`, `"name":"conflict"`, 1)
	if got := queryRows(t, openKit(t, conflict), query); len(got) != 0 {
		t.Fatalf("conflicting identities joined: %v", got)
	}
	mixed := strings.Replace(jsonl, `,"body_token_count":49`, "", 1)
	if got := queryRows(t, openKit(t, mixed), query); !reflect.DeepEqual(got, []string{"p.go|0|50|2|1", "p.go|1|50|2|1"}) {
		t.Fatalf("Q14 did not disclose the omitted legacy body: %v", got)
	}
	if strings.Contains(kitScript("duckdb", "rows.jsonl"), "q14_identical_go_bodies") {
		t.Fatal("Q14 is SQLite-only")
	}
}
