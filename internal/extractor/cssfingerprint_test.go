package extractor

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func cssPrints(t *testing.T, e *TSExtractor, src string) map[string]NodeFingerprint {
	t.Helper()
	nodes, out, why, err := e.ExtractDoor("svc", "a.css", []byte(src), DoorWant{Fingerprints: true})
	if err != nil || why != "" || len(out.Fingerprints) != len(nodes) {
		t.Fatalf("%q: why %q err %v, %d of %d", src, why, err, len(out.Fingerprints), len(nodes))
	}
	got := map[string]NodeFingerprint{}
	for i, n := range nodes {
		got[n.Name] = out.Fingerprints[i]
	}
	return got
}

func TestCSSFingerprint(t *testing.T) {
	e, err := NewTSExtractor("css")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	key := func(src, name string) string {
		fp := cssPrints(t, e, src)[name]
		if fp.Body == "" {
			t.Fatalf("%q: %s withheld %q", src, name, fp.Withheld)
		}
		return fp.Signature + fp.Body + fp.Context
	}
	for _, c := range []struct {
		name, a, b string
		same       bool
	}{
		{".a", ".a{color:red;width:calc(1px - 2px)}", "/* n */\n.a {\n  color : red ;\n  width: calc( 1px - 2px ) /* m */;\n}\n", true},
		{".a > .b", ".a > .b{margin:0 !important}", ".a > .b {\n\tmargin: 0!important;\n}", true},
		{"--x", ":root{--x:1px}", ":root {\n  --x : 1px;\n}", true},
		{".a", "@media (min-width:1px){.a{x:y}}", "@media (min-width: 1px) {\n .a { x: y }\n}", true},
		{".a", ".a{color:red}", ".a{color:blue}", false},
		{".a", ".a{width:calc(1px - 2px)}", ".a{width:calc(1px -2px)}", false},
		{".a", ".a{x:y}", "@media print{.a{x:y}}", false},
		{".a", "@layer one{.a{x:y}}", "@layer two{.a{x:y}}", false},
		{".a", "@supports (x:y){.a{x:y}}", "@supports (x:z){.a{x:y}}", false},
		{".a", ".a{& .b{x:y}}", ".a{&.b{x:y}}", false},
		{".a", ".a{& :hover{x:y}}", ".a{&:hover{x:y}}", false},
		{".a", `.a{content:"a  b"}`, `.a{content:"a b"}`, false},
		{".a", ".a{b:url(a//b)}", ".a{b:url(a//c)}", false},
		{".a", ".a{margin:1px 2px}", ".a{margin:1px/**/2px}", false},
		{"--x", ":root{--x:1px}", ".t{--x:1px}", false},
		{"--x", ":root{--x:1px}", ":root{--x:2px}", false},
	} {
		if got := key(c.a, c.name) == key(c.b, c.name); got != c.same {
			t.Errorf("%q and %q: same %v", c.a, c.b, got)
		}
	}
	if one, two := cssPrints(t, e, ".a, .b{x:y}"), cssPrints(t, e, ".a,.c{x:y}"); one[".a"].Signature != two[".a"].Signature || one[".a"].Signature == one[".b"].Signature {
		t.Error("a list member does not have its own signature")
	}
}

func TestCSSFingerprintLostRule(t *testing.T) {
	const src = "@keyframes k{0%{x:y}}\n@media print{.a{x:y}}\n"
	module := &tsDef{kind: "CSSModule"}
	read := readCSSFacts([]byte(src))
	read.claim([]*tsDef{module, {kind: "CSSSelector", start: uint32(strings.Index(src, ".a"))}}, nil)
	if got := cssFingerprint(read, module).Withheld; got != WithheldNoExactNode {
		t.Errorf("every rule has a symbol: %q", got)
	}
	for _, src := range []string{".a{x:y}", ":root{--a:1}"} {
		lost := readCSSFacts([]byte(src))
		lost.claim([]*tsDef{module}, nil)
		if got := cssFingerprint(lost, module).Withheld; got != WithheldUnreadCSSFile {
			t.Errorf("%q without its symbol: %q", src, got)
		}
	}
}

