package main

import (
	"bytes"
	"encoding/csv"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const kitDuckDBPin = "v1.4.4 (Andium) 6ddac802ff"

func requireKitDuckDB(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("duckdb"); err != nil {
		t.Skip("DuckDB CLI is not installed")
	}
	version, err := exec.Command("duckdb", "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(version)); got != kitDuckDBPin {
		t.Skipf("LX-49 needs %s, found %s", kitDuckDBPin, got)
	}
	t.Logf("DuckDB %s", kitDuckDBPin)
}

// loadKitQuery uses the embedded SQLite driver or the external DuckDB CLI.
// Both return queryRows' column separator and NULL marker.
func loadKitQuery(t *testing.T, engine, jsonl string) func(string) []string {
	t.Helper()
	if engine == "sqlite" {
		db := openKit(t, jsonl)
		return func(query string) []string { return queryRows(t, db, query) }
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "rows input.jsonl")
	if err := os.WriteFile(file, []byte(jsonl), 0o600); err != nil {
		t.Fatal(err)
	}
	return func(query string) []string {
		t.Helper()
		cmd := exec.Command("duckdb", "-init", os.DevNull, "-batch", "-bail", "-csv", "-noheader", "-separator", "|", "-nullvalue", "-")
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader("SET threads=2;\n" + kitScript(engine, file) + query + ";\n")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, err := cmd.Output()
		if err != nil {
			t.Fatalf("duckdb: %v: %s", err, stderr.String())
		}
		reader := csv.NewReader(bytes.NewReader(b))
		reader.Comma = '|'
		records, err := reader.ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, row := range records {
			out = append(out, strings.Join(row, "|"))
		}
		return out
	}
}

// Q12 and Q13 need a nonempty reason population. Exercise the actual
// readers, including two occurrences of the same reason, a parse failure,
// a skip, a read error and clean files which must not enter the result.
func TestSQLKitUnresolvedAndStatus(t *testing.T) {
	root := t.TempDir()
	args := []string{"extract", "-rows", "-root", root}
	add := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		args = append(args, name)
	}
	project := func(name, refs string) {
		add(name+".csproj", `<Project Sdk="Microsoft.NET.Sdk"><ItemGroup>`+refs+`</ItemGroup></Project>`)
	}
	project("conditional", `<ProjectReference Include="dep.csproj" Condition="'$(X)' == '1'"/>`)
	project("expression", `<ProjectReference Include="$(Root)/lib.csproj"/>`)
	project("removed", `<ProjectReference Include="old.csproj"/><ProjectReference Remove="old.csproj"/>`)
	project("wildcard", `<ProjectReference Include="libs/**/*.csproj"/><ProjectReference Include="other/*.csproj"/>`)
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		project(name, `<ProjectReference Include="known.csproj"/>`)
	}
	add("err.bzl", "http_archive(\n")
	add("blob.bin", "\x00\x01\x00")
	jsonl, errw, code := runCmd(t, append(args, "gone.go")...)
	if code != 1 {
		t.Fatalf("missing file: expected exit 1, got %d: %s", code, errw)
	}
	for _, engine := range kitEngines {
		t.Run(engine, func(t *testing.T) {
			if engine == "duckdb" {
				requireKitDuckDB(t)
			}
			query := loadKitQuery(t, engine, jsonl)
			check := func(id, sql string, want []string) {
				t.Helper()
				got := query(sql)
				if !slices.Equal(got, want) {
					t.Errorf("%s: got %q, want %q", id, got, want)
					return
				}
				t.Logf("B3 %s %s: %d rows equal", engine, id, len(got))
			}
			check("Q12", "SELECT reason, unresolved, lower_bound FROM q12_unresolved_by_reason ORDER BY reason", []string{
				"conditional|1|1", "msbuild-expression|1|1", "parse-error|1|1", "removed|1|1", "wildcard|2|1",
			})
			check("Q13", "SELECT path, reader_failed, skipped, unread, unresolved, lower_bound FROM q13_file_status ORDER BY path", []string{
				"blob.bin|0|binary|0|0|0", "conditional.csproj|0||0|1|0", "err.bzl|1||0|1|0",
				"expression.csproj|0||0|1|0", "gone.go|0||1|0|0", "removed.csproj|0||0|1|0", "wildcard.csproj|0||0|2|0",
			})
		})
	}
}
