package extractor

import (
	"bytes"
	"strings"
	"testing"
)

func TestCPPReportedDirectiveEnd(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		lastLine     int
	}{
		{
			name: "raw string",
			source: strings.Join([]string{
				"#define M /* first",
				`second */ R"(raw`,
				`text)" "tail"`,
				"int after;",
			}, "\n"),
			lastLine: 3,
		},
		{
			name: "spliced comment closer",
			source: strings.Join([]string{
				"#define M (1) /* first",
				`*\`,
				`/ \`,
				`+ 3 \`,
				"+ 4",
				"int after; /* a different comment",
				"*/",
			}, "\n"),
			lastLine: 5,
		},
		{
			name: "horizontal whitespace before newline",
			source: strings.Join([]string{
				"#define M /* first",
				`second */ \`,
				"1 \\ \t",
				"+ 4",
				"int after;",
			}, "\n"),
			lastLine: 4,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, newline := range []string{"\n", "\r\n"} {
				src := []byte(strings.ReplaceAll(tc.source, "\n", newline))
				end := continuedDirectiveEnd(src, 0)
				if got := 1 + bytes.Count(src[:end], []byte{'\n'}); got != tc.lastLine {
					t.Errorf("newline %q: directive end = %d, want %d", newline, got, tc.lastLine)
				}
			}
		})
	}
}
