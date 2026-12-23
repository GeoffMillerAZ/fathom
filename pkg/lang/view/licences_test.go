package view_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The tag is split so that no tool reads this file's cases as its own header.
const spdxTag = "SPDX-License-" + "Identifier:"

func readLicences(t *testing.T, files map[string]string) view.LicenceTreeResult {
	t.Helper()
	tree := fstest.MapFS{}
	for name, body := range files {
		tree[name] = &fstest.MapFile{Data: []byte(strings.ReplaceAll(body, "@", spdxTag))}
	}
	return view.ReadLicences(context.Background(), tree, view.TreeOptions{})
}

func expressions(file view.LicenceFile) []string {
	out := []string{}
	for _, e := range file.Expressions {
		if e.State == view.LicenceCustom {
			if e.Expression != "" {
				return []string{"leaked " + e.Expression}
			}
			out = append(out, "custom")
			continue
		}
		out = append(out, e.Expression)
	}
	return out
}

func TestReadLicencesExpressions(t *testing.T) {
	cases := []struct {
		name, body string
		want       []string
	}{
		{"line", "// @ MIT\n", []string{"MIT"}},
		{"block", "/* @ (mit or apache-2.0) and GPL-2.0-only with classpath-exception-2.0 */\n",
			[]string{"(MIT OR Apache-2.0) AND GPL-2.0-only WITH Classpath-exception-2.0"}},
		{"redundant parentheses", "# @ ((MIT)) OR (ISC AND Zlib)\n", []string{"MIT OR ISC AND Zlib"}},
		{"plus", "# @ GPL-2.0+\n# @ Apache-2.0+\n", []string{"GPL-2.0+", "Apache-2.0+"}},
		{"mixed-case operator", "# @ MIT And Apache-2.0\n# @ MIT Or ISC\n# @ MIT and ISC\n", []string{"custom", "custom", "MIT AND ISC"}},
		{"markup and CRLF", "<!-- @ MIT -->\r\n{# @ ISC #}\r\n{/* @ Zlib */}\r\n.. @ 0BSD ]::\r\n * @ X11   *\r\n",
			[]string{"MIT", "ISC", "Zlib", "0BSD", "X11"}},
		{"string literals", `s = "# @ MIT"` + "\n" + `t = "@ Apache-2.0\n"` + "\n" + `u = ("@ ISC");` + "\n",
			[]string{"MIT", "Apache-2.0", "ISC"}},
		{"no space", "# @MIT\n", []string{"MIT"}},
		{"custom", "# @ LicenseRef-private\n# @ MIT some words\n# @ CC0-1.0, MIT\n# @ BSD-3-Clause.\n# @\n# @ MIT WITH ISC\n# @ Classpath-exception-2.0\n# @ MIT\" trailing words\n# @ (MIT\n",
			[]string{"custom", "custom", "custom", "custom", "custom", "custom", "custom", "custom", "custom"}},
		{"ignored regions", "# REUSE-IgnoreStart\n# @ 0BSD\n# REUSE-IgnoreEnd\n# @ MIT\nx REUSE-IgnoreStart @ ISC REUSE-IgnoreEnd\n# REUSE-IgnoreStart\n# @ Zlib\n",
			[]string{"MIT"}},
		{"deep", "# @ " + strings.Repeat("(", 4000) + "MIT" + strings.Repeat(")", 4000) + "\n", []string{"custom"}},
	}
	for _, c := range cases {
		report := readLicences(t, map[string]string{"f": c.body})
		if len(report.Files) != 1 || report.Files[0].State != view.LicenceWritten {
			t.Fatalf("%s: %+v", c.name, report.Files)
		}
		if got := expressions(report.Files[0]); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestReadLicencesStatesAndRanges(t *testing.T) {
	report := readLicences(t, map[string]string{
		"a.bin": "x\x00\n# @ MIT\n",
		"b":     "plain\n// Copyright someone\n",
		"c":     "\r\n/* @ MIT */\r\n",
		"big":   strings.Repeat("x", 5<<20),
		".git":  "@ MIT",
	})
	want := []view.LicenceFile{
		{Path: "a.bin", State: view.LicenceUnknown, Reason: "binary", Expressions: []view.LicenceExpression{}},
		{Path: "b", State: view.LicenceNoneWritten, Expressions: []view.LicenceExpression{}},
		{Path: "big", State: view.LicenceUnknown, Reason: "file-byte-limit", Expressions: []view.LicenceExpression{}},
		{Path: "c", State: view.LicenceWritten},
	}
	if len(report.Files) != len(want) || report.SPDXListVersion != view.SPDXListVersion || report.FilesRead != 3 {
		t.Fatalf("%+v", report)
	}
	span := report.Files[3].Expressions[0].Range
	if span.Line != 2 || span.EndByte-span.StartByte != 3 || span.Col != uint64(len("/* "+spdxTag+" "))+1 {
		t.Errorf("range %+v", span)
	}
	report.Files[3].Expressions = nil
	if !reflect.DeepEqual(report.Files, want) {
		t.Errorf("files %+v", report.Files)
	}
	first, _ := json.Marshal(readLicences(t, map[string]string{"z": "@ MIT", "a": "@ ISC"}))
	second, _ := json.Marshal(readLicences(t, map[string]string{"z": "@ MIT", "a": "@ ISC"}))
	if string(first) != string(second) {
		t.Error("not byte-equal on rerun")
	}
}
