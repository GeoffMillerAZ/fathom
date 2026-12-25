package view

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"testing/fstest"
)

func TestSQLOccurrencesMatchSpelling(t *testing.T) {
	const src = "-- users here\n/* a /* Users */ b */\nCREATE TABLE Users (id int, \"users\" text, \"Users\" text);\n" +
		"SELECT 'users', E'a\\'users', $1 FROM public . USERS;\n\\connect users\n" +
		"CREATE FUNCTION f() RETURNS int AS $body$ select * from Users $body$ LANGUAGE sql;\n"
	got, reason := readSQLOccurrences([]byte(src), "users")
	if reason != "" {
		t.Fatal(reason)
	}
	if texts := sqlTexts(src, got); !slices.Equal(texts, []string{"Users", `"users"`, "USERS"}) {
		t.Fatalf("ranges %q", texts)
	}
	if got.CommentMatches != 2 || got.StringMatches != 2 {
		t.Fatalf("comments %d, strings %d", got.CommentMatches, got.StringMatches)
	}
	if len(got.Unknown) != 1 || got.Unknown[0].Reason != "routine-body" ||
		src[got.Unknown[0].Range.StartByte:got.Unknown[0].Range.EndByte] != "Users" {
		t.Fatalf("unknown %+v", got.Unknown)
	}
}

func TestSQLOccurrencesKeywordsAndDottedNames(t *testing.T) {
	const src = "SELECT \"order\", t.order, name, position FROM public./*x*/Order, \"public\".\"order\", other.order;\n"
	for name, want := range map[string]struct {
		ranges  []string
		unknown int
	}{
		"order":        {[]string{`"order"`, `"order"`}, 3},
		"name":         {[]string{"name"}, 0},
		"position":     {nil, 1},
		"public.order": {[]string{"public./*x*/Order", `"public"."order"`}, 0},
	} {
		got, reason := readSQLOccurrences([]byte(src), name)
		if reason != "" {
			t.Fatal(reason)
		}
		if texts := sqlTexts(src, got); !slices.Equal(texts, want.ranges) || len(got.Unknown) != want.unknown {
			t.Errorf("%s: ranges %q, unknown %+v", name, texts, got.Unknown)
		}
	}
}

func TestSQLOccurrencesDottedNameInABody(t *testing.T) {
	for body, want := range map[string]int{
		`select * from public.users`: 1, `select * from "public"."users"`: 1, `select * from public . /* x */ Users`: 1,
		`set search_path = public; select * from users`: 1, `select * from users`: 0, `select * from public.other`: 0,
	} {
		src := "DO $$ " + body + " $$;"
		got, reason := readSQLOccurrences([]byte(src), "public.users")
		if reason != "" {
			t.Fatal(reason)
		}
		if len(got.Ranges) != 0 || len(got.Unknown) != want {
			t.Errorf("%q: ranges %v, unknown %+v", body, got.Ranges, got.Unknown)
		}
		for _, unknown := range got.Unknown {
			if text := src[unknown.Range.StartByte:unknown.Range.EndByte]; asciiLower(text) != "users" || unknown.Reason != "routine-body" {
				t.Errorf("%q: unknown %q %s", body, text, unknown.Reason)
			}
		}
	}
}

func TestSQLOccurrencesSkips(t *testing.T) {
	for src, want := range map[string]string{
		"SELECT 'open": "unreadable", "/* /* */": "unreadable", `SELECT "open`: "unreadable", "DO $a$ x $b$": "unreadable",
		`SELECT ""`: "unreadable", "SELECT 1abc": "unreadable", `SELECT a \g`: "unreadable",
		"SELECT `a` FROM t": "other-dialect", "CREATE TABLE [dbo].[t] (a int)": "other-dialect", "SELECT a, [b]": "other-dialect",
		`SELECT U&"d\0061"`: "unicode-escape-identifier", "COPY t FROM stdin;\n1\n\\.\n": "copy-data",
		"SELECT ARRAY[[1],[2]], a[1], b[1][2], '{}'::int[], c [ ] , (d)[1], $1[2], 1.5e3, 0x1F, $, `": "other-dialect",
		"SELECT ARRAY[[1],[2]], a[1], b[1][2], '{}'::int[], c [ ], (d)[1], $1[2], 1.5e3, 0x1F":        "",
	} {
		if _, reason := readSQLOccurrences([]byte(src), "a"); reason != want {
			t.Errorf("%q: %q, want %q", src, reason, want)
		}
	}
}

func TestSQLOccurrencesInATree(t *testing.T) {
	got := ReadOccurrences(context.Background(), fstest.MapFS{"m/1.sql": {Data: []byte("DROP TABLE a.b;\n")}}, "a.b", TreeOptions{})
	if len(got.Files) != 1 || got.Files[0].Dialect != "sql" || len(got.Files[0].Ranges) != 1 || len(got.Skipped) != 0 {
		t.Fatalf("%+v", got)
	}
}

func sqlTexts(src string, got *OccurrenceResult) []string {
	var out []string
	for _, at := range got.Ranges {
		out = append(out, src[at.StartByte:at.EndByte])
	}
	return out
}

// TestSQLOccurrencesAgreeWithScanner compares every identifier range of each
// file the libpg_query scanner accepts. The rows come from
// calibration/oracles/lang-library/lp2-159/scan.go.
func TestSQLOccurrencesAgreeWithScanner(t *testing.T) {
	manifest := os.Getenv("FATHOM_LP2159_INPUT")
	if manifest == "" {
		t.Skip("set FATHOM_LP2159_INPUT to the scanner rows")
	}
	file, err := os.Open(manifest)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows := bufio.NewScanner(file)
	rows.Buffer(make([]byte, 64<<10), 64<<20)
	var files, accepted, read, exact, ranges int
	skips := map[string]int{}
	for rows.Scan() {
		var input struct {
			Path     string
			Source   []byte
			Accepted bool
			Names    [][2]int
		}
		if err := json.Unmarshal(rows.Bytes(), &input); err != nil {
			t.Fatal(err)
		}
		files++
		got, reason := scanSQL(input.Source)
		if reason != "" {
			skips[reason]++
			t.Logf("skip %s: %s", input.Path, reason)
			continue
		}
		read++
		if !input.Accepted {
			t.Logf("read, scanner refused: %s", input.Path)
			continue
		}
		accepted++
		var names [][2]int
		for _, word := range got.words {
			if word.quoted || !sqlKeywords[asciiLower(string(input.Source[word.start:word.end]))] {
				names = append(names, [2]int{word.start, word.end})
			}
		}
		if slices.Equal(names, input.Names) {
			exact++
			ranges += len(names)
			continue
		}
		t.Errorf("%s: missing %v, extra %v", input.Path, spanTexts(input.Source, input.Names, names), spanTexts(input.Source, names, input.Names))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("files %d, read %d, compared %d, exact %d, ranges %d, skips %v", files, read, accepted, exact, ranges, skips)
	if accepted < 300 || float64(accepted) < 0.90*float64(files) || exact != accepted {
		t.Fatalf("below the bar: files %d, read %d, compared %d, exact %d", files, read, accepted, exact)
	}
}
