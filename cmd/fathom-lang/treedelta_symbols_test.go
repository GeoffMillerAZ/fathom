package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestTreeDeltaSymbols(t *testing.T) {
	const fn = "func F() int { return 1 }\n"
	oldRoot := deltaTree(t, map[string]string{"a.go": "file:package a\n\n" + fn, "b.go": "file:package a\n"})
	newRoot := deltaTree(t, map[string]string{"a.go": "file:package a\n", "b.go": "file:package a\n\n" + fn})
	traceRun := func(args ...string) string {
		t.Helper()
		var out, errw bytes.Buffer
		args = append(append([]string{"treedelta"}, args...), oldRoot, newRoot)
		if code := run(context.Background(), args, strings.NewReader(""), &out, &errw); code != 0 {
			t.Fatalf("exit %d: %s", code, errw.String())
		}
		return out.String()
	}
	plain, traced := traceRun(), traceRun("-symbols")
	at := strings.Index(traced, `"symbols"`)
	if at < 0 || strings.Contains(plain, `"symbols"`) {
		t.Fatalf("symbols section:\n%s\n%s", plain, traced)
	}
	report, _ := runTreeDelta(t, oldRoot, newRoot, "-symbols")
	got := report.Symbols
	if got == nil || len(got.Moved) != 1 || got.Moved[0].From.Path != "a.go" || got.Moved[0].To.Path != "b.go" ||
		len(got.Unknown)+len(got.Unread) != 0 {
		t.Fatalf("symbols: %+v", got)
	}
	if strings.Contains(traced, "return") || traceRun("-symbols") != traced {
		t.Fatalf("output holds text or differs on rerun:\n%s", traced)
	}
}

func TestTreeDeltaSymbolsRenamed(t *testing.T) {
	const body = "(x int) int {\n\ty := x * 3\n\tif y > 10 {\n\t\ty = y - x\n\t}\n\treturn y + x\n}\n"
	oldRoot := deltaTree(t, map[string]string{"a.go": "file:package a\n\nfunc F" + body})
	newRoot := deltaTree(t, map[string]string{"a.go": "file:package a\n\nfunc G" + body})
	report, _ := runTreeDelta(t, oldRoot, newRoot, "-symbols")
	got := report.Symbols
	if got == nil || len(got.Renamed) != 1 || got.Renamed[0].From.Identity.Name != "F" || got.Renamed[0].To.Identity.Name != "G" ||
		len(got.Unknown)+len(got.Moved) != 0 {
		t.Fatalf("symbols: %+v", got)
	}
}
