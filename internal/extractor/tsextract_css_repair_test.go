package extractor

import (
	"slices"
	"strings"
	"testing"
)

func cssRead(t *testing.T, path, src string) (names []string, why string) {
	t.Helper()
	name := "css"
	if path != "a.css" {
		name = "html"
	}
	e, err := NewTSExtractor(name)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	nodes, why, err := e.extractReport("svc", path, []byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		if n.Kind == "CSSSelector" || n.Kind == "CSSCustomProperty" || n.Kind == "CSSKeyframes" {
			names = append(names, n.Name)
		}
	}
	slices.Sort(names)
	return names, why
}

func TestCSSRepairKeepsOffsets(t *testing.T) {
	for _, src := range []string{
		".a { color: red;; }\n",
		".a {; color: red }\n",
		"@media (400px <= width) {\n .a { color: red } }\n",
		"@media(width<\n400px) { .a { color: red } }\n",
		"@container card (min-width: 1px) { .a { color: red } }\n",
		"<p>\n.a { color: {{ .c }}; }\n",
	} {
		texts := cssRepairTexts([]byte(src))
		if len(texts) != 1 || len(texts[0]) != len(src) {
			t.Fatalf("%q: texts = %q", src, texts)
		}
		for i := range src {
			if (src[i] == '\n') != (texts[0][i] == '\n') {
				t.Fatalf("%q: line moved: %q", src, texts[0])
			}
		}
	}
	for _, src := range []string{
		".a { color: red; }\n",
		".a { b: c };\n.d {}\n",
		".a::after { content: \";; {{ x }}\" } /* ;; {{ y }} */\n",
		".a {{ color: red }}\n",
		".a {{ color: red; }}\n",
		"@media (min-width: 1px) { .a {} }\n",
		"@container (width > 1px) { .a {} }\n",
		"@media (width < 1px { .a {} }\n",
	} {
		if texts := cssRepairTexts([]byte(src)); texts != nil {
			t.Errorf("%q: rewritten to %q", src, texts[0])
		}
	}
}

func TestCSSStraySemicolonReadsComplete(t *testing.T) {
	for _, c := range []struct{ name, extra, plain string }{
		{"doubled", ".a { color: red;; }\n", ".a { color: red; }\n"},
		{"tripled", ".a { color: red;;; }\n.b {}\n", ".a { color: red; }\n.b {}\n"},
		{"spaced", ".a { color: red; /* c */ ; top: 0 }\n", ".a { color: red; top: 0 }\n"},
		{"opening", ".a {; color: red; }\n", ".a { color: red; }\n"},
		{"nested", "@media print {; .a { color: red } }\n", "@media print { .a { color: red } }\n"},
		{"custom property", ":root { --x: 1;; --y: 2; }\n", ":root { --x: 1; --y: 2; }\n"},
		{"range", "@media (400px <= width) { .a {} }\n", "@media print { .a {} }\n"},
		{"range both", "@media screen and (1px < width < 9px) { .a {} }\n", "@media print { .a {} }\n"},
		{"range tight", "@media(width>=1px){.a{}}\n", "@media print{.a{}}\n"},
		{"named container", "@container card (min-width: 400px) { .a {} }\n", "@media print { .a {} }\n"},
		{"named container range", "@container side-bar (width > 40em) { .a {} }\n", "@media print { .a {} }\n"},
		{"tailwind", "@theme {\n --c: red;;\n}\n@media (1px <= width) { .a {;} }\n", "@theme {\n --c: red;\n}\n@media print { .a {} }\n"},
	} {
		got, why := cssRead(t, "a.css", c.extra)
		want, _ := cssRead(t, "a.css", c.plain)
		if why != "" || len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("%s: why %q, names %v, want %v", c.name, why, got, want)
		}
	}
	for name, src := range map[string]string{
		"between rules": ".a { color: red };\n.b {}\n",
		"unclosed":      ".a { color: red;;\n",
		"stray closer":  ".a {} }\n.b {}\n",
		"open prelude":  "@media (width < 1px { .a {} }\n",
		"double brace":  ".a {{ color: red; }}\n",
	} {
		if _, why := cssRead(t, "a.css", src); why != cssSyntaxErrors {
			t.Errorf("%s: read clean", name)
		}
	}
}

func TestCSSTemplateStyleReadsComplete(t *testing.T) {
	for name, style := range map[string]string{
		"whole sheet": "{{ .css }}",
		"beside":      "{{ .css }}\n.a { color: red }",
		"value":       ".a { color: {{ .c }}; }",
		"value last":  ".a { color: {{ .c }} }",
		"unit":        ".a { width: {{ .w }}px; }",
		"block":       "{{ if .dark }}\n.a { color: red }\n{{ else }}\n.a { color: blue }\n{{ end }}",
		"declaration": ".a { {{ .decl }}; top: 0 }",
		"trimmed":     ".a { top: 0 }\n{{- /* }} */ -}}\n{{ range $i, $v := .l }}{{ end }}",
	} {
		if _, why := cssRead(t, "a.html", "<html><style>\n"+style+"\n</style></html>\n"); why != "" {
			t.Errorf("%s: %s", name, why)
		}
	}
	// An action that is part of a name leaves no name to report: the read is
	// unknown, and no template text reaches a name or a call.
	for name, style := range map[string]string{
		"class suffix":          ".btn-{{ .v }} { top: 0 }",
		"class prefix":          ".{{ .p }}card { top: 0 }",
		"compound":              ".a{{ if .x }}.on{{ end }} { top: 0 }",
		"descendant":            ".a {{ .x }} { top: 0 }",
		"leading":               "{{ .tag }} .on { top: 0 }",
		"string":                ".c[title=\"{{ .t }}\"] { top: 0;; }",
		"keyframes":             "@keyframes k-{{ .n }} { from { top: 0 } }",
		"custom property":       ":root { --x-{{ .n }}: 1; }",
		"var reference":         ".z { top: var(--x-{{ .n }}) }",
		"animation":             ".z { animation: k-{{ .n }} 1s }",
		"comment in the action": ".a{{ /* c */ }} { top: 0 }",
	} {
		src := []byte("<html><style>\n.ok { top: 0 }\n" + style + "\n</style></html>\n")
		e, err := NewTSExtractor("html")
		if err != nil {
			t.Fatal(err)
		}
		nodes, why, err := e.extractReport("svc", "a.html", src, nil)
		e.Close()
		if err != nil {
			t.Fatal(err)
		}
		if why != cssTemplatedName {
			t.Errorf("%s: why %q", name, why)
		}
		ok := false
		for _, n := range nodes {
			ok = ok || n.Name == ".ok"
			for _, s := range append([]string{n.Name}, n.Calls...) {
				if strings.Contains(s, "{{") || slices.Contains([]string{".btn-", "card", ".a", ".on", "k-", "--x-"}, s) {
					t.Errorf("%s: reported %q", name, s)
				}
			}
		}
		if !ok {
			t.Errorf("%s: .ok is gone", name)
		}
	}
}

// Two trees of a large stylesheet pass the grammar module's memory limit, and
// the read then had no symbol at all.
func TestCSSRepairLargeFileKeepsSymbols(t *testing.T) {
	const rules = 10000
	src := "@container grid (min-width: 1px) { .g {} }\n" +
		strings.Repeat(".a-b > .c:hover { margin: 0 auto; color: var(--d, #fff) }\n", rules) + ".e { color: red };\n.f {}\n"
	names, why := cssRead(t, "a.css", src)
	if why != cssSyntaxErrors || len(names) < rules {
		t.Fatalf("why %q, %d names", why, len(names))
	}
}
