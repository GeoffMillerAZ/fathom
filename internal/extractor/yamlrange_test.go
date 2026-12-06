package extractor

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// yamlRangeValue parses src as one mapping and returns the raw value node of
// the first key named key, found depth first, without following an alias.
func yamlRangeValue(t *testing.T, src, key string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatalf("parse: %v", err)
	}
	var find func(n *yaml.Node) *yaml.Node
	find = func(n *yaml.Node) *yaml.Node {
		if n == nil {
			return nil
		}
		if n.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(n.Content); i += 2 {
				if n.Content[i].Value == key {
					return n.Content[i+1]
				}
			}
		}
		for _, c := range n.Content {
			if v := find(c); v != nil {
				return v
			}
		}
		return nil
	}
	n := find(&doc)
	if n == nil {
		t.Fatalf("no key %q", key)
	}
	return n
}

// TestYAMLScalarRange holds the helper's contract (LX-55b R2, R3a, R3b, R4):
// a range only for the three closed forms, and every range reads back to the
// parser's value; every other form is withheld with its reason.
func TestYAMLScalarRange(t *testing.T) {
	cases := []struct {
		name, src, key string
		want           string // the bytes at the range, or "withheld:<reason>"
	}{
		// plain, one line
		{"plain", "build: ./app\n", "build", "./app"},
		{"plain-eof", "build: ./app", "build", "./app"},
		{"plain-comment", "build: ./app # ctx\n", "build", "./app"},
		{"plain-trailing-spaces", "build: ./app   \n", "build", "./app"},
		{"plain-tab-before", "b:\n  context:\t./app\n", "context", "./app"},
		{"plain-bom", "\xEF\xBB\xBFbuild: ./app\n", "build", "./app"},
		{"plain-crlf", "a: 1\r\nbuild: ./app\r\n", "build", "./app"},
		{"plain-lone-cr", "a: 1\rbuild: ./app\r", "build", "./app"},
		{"plain-nel", "a: 1\u0085build: ./app\u0085", "build", "./app"},
		{"plain-ls", "a: 1\u2028build: ./app\u2028", "build", "./app"},
		{"plain-non-ascii-before", "b: {x: é, context: ./ü/app}\n", "context", "./ü/app"},
		{"plain-flow-mapping", "b: {context: ./app, dockerfile: D}\n", "context", "./app"},
		{"plain-flow-sequence", "include: [./a.yaml, ./b.yaml]\n", "include", "withheld:readback"},
		{"plain-document-start", "---\nbuild: ./app\n", "build", "./app"},
		{"plain-next-line", "b:\n  context: # ./app\n           ./app\n", "context", "./app"},
		{"plain-dir-at-version", "uses: ./dir@v1\n", "uses", "./dir@v1"},
		// single quoted, one line
		{"single", "build: './app'\n", "build", "./app"},
		{"single-doubled", "build: './it''s'\n", "build", "./it''s"},
		{"single-flow", "b: {context: './a b'}\n", "context", "./a b"},
		{"single-crlf", "a: 1\r\nbuild: './app'\r\n", "build", "./app"},
		{"single-non-ascii", "build: './é/x'\n", "build", "./é/x"},
		{"single-comment", "build: './app' # c\n", "build", "./app"},
		// double quoted, one line, no backslash
		{"double", "build: \"./app\"\n", "build", "./app"},
		{"double-flow", "b: {context: \"./a\", dockerfile: x}\n", "context", "./a"},
		{"double-bom", "\xEF\xBB\xBFbuild: \"./app\"\n", "build", "./app"},
		{"double-non-ascii", "build: \"./ü\"\n", "build", "./ü"},
		{"double-comment", "build: \"./app\" # c\n", "build", "./app"},
		{"double-hash-inside", "build: \"./a #b\"\n", "build", "./a #b"},
		// withheld
		{"block-literal", "build: |\n  ./app\n", "build", "withheld:block-scalar"},
		{"block-folded", "build: >-\n  ./app\n", "build", "withheld:block-scalar"},
		{"block-keep", "build: |+\n  ./app\n\n", "build", "withheld:block-scalar"},
		{"block-indent", "build: |2\n   ./app\n", "build", "withheld:block-scalar"},
		{"block-folded-strip", "build: >\n  ./app\n", "build", "withheld:block-scalar"},
		{"multi-plain", "build: ./a\n  b\n", "build", "withheld:multi-line"},
		{"multi-single", "build: './a\n  b'\n", "build", "withheld:multi-line"},
		{"multi-double", "build: \"./a\n  b\"\n", "build", "withheld:multi-line"},
		{"multi-plain-comment", "build: ./a\n  b # c\n", "build", "withheld:multi-line"},
		{"multi-double-crlf", "build: \"./a\r\n  b\"\r\n", "build", "withheld:multi-line"},
		{"escape-tab", "build: \"./a\\tb\"\n", "build", "withheld:escape"},
		{"escape-quote", "build: \"./a\\\"b\"\n", "build", "withheld:escape"},
		{"escape-unicode", "build: \"./\\u00e9\"\n", "build", "withheld:escape"},
		{"escape-backslash", "build: \"./a\\\\b\"\n", "build", "withheld:escape"},
		{"escape-hex", "build: \"./a\\x41\"\n", "build", "withheld:escape"},
		{"alias", "x: &a ./app\nbuild: *a\n", "build", "withheld:alias"},
		{"alias-flow", "x: &a ./app\nb: {context: *a}\n", "context", "withheld:alias"},
		{"alias-quoted-anchor", "x: &a './app'\nbuild: *a\n", "build", "withheld:alias"},
		{"alias-double-anchor", "x: &a \"./app\"\nbuild: *a\n", "build", "withheld:alias"},
		{"alias-seq", "x: &a ./app\ninclude:\n  - *a\n", "include", "withheld:readback"},
		{"anchor", "build: &a ./app\n", "build", "withheld:property"},
		{"tag", "build: !!str ./app\n", "build", "withheld:property"},
		{"tag-local", "build: !path ./app\n", "build", "withheld:property"},
		{"anchor-quoted", "build: &a './app'\n", "build", "withheld:property"},
		{"tag-double", "build: !!str \"./app\"\n", "build", "withheld:property"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := []byte(c.src)
			n := yamlRangeValue(t, c.src, c.key)
			if c.name == "plain-flow-sequence" || c.name == "alias-seq" {
				// A sequence is no scalar: the helper refuses it.
				if n.Kind != yaml.SequenceNode {
					t.Fatalf("kind %v", n.Kind)
				}
			}
			r, reason := yamlScalarRange(src, n)
			if want, ok := strings.CutPrefix(c.want, "withheld:"); ok {
				if reason != want || r != (yamlZeroRange) {
					t.Fatalf("got %+v %q, want withheld %q", r, reason, want)
				}
				return
			}
			if reason != "" {
				t.Fatalf("withheld %q, want %q", reason, c.want)
			}
			if got := string(src[r.StartByte:r.EndByte]); got != c.want {
				t.Fatalf("range reads %q, want %q", got, c.want)
			}
			if !yamlRangeReadsBack(src, r, n) {
				t.Fatalf("range %+v does not read back to %q", r, n.Value)
			}
		})
	}
}

