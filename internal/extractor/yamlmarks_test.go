package extractor

import (
	"strings"
	"testing"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// walkedOffset is the walk from the start of the line that the marks replace,
// kept as the reference.
func walkedOffset(r *yamlRanger, line, col int) (int, bool) {
	if line < 1 || line > len(r.starts) || col < 1 {
		return 0, false
	}
	i := r.starts[line-1]
	for c := 1; c < col; c++ {
		if i >= len(r.src) || yamlBreak(r.src, i) > 0 {
			return 0, false
		}
		_, size := utf8.DecodeRune(r.src[i:])
		i += size
	}
	return i, true
}

func TestYAMLColumnMarksKeepOffsets(t *testing.T) {
	long := strings.Repeat("a é € 😀 ", 100) // 900 characters, more bytes
	exact := strings.Repeat("é", 2*yamlMarkStride)
	srcs := []string{long, "\xEF\xBB\xBF" + long + "\n" + long, exact, exact + "\n", "", "\n"}
	for _, br := range []string{"\r\n", "\r", "\n", "\u0085", "\u2028", "\u2029"} {
		srcs = append(srcs, long+br+exact+br+"b"+br+long)
	}
	for _, src := range srcs {
		r := newYAMLRanger([]byte(src))
		for line := 0; line <= len(r.starts)+1; line++ {
			// Falling columns first: the marks are made from the far end.
			for col := 1000; col >= 0; col-- {
				want, wantOK := walkedOffset(r, line, col)
				if got, ok := r.offset(line, col); got != want || ok != wantOK {
					t.Fatalf("%.12q line %d col %d: %d %t, want %d %t", src, line, col, got, ok, want, wantOK)
				}
			}
		}
	}
}

func TestYAMLColumnMarksGrowWithSize(t *testing.T) {
	const item = `{"a":"é","b":[1,true,"x"]},`
	steps := func(size int) int {
		src := []byte("[" + strings.Repeat(item, size/len(item)) + "{}]")
		var doc yaml.Node
		if err := yaml.Unmarshal(src, &doc); err != nil {
			t.Fatal(err)
		}
		r := newYAMLRanger(src)
		var walk func(*yaml.Node)
		walk = func(n *yaml.Node) {
			if n.Kind == yaml.ScalarNode {
				if _, withheld := r.scalar(n); withheld != "" && n.Style != 0 {
					t.Fatalf("column %d: %s", n.Column, withheld)
				}
			}
			yamlValueEnd(r, n, 0, true)
			for _, c := range n.Content {
				walk(c)
			}
		}
		walk(doc.Content[0])
		return r.steps
	}
	last := steps(1 << 20)
	for _, size := range []int{2 << 20, 4 << 20} {
		got := steps(size)
		t.Logf("%d bytes: %d steps after %d", size, got, last)
		if last == 0 || float64(got) > 2.2*float64(last) {
			t.Fatalf("%d bytes: %d steps after %d, want at most 2.2 times", size, got, last)
		}
		last = got
	}
}
