package extractor

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// LX-55b count before build (C1, C2, C4). This harness is test-only: it
// enumerates the written local path operands of the Compose and GitHub
// Actions link rows that a pinned `fathom-lang links` run reported, classes
// each operand by YAML form, and computes a prototype byte range for the
// three closed forms. An opt-in oracle script compares those ranges with a
// second parser (C3). It skips unless FATHOM_LX55B_TREES names a manifest.

type lx55bSubject struct {
	Dialect string `json:"dialect"`
	Subject string `json:"subject"`
	Root    string `json:"root"`
	Links   string `json:"links"`
}

type lx55bOperand struct {
	Dialect  string `json:"dialect"`
	Subject  string `json:"subject"`
	Path     string `json:"path"`
	Edge     string `json:"edge"`
	Role     string `json:"role"`
	Written  bool   `json:"written"`
	Form     string `json:"form,omitempty"`
	Withheld string `json:"withheld,omitempty"`
	Start    int    `json:"start_byte"`
	End      int    `json:"end_byte"`
	YPath    []any  `json:"ypath,omitempty"`
	// Product is the product's own state for the operand (LX-55b build):
	// "range" or the withheld reason, and ReadsBack whether the bytes at the
	// product's range equal the parser's value (B1).
	Product   string `json:"product,omitempty"`
	ReadsBack bool   `json:"reads_back,omitempty"`
	value     string
}