func TestCSSFingerprintWithholds(t *testing.T) {
	for _, src := range []string{".a{x:\"y}", ".a{x:y} /* open", ".a{x:y", ".a{x:y}}"} {
		if f := readCSSFacts([]byte(src)); f.ok {
			t.Errorf("read %q", src)
		}
	}
	f := readCSSFacts([]byte(".a{x:y // z\n}.b{x:y}"))
	for _, c := range []struct {
		start, end int
		read       bool
	}{{0, 13, false}, {13, 20, true}} {
		fp := cssFingerprint(f, &tsDef{kind: "CSSSelector", start: uint32(c.start), end: uint32(c.end), nameStart: uint32(c.start)})
		if (fp.Body != "") != c.read {
			t.Errorf("offset %d: body %q withheld %q", c.start, fp.Body, fp.Withheld)
		}
	}
}

// testdata/css_fingerprint/postcss.json holds seeded edits and whether postcss
// 8.5.35 reads a changed declaration in the edited rule or custom property
// (calibration/oracles/lang-library/lp2-155/record.js).
func TestCSSFingerprintAgreesWithPostCSS(t *testing.T) {
	dir := filepath.Join("testdata", "css_fingerprint")
	raw, err := os.ReadFile(filepath.Join(dir, "postcss.json"))
	if err != nil {
		t.Fatal(err)
	}
	var recorded map[string][][]any
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatal(err)
	}
	type pair struct {
		File, Ins       string
		Start, At, Del  int
		Custom, Changed bool
	}
	var pairs []pair
	for _, file := range slices.Sorted(maps.Keys(recorded)) {
		for _, r := range recorded[file] {
			n := func(i int) int { return int(r[i].(float64)) }
			pairs = append(pairs, pair{file, r[4].(string), n(0), n(2), n(3), n(1) == 1, n(5) == 1})
		}
	}
	e, err := NewTSExtractor("css")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	// The values of every symbol of kind that starts at offset at.
	read := func(src string, at int, custom bool) (got []string) {
		nodes, out, _, err := e.ExtractDoor("svc", "a.css", []byte(src), DoorWant{Fingerprints: true})
		if err != nil {
			t.Fatal(err)
		}
		for i, fp := range out.Fingerprints {
			if fp.Node != nil && fp.Node.StartByte == at && (nodes[i].Kind == "CSSCustomProperty") == custom {
				got = append(got, fp.Signature+fp.Body+fp.Context)
			}
		}
		return got
	}
	sources, before := map[string]string{}, map[string][]string{}
	var changed, kept, layout, layoutKept int
	for _, p := range pairs {
		src, ok := sources[p.File]
		if !ok {
			b, err := os.ReadFile(filepath.Join(dir, p.File))
			if err != nil {
				t.Fatal(err)
			}
			src = string(b)
			sources[p.File] = src
		}
		start := p.Start
		if p.At < start {
			start -= len(p.Ins) - p.Del
		}
		key := fmt.Sprint(p.File, start, p.Custom)
		old, ok := before[key]
		if !ok {
			old = read(src, start, p.Custom)
			if len(old) == 0 {
				t.Fatalf("%s offset %d: no fingerprint", p.File, start)
			}
			before[key] = old
		}
		same := slices.Equal(old, read(src[:p.At]+p.Ins+src[p.At+p.Del:], p.Start, p.Custom))
		if p.Changed {
			changed++
			if same {
				kept++
				t.Errorf("%s: changed declaration at %d keeps the fingerprint", p.File, p.At)
			}
		} else {
			layout++
			if same {
				layoutKept++
			} else {
				t.Logf("%s: layout edit at %d changes the fingerprint", p.File, p.At)
			}
		}
	}
	t.Logf("%d edits: %d of %d changed kept, %d of %d layout kept", len(pairs), kept, changed, layoutKept, layout)
	if len(pairs) < 1000 || changed == 0 || layout == 0 || float64(layoutKept) < 0.99*float64(layout) {
		t.Errorf("%d edits, %d changed, layout kept %d of %d", len(pairs), changed, layoutKept, layout)
	}
}