// TestYAMLScalarRangeNotUTF8 withholds every range of a stream that is not
// UTF-8 (R3a): its columns cannot be counted in characters.
func TestYAMLScalarRangeNotUTF8(t *testing.T) {
	n := yamlRangeValue(t, "build: ./app\n", "build")
	if r, reason := yamlScalarRange([]byte("build: ./app\n#\xff\n"), n); reason != RangeReadback || r != yamlZeroRange {
		t.Fatalf("got %+v %q, want readback", r, reason)
	}
}

// TestYAMLScalarRangeReadback holds the readback class: the self-check
// refuses a range whenever the bytes do not read back to the parser's value.
// Through the readers it is unreachable on the fixtures and zero on both
// corpora; these cases put the helper in front of bytes the parser did not
// read, a node that is no scalar, or no node at all.
func TestYAMLScalarRangeReadback(t *testing.T) {
	scalar := yamlRangeValue(t, "a: 1\nbuild: ./app\n", "build")
	cases := []struct {
		name string
		src  string
		n    *yaml.Node
	}{
		{"nil-node", "build: ./app\n", nil},
		{"sequence", "include: [./a.yaml]\n", yamlRangeValue(t, "include: [./a.yaml]\n", "include")},
		{"mapping", "build: {context: .}\n", yamlRangeValue(t, "build: {context: .}\n", "build")},
		{"stale-bytes", "a: 1\nbuild: ./apx\n", scalar},
		{"past-end", "a: 1\n", scalar},
		{"shifted", "a: 1\nbuild:  ./app\n", scalar},
		{"quote-gone", "a: 1\nbuild: \"./app\"\n", yamlRangeValue(t, "a: 1\nbuild: './app'\n", "build")},
	}
	for _, c := range cases {
		if r, reason := yamlScalarRange([]byte(c.src), c.n); reason != RangeReadback || r != yamlZeroRange {
			t.Errorf("%s: got %+v %q, want readback", c.name, r, reason)
		}
	}
}

// TestYAMLScalarRangeSequenceItems ranges every item of a flow and a block
// sequence (the Compose include forms).
func TestYAMLScalarRangeSequenceItems(t *testing.T) {
	for _, src := range []string{
		"include: [./a.yaml, './b.yaml', \"./c.yaml\"]\n",
		"include:\n  - ./a.yaml\n  - './b.yaml'\n  - \"./c.yaml\" # c\n",
	} {
		n := yamlRangeValue(t, src, "include")
		var got []string
		for _, item := range n.Content {
			r, reason := yamlScalarRange([]byte(src), item)
			if reason != "" {
				t.Fatalf("%q: withheld %q", src, reason)
			}
			got = append(got, src[r.StartByte:r.EndByte])
		}
		if strings.Join(got, ",") != "./a.yaml,./b.yaml,./c.yaml" {
			t.Fatalf("%q: ranges read %v", src, got)
		}
	}
}

// TestYAMLScalarRangeCoordinates holds the range's own line and column: they
// count LF only and bytes, so a file with other breaks differs from the
// parser's line (the schema says so).
func TestYAMLScalarRangeCoordinates(t *testing.T) {
	src := "a: 1\rbuild: ./é\n"
	r, reason := yamlScalarRange([]byte(src), yamlRangeValue(t, src, "build"))
	if reason != "" {
		t.Fatal(reason)
	}
	want := yamlZeroRange
	want.StartByte, want.EndByte, want.Line, want.Col, want.EndLine, want.EndCol = 12, 16, 1, 13, 1, 17
	if r != want {
		t.Fatalf("got %+v, want %+v", r, want)
	}
}