type lx55bLink struct {
	Family string `json:"family"`
	Edge   string `json:"edge"`
	From   struct {
		Path string `json:"path"`
		Key  string `json:"key"`
	} `json:"from"`
	Line     int    `json:"line"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
	Operands []struct {
		Role  string `json:"role"`
		Range *struct {
			Start int `json:"start_byte"`
			End   int `json:"end_byte"`
		} `json:"range"`
		Withheld string `json:"withheld"`
	} `json:"operands"`
}

var lx55bBOM = []byte{0xEF, 0xBB, 0xBF}

// lx55bOffset converts a yaml.v3 one-based line and character column to a
// byte offset by walking the stream from offset 0 (R3a).
func lx55bOffset(src []byte, line, col int) (int, bool) {
	i, l, c := 0, 1, 1
	if bytes.HasPrefix(src, lx55bBOM) {
		i = 3
	}
	for i <= len(src) {
		if l == line && c == col {
			return i, true
		}
		if i == len(src) || l > line {
			return 0, false
		}
		r, size := utf8.DecodeRune(src[i:])
		switch {
		case r == '\r' && i+1 < len(src) && src[i+1] == '\n':
			i, l, c = i+2, l+1, 1
		case r == '\r' || r == '\n' || r == 0x85 || r == 0x2028 || r == 0x2029:
			i, l, c = i+size, l+1, 1
		default:
			i, c = i+size, c+1
		}
	}
	return 0, false
}

func lx55bBreak(src []byte, i int) bool {
	if i >= len(src) {
		return false
	}
	switch {
	case src[i] == '\r' || src[i] == '\n':
		return true
	case src[i] == 0xC2 && i+1 < len(src) && src[i+1] == 0x85:
		return true
	case src[i] == 0xE2 && i+2 < len(src) && src[i+1] == 0x80 && (src[i+2] == 0xA8 || src[i+2] == 0xA9):
		return true
	}
	return false
}

// lx55bRange is the prototype of the closed-form rule (R3b, R4).
func lx55bRange(src []byte, n *yaml.Node, interpolation func(string) bool) (start, end int, form, withheld string) {
	switch {
	case n.Kind == yaml.AliasNode:
		return 0, 0, "", "alias"
	case n.Kind != yaml.ScalarNode:
		return 0, 0, "", "readback"
	case n.Anchor != "" || n.Style&yaml.TaggedStyle != 0:
		return 0, 0, "", "property"
	case n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return 0, 0, "", "block-scalar"
	case interpolation(n.Value):
		return 0, 0, "", "interpolation"
	}
	if !utf8.Valid(src) {
		return 0, 0, "", "readback"
	}
	at, ok := lx55bOffset(src, n.Line, n.Column)
	if !ok || at >= len(src) {
		return 0, 0, "", "readback"
	}
	if src[at] == '!' || src[at] == '&' {
		return 0, 0, "", "property"
	}
	switch {
	case n.Style&yaml.DoubleQuotedStyle != 0:
		if src[at] != '"' {
			return 0, 0, "", "readback"
		}
		for i := at + 1; ; i++ {
			switch {
			case i >= len(src) || lx55bBreak(src, i):
				return 0, 0, "", "multi-line"
			case src[i] == '\\':
				return 0, 0, "", "escape"
			case src[i] == '"':
				if string(src[at+1:i]) != n.Value {
					return 0, 0, "", "readback"
				}
				return at + 1, i, "double", ""
			}
		}
	case n.Style&yaml.SingleQuotedStyle != 0:
		if src[at] != '\'' {
			return 0, 0, "", "readback"
		}
		for i := at + 1; ; i++ {
			switch {
			case i >= len(src) || lx55bBreak(src, i):
				return 0, 0, "", "multi-line"
			case src[i] == '\'' && i+1 < len(src) && src[i+1] == '\'':
				i++
			case src[i] == '\'':
				if strings.ReplaceAll(string(src[at+1:i]), "''", "'") != n.Value {
					return 0, 0, "", "readback"
				}
				return at + 1, i, "single", ""
			}
		}
	}
	end = at + len(n.Value)
	if end <= len(src) && string(src[at:end]) == n.Value && lx55bPlainEnd(src, end) {
		return at, end, "plain", ""
	}
	lineEnd := at
	for lineEnd < len(src) && !lx55bBreak(src, lineEnd) {
		lineEnd++
	}
	text := string(src[at:lineEnd])
	if cut := strings.Index(text, " #"); cut >= 0 {
		text = text[:cut]
	}
	if cut := strings.Index(text, "\t#"); cut >= 0 {
		text = text[:cut]
	}
	text = strings.TrimRight(text, " \t")
	if text != "" && len(n.Value) > len(text) && strings.HasPrefix(n.Value, text) {
		return 0, 0, "", "multi-line"
	}
	return 0, 0, "", "readback"
}

// A plain scalar ends at a break, the end of input, blanks then a comment
// or a break, or a flow indicator (which a block plain scalar would include).
func lx55bPlainEnd(src []byte, i int) bool {
	blanks := false
	for ; i < len(src) && (src[i] == ' ' || src[i] == '\t'); i++ {
		blanks = true
	}
	switch {
	case i >= len(src), lx55bBreak(src, i):
		return true
	case src[i] == '#':
		return blanks
	case src[i] == ',' || src[i] == ']' || src[i] == '}':
		return true
	}
	return false
}

type lx55bSite struct {
	edge, key string
	line      int
	operands  []lx55bOperand
}

func lx55bFollow(n *yaml.Node) *yaml.Node {
	for depth := 0; n != nil && n.Kind == yaml.AliasNode && depth < 64; depth++ {
		n = n.Alias
	}
	return n
}

// lx55bField returns the raw value node of a direct key and whether the
// mapping carries a merge key.
func lx55bField(m *yaml.Node, key string) (value *yaml.Node, merge bool) {
	m = lx55bFollow(m)
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		switch m.Content[i].Value {
		case key:
			value = m.Content[i+1]
		case "<<":
			merge = true
		}
	}
	return value, merge
}

func lx55bWritten(src []byte, role string, n *yaml.Node, ypath []any, interp func(string) bool) lx55bOperand {
	op := lx55bOperand{Role: role, Written: true, YPath: append([]any(nil), ypath...)}
	op.Start, op.End, op.Form, op.Withheld = lx55bRange(src, n, interp)
	if f := lx55bFollow(n); f != nil {
		op.value = f.Value
	}
	return op
}

func lx55bComposeInterp(v string) bool { return strings.Contains(v, "$") }
func lx55bActionsInterp(v string) bool { return strings.Contains(v, "${{") }

func lx55bComposeSites(src []byte) []lx55bSite {
	var doc yaml.Node
	if yaml.Unmarshal(src, &doc) != nil || len(doc.Content) != 1 {
		return nil
	}
	root := lx55bFollow(doc.Content[0])
	var sites []lx55bSite
	if include, _ := lx55bField(root, "include"); include != nil {
		include = lx55bFollow(include)
		if include.Kind == yaml.SequenceNode {
			for i, item := range include.Content {
				base := []any{"include", i}
				if item.Kind == yaml.ScalarNode || item.Kind == yaml.AliasNode {
					sites = append(sites, lx55bSite{edge: "includes", line: item.Line,
						operands: []lx55bOperand{lx55bWritten(src, "path", item, base, lx55bComposeInterp)}})
					continue
				}
				p, _ := lx55bField(item, "path")
				if p == nil {
					continue
				}
				if f := lx55bFollow(p); f.Kind == yaml.SequenceNode {
					for j, q := range f.Content {
						sites = append(sites, lx55bSite{edge: "includes", line: q.Line,
							operands: []lx55bOperand{lx55bWritten(src, "path", q, append(base, "path", j), lx55bComposeInterp)}})
					}
				} else {
					sites = append(sites, lx55bSite{edge: "includes", line: p.Line,
						operands: []lx55bOperand{lx55bWritten(src, "path", p, append(base, "path"), lx55bComposeInterp)}})
				}
			}
		}
	}
	services, _ := lx55bField(root, "services")
	services = lx55bFollow(services)
	if services == nil || services.Kind != yaml.MappingNode {
		return sites
	}
	for i := 0; i+1 < len(services.Content); i += 2 {
		name := services.Content[i].Value
		if name == "<<" {
			continue
		}
		svc := services.Content[i+1]
		base := []any{"services", name}
		if build, _ := lx55bField(svc, "build"); build != nil {
			site := lx55bSite{edge: "build_dockerfile", key: name}
			f := lx55bFollow(build)
			switch {
			case build.Kind == yaml.AliasNode && f != nil && f.Kind == yaml.ScalarNode:
				site.operands = append(site.operands, lx55bOperand{Role: "context", Written: true, Withheld: "alias"},
					lx55bOperand{Role: "dockerfile", Withheld: "not-written"})
			case f != nil && f.Kind == yaml.ScalarNode:
				site.operands = append(site.operands, lx55bWritten(src, "context", build, append(base, "build"), lx55bComposeInterp),
					lx55bOperand{Role: "dockerfile", Withheld: "not-written"})
			case f != nil && f.Kind == yaml.MappingNode:
				if inline, _ := lx55bField(f, "dockerfile_inline"); inline != nil {
					break
				}
				for _, role := range []string{"context", "dockerfile"} {
					v, merge := lx55bField(f, role)
					switch {
					case v != nil:
						site.operands = append(site.operands, lx55bWritten(src, role, v, append(base, "build", role), lx55bComposeInterp))
					case merge:
						site.operands = append(site.operands, lx55bOperand{Role: role, Withheld: "merge"})
					default:
						site.operands = append(site.operands, lx55bOperand{Role: role, Withheld: "not-written"})
					}
				}
			}
			if len(site.operands) > 0 {
				sites = append(sites, site)
			}
		}
		if extends, _ := lx55bField(svc, "extends"); extends != nil {
			site := lx55bSite{edge: "extends", key: name}
			if f := lx55bFollow(extends); f.Kind == yaml.MappingNode {
				v, merge := lx55bField(f, "file")
				switch {
				case v != nil:
					site.operands = append(site.operands, lx55bWritten(src, "path", v, append(base, "extends", "file"), lx55bComposeInterp))
				case merge:
					site.operands = append(site.operands, lx55bOperand{Role: "path", Withheld: "merge"})
				}
			}
			sites = append(sites, site)
		}
	}
	return sites
}

func lx55bActionsSites(src []byte) []lx55bSite {
	var doc yaml.Node
	if yaml.Unmarshal(src, &doc) != nil || len(doc.Content) != 1 {
		return nil
	}
	root := lx55bFollow(doc.Content[0])
	var sites []lx55bSite
	use := func(edge string, n *yaml.Node, ypath []any) {
		f := lx55bFollow(n)
		if f == nil || f.Kind != yaml.ScalarNode {
			return
		}
		v := f.Value
		if !strings.HasPrefix(v, "./") && !strings.HasPrefix(v, "$/") && !strings.HasPrefix(v, ".\\") && !strings.Contains(v, "${{") {
			// A remote value on a link that is not remote (an unreadable
			// action declaration) has no local operand.
			sites = append(sites, lx55bSite{edge: edge, line: n.Line})
			return
		}
		sites = append(sites, lx55bSite{edge: edge, line: n.Line,
			operands: []lx55bOperand{lx55bWritten(src, "path", n, ypath, lx55bActionsInterp)}})
	}
	steps := func(seq *yaml.Node, ypath []any) {
		seq = lx55bFollow(seq)
		if seq == nil || seq.Kind != yaml.SequenceNode {
			return
		}
		for i, step := range seq.Content {
			if u, _ := lx55bField(step, "uses"); u != nil {
				use("uses_action", u, append(append([]any(nil), ypath...), i, "uses"))
			}
		}
	}
	if jobs, _ := lx55bField(root, "jobs"); jobs != nil {
		jobs = lx55bFollow(jobs)
		if jobs.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(jobs.Content); i += 2 {
				name := jobs.Content[i].Value
				if u, _ := lx55bField(jobs.Content[i+1], "uses"); u != nil {
					use("calls_workflow", u, []any{"jobs", name, "uses"})
				}
				s, _ := lx55bField(jobs.Content[i+1], "steps")
				steps(s, []any{"jobs", name, "steps"})
			}
		}
	}
	if runs, _ := lx55bField(root, "runs"); runs != nil {
		s, _ := lx55bField(runs, "steps")
		steps(s, []any{"runs", "steps"})
	}
	return sites
}

func TestLX55bCount(t *testing.T) {
	manifest := os.Getenv("FATHOM_LX55B_TREES")
	if manifest == "" {
		t.Skip("set FATHOM_LX55B_TREES to the LX-55b subject manifest")
	}
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var subjects []lx55bSubject
	if err := json.Unmarshal(raw, &subjects); err != nil {
		t.Fatal(err)
	}
	var all []lx55bOperand
	unmatchedRows, unmatchedSites := map[string]int{}, map[string]int{}
	for _, s := range subjects {
		var out struct {
			Links []lx55bLink `json:"links"`
		}
		data, err := os.ReadFile(s.Links)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatal(err)
		}
		rows := map[string][]lx55bLink{}
		for _, l := range out.Links {
			if l.Family == s.Dialect && l.Reason != "remote" {
				rows[l.From.Path] = append(rows[l.From.Path], l)
			}
		}
		paths := make([]string, 0, len(rows))
		for p := range rows {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			src, err := os.ReadFile(filepath.Join(s.Root, filepath.FromSlash(p)))
			if err != nil {
				t.Fatal(err)
			}
			var sites []lx55bSite
			if s.Dialect == "docker-compose" {
				sites = lx55bComposeSites(src)
			} else {
				sites = lx55bActionsSites(src)
			}
			used := make([]bool, len(sites))
			for _, row := range rows[p] {
				match := -1
				for i, site := range sites {
					if used[i] || site.edge != row.Edge {
						continue
					}
					if site.key != "" && !strings.HasSuffix(row.From.Key, "."+site.key) {
						continue
					}
					if site.key == "" && site.line != row.Line {
						continue
					}
					match = i
					break
				}
				if match < 0 {
					unmatchedRows[s.Dialect+" "+row.Edge]++
					t.Logf("unmatched row %s %s:%d %s", s.Subject, p, row.Line, row.Edge)
					continue
				}
				used[match] = true
				if got, want := len(row.Operands), len(sites[match].operands); got != want {
					t.Errorf("%s %s:%d %s: the product states %d operands, the count %d", s.Subject, p, row.Line, row.Edge, got, want)
				}
				for i, op := range sites[match].operands {
					op.Dialect, op.Subject, op.Path, op.Edge = s.Dialect, s.Subject, p, row.Edge
					if i < len(row.Operands) {
						got := row.Operands[i]
						switch {
						case got.Role != op.Role:
							t.Errorf("%s %s:%d operand %d: role %s, the count %s", s.Subject, p, row.Line, i, got.Role, op.Role)
						case got.Range != nil:
							op.Product = "range"
							text := string(src[got.Range.Start:got.Range.End])
							if op.Form == "single" {
								text = strings.ReplaceAll(text, "''", "'")
							}
							op.ReadsBack = got.Range.End <= len(src) && text == op.value
							if !op.ReadsBack || op.Form == "" || got.Range.Start != op.Start || got.Range.End != op.End {
								t.Errorf("%s %s:%d operand %d: product range [%d,%d) reads %q, the count %s [%d,%d) of %q",
									s.Subject, p, row.Line, i, got.Range.Start, got.Range.End, text, op.Form, op.Start, op.End, op.value)
							}
							op.Start, op.End = got.Range.Start, got.Range.End
						default:
							op.Product = got.Withheld
							if got.Withheld != op.Withheld {
								t.Errorf("%s %s:%d operand %d: product withholds %s, the count %q", s.Subject, p, row.Line, i, got.Withheld, op.Withheld)
							}
						}
					}
					all = append(all, op)
				}
			}
			for i, site := range sites {
				if !used[i] && len(site.operands) > 0 {
					unmatchedSites[s.Dialect+" "+site.edge]++
					t.Logf("site without a row %s %s:%d %s", s.Subject, p, site.line, site.edge)
				}
			}
		}
	}
	all = append(all, lx55bControls(t)...)
	counts := map[string]int{}
	for _, op := range all {
		state := op.Form
		if op.Withheld != "" {
			state = op.Withheld
		}
		written := "not-written"
		if op.Written {
			written = "written"
		}
		counts[strings.Join([]string{op.Dialect, op.Edge, op.Role, written, state, "product=" + op.Product}, "\t")]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("count\t%s\t%d", k, counts[k])
	}
	t.Logf("unmatched rows %v, sites without a row %v", unmatchedRows, unmatchedSites)
	if dir := os.Getenv("FATHOM_LX55B_OUT"); dir != "" {
		data, err := json.MarshalIndent(all, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "operands.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		for _, c := range lx55bControlCases {
			if err := os.WriteFile(filepath.Join(dir, "control-"+c.name+".yaml"), []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// C4 controls, written from scratch. Each is a Compose file whose build
// operands exercise one position hazard.
var lx55bControlCases = []struct {
	name, src string
	want      []string // form or withheld reason per operand, in order
}{
	{"bom", "\xEF\xBB\xBFservices:\n  web:\n    build: ./app\n", []string{"plain", "not-written"}},
	{"crlf", "services:\r\n  web:\r\n    build:\r\n      context: ./app\r\n      dockerfile: 'Docker file'\r\n", []string{"plain", "single"}},
	{"non-ascii-before", "services:\n  web:\n    build: {context: \"./é\", dockerfile: ./ü/Dockerfile}\n", []string{"double", "plain"}},
	{"tab-before-value", "services:\n  web:\n    build:\n      context:\t./app\n", []string{"plain", "not-written"}},
	{"flow-sequence", "include: [./a.yaml, './b.yaml', \"./c.yaml\"]\n", []string{"plain", "single", "double"}},
	{"flow-mapping", "services: {web: {build: {context: ./app, dockerfile: Dockerfile.dev}}}\n", []string{"plain", "plain"}},
	{"comment-after", "services:\n  web:\n    build: ./app # the context\n", []string{"plain", "not-written"}},
	{"anchor-on-value", "services:\n  web:\n    build:\n      context: &ctx ./app\n  api:\n    build:\n      context: *ctx\n", []string{"property", "not-written", "alias", "not-written"}},
	{"value-next-line", "services:\n  web:\n    build:\n      context: # ./app\n" + "                 ./app\n", []string{"plain", "not-written"}},
	{"lone-cr", "services:\r  web:\r    build: ./app\r", []string{"plain", "not-written"}},
	{"nel", "services:\u0085  web:\u0085    build: ./app\u0085", []string{"plain", "not-written"}},
	{"document-start", "---\nservices:\n  web:\n    build: ./app\n", []string{"plain", "not-written"}},
	{"trailing-spaces", "services:\n  web:\n    build: ./app   \n", []string{"plain", "not-written"}},
	{"single-quote-doubled", "services:\n  web:\n    build: './it''s'\n", []string{"single", "not-written"}},
	{"escape", "services:\n  web:\n    build: \"./a\\tb\"\n", []string{"escape", "not-written"}},
	{"multi-line-plain", "services:\n  web:\n    build: ./a\n      b\n", []string{"multi-line", "not-written"}},
	{"block", "services:\n  web:\n    build: |\n      ./app\n", []string{"block-scalar", "not-written"}},
	{"interpolation", "services:\n  web:\n    build: ${CTX}\n", []string{"interpolation", "not-written"}},
	{"tag", "services:\n  web:\n    build: !!str ./app\n", []string{"property", "not-written"}},
	{"merge", "x: &b\n  context: ./app\nservices:\n  web:\n    build:\n      <<: *b\n", []string{"merge", "merge"}},
}

// TestLX55bControls runs the C4 controls through the prototype rule.
func TestLX55bControls(t *testing.T) { lx55bControls(t) }

func lx55bControls(t *testing.T) []lx55bOperand {
	var out []lx55bOperand
	for _, c := range lx55bControlCases {
		var got []string
		for _, site := range lx55bComposeSites([]byte(c.src)) {
			for _, op := range site.operands {
				state := op.Form
				if op.Withheld != "" {
					state = op.Withheld
				}
				got = append(got, state)
				if op.Form != "" {
					src := []byte(c.src)
					text := string(src[op.Start:op.End])
					if op.Form == "single" {
						text = strings.ReplaceAll(text, "''", "'")
					}
					if !strings.HasPrefix(text, "./") && !strings.HasPrefix(text, "Docker") {
						t.Errorf("control %s: range reads %q", c.name, text)
					}
				}
				op.Dialect, op.Subject, op.Path, op.Edge = "control", c.name, "control-"+c.name+".yaml", site.edge
				out = append(out, op)
			}
		}
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("control %s: classes %v, want %v", c.name, got, c.want)
		}
	}
	return out
}
