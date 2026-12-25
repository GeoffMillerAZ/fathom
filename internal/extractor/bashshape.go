package extractor

import (
	"bytes"
	"cmp"
	"slices"
	"strings"
)

// readBashShape replaces the grammar's functions with those of the command
// reader, which follows bash where the grammar runs one function into the
// next. A script that reader rejects or cannot decide keeps the grammar's, with
// no span fingerprint, and the reason is returned. A reserved word is never a
// call.
func readBashShape(src []byte, kinds map[string]tsDefKind, defs []*tsDef, calls []tsCallSite) ([]*tsDef, []tsCallSite, string) {
	calls = slices.DeleteFunc(calls, func(c tsCallSite) bool {
		return slices.Contains(bashOpeners, c.text) || slices.Contains(bashClosers, c.text)
	})
	kind := kinds["function"]
	reason, p := "nul-byte", newBashParser(src)
	if bytes.IndexByte(src, 0) < 0 {
		report, unknown := p.script()
		if reason = unknown; reason == "" && report.Count > 0 {
			reason = "syntax-error"
		}
	}
	if reason != "" {
		for _, d := range defs {
			d.unproven = d.kind == kind.Kind
		}
		return defs, calls, "shell-functions-unknown (" + reason + "), function list and line ranges not proven"
	}
	defs = slices.DeleteFunc(defs, func(d *tsDef) bool { return d.kind == kind.Kind })
	line := func(at int) int { return 1 + bytes.Count(src[:at], []byte("\n")) }
	for _, f := range p.funcs {
		name := string(src[f.name:f.nameEnd])
		if strings.ContainsAny(name, "$`'\"\\") {
			continue
		}
		defs = append(defs, &tsDef{
			kind: kind.Kind, container: kind.Container, callable: kind.Callable, signed: kind.Signed,
			name: name, start: uint32(f.start), end: uint32(f.end), line: line(f.name), defLine: line(f.start),
			bodyStart: uint32(f.body), hasBody: true, parent: -1, nameStart: uint32(f.name),
		})
	}
	slices.SortStableFunc(defs, func(a, b *tsDef) int { return cmp.Compare(a.start, b.start) })
	return defs, calls, ""
}
