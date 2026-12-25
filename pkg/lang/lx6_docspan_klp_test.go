package lang_test

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestKotlinPHPRubyDocSpans (LP2-190): the reader gives every label of the Kotlin, PHP and Ruby fixtures
// exactly. The labels are the answers of the Kotlin PSI parser, php-parser and RDoc on the same files
// (calibration/oracles/lang-library/lp2-190). The inline cases are the shapes those parsers answered that the
// fixtures do not hold.
func TestKotlinPHPRubyDocSpans(t *testing.T) {
	r := newReader(t)
	for _, fx := range []struct{ dialect, path string }{
		{"kotlin", "testdata/lx6/kotlin/Shapes.kt"},
		{"php", "testdata/lx6/php/Shapes.php"},
		{"ruby", "testdata/lx6/ruby/shapes.rb"},
	} {
		t.Run(fx.dialect, func(t *testing.T) {
			src, err := os.ReadFile(fx.path)
			if err != nil {
				t.Fatal(err)
			}
			res := extract(t, r, filepath.Base(fx.path), string(src))
			if res.Dialect != fx.dialect || res.Incomplete || res.Skipped != "" {
				t.Fatalf("read as %q, incomplete %v, skipped %q: %v", res.Dialect, res.Incomplete, res.Skipped, res.Notes)
			}
			want := map[string]docLabel{}
			for _, l := range readDocLabels(t, fx.path+".docspan.json") {
				want[fmt.Sprintf("%s@%d", l.Key, l.Line)] = l
			}
			for _, s := range res.Symbols {
				k := fmt.Sprintf("%s@%d", s.Key, s.Line)
				l, ok := want[k]
				if !ok {
					t.Errorf("symbol %s (%s) has no label", k, s.Kind)
					continue
				}
				delete(want, k)
				if s.DocLine != l.DocLine || s.DocEndLine != l.DocEndLine {
					t.Errorf("%s (%s): doc span %d-%d, label %d-%d", k, s.Kind, s.DocLine, s.DocEndLine, l.DocLine, l.DocEndLine)
				}
			}
			for k := range want {
				t.Errorf("label %s has no symbol", k)
			}
		})
	}
	for _, tc := range []struct {
		name, path, src, symbol string
		line, end               int
	}{
		{"kotlin doc after annotation", "a.kt", "@Ann\n/** d */\nfun f() {}\n", "f", 2, 2},
		{"kotlin doc before annotation wins", "a.kt", "/** x */\n@Ann\n/** y */\nfun f() {}\n", "f", 1, 1},
		{"kotlin nested comment", "a.kt", "/** a /* b */ c */\nfun f() {}\n", "f", 1, 1},
		{"kotlin string holds comment", "a.kt", "val s = \"${\"/**\"}\" + \"\"\"/** no */\"\"\"\nfun f() {}\n", "f", 0, 0},
		{"kotlin unterminated comment", "a.kt", "/** d */\nfun f() {}\n/* open\n", "f", 0, 0},
		{"php close tag", "a.php", "<?php\n/** d */ ?>\n<?php\nfunction f() {}\n", "f", 0, 0},
		{"php second constant's own doc", "a.php", "<?php\n/** a */\nconst A = 1,\n/** b */ B = 2;\n", "B", 4, 4},
		{"ruby two blank lines", "a.rb", "# d\n\n\ndef f; end\n", "f", 1, 1},
		{"ruby earlier block", "a.rb", "# old\n\n# d\ndef f; end\n", "f", 3, 3},
		{"ruby magic inside block", "a.rb", "# d\n# frozen_string_literal: true\ndef f; end\n", "f", 1, 1},
		{"ruby code between", "a.rb", "# d\nx = 1\ndef f; end\n", "f", 0, 0},
		{"ruby other call", "a.rb", "# d\nmemoize def f; end\n", "f", 0, 0},
		{"ruby heredoc", "a.rb", "s = <<~T\n# no\nT\ndef f; end\n", "f", 0, 0},
		{"ruby nodoc keeps its comment", "a.rb", "# d\nclass C # :nodoc:\nend\n", "C", 1, 1},
		{"ruby stopdoc is no doc", "a.rb", "# :stopdoc:\ndef f; end\n", "f", 0, 0},
		{"ruby constant alias", "a.rb", "# d\nK = Other::Name\n", "K", 0, 0},
		{"ruby across private", "a.rb", "# d\n\nprivate\n\ndef f; end\n", "f", 1, 1},
		{"ruby under a call superclass", "a.rb", "class B < Struct.new(:a)\n  # d\n  def f; end\nend\n", "B.f", 0, 0},
		{"ruby under a do block superclass", "a.rb", "class B < Struct.new(:a) do\n  end\n  # d\n  def f; end\nend\n", "B.f", 0, 0},
		{"ruby blank under a call superclass", "a.rb", "class B < Struct.new(:a)\n\n  # d\n  def f; end\nend\n", "B.f", 3, 3},
		{"ruby under a constant superclass", "a.rb", "class B < Foo::Bar\n  # d\n  def f; end\nend\n", "B.f", 2, 2},
		{"ruby shared attr comment", "a.rb", "class C\n  # d\n  attr_reader :a, :f\nend\n", "C.f", 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := extract(t, r, tc.path, tc.src)
			found := false
			for _, s := range res.Symbols {
				if s.Name != tc.symbol {
					continue
				}
				found = true
				if s.DocLine != tc.line || s.DocEndLine != tc.end {
					t.Errorf("doc span %d-%d, want %d-%d", s.DocLine, s.DocEndLine, tc.line, tc.end)
				}
			}
			if !found {
				t.Errorf("no symbol %s: %+v", tc.symbol, res.Symbols)
			}
		})
	}
}

// TestKotlinPHPRubyDocSpansCorpus measures the reader against a native dump over a fetched project. It runs
// only when FATHOM_DOC_TRUTH names the dump (name.tsv, with name.list beside it) and FATHOM_DOC_ROOT the
// project. See the oracle's README.
func TestKotlinPHPRubyDocSpansCorpus(t *testing.T) {
	truth, root := os.Getenv("FATHOM_DOC_TRUTH"), os.Getenv("FATHOM_DOC_ROOT")
	if truth == "" || root == "" {
		t.Skip("FATHOM_DOC_TRUTH and FATHOM_DOC_ROOT are not set")
	}
	f, err := os.Open(truth)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	// A dump row is path, name line, name, then: doc first line, doc last line, parse error (kotlin, php) or
	// the comment text joined by \x01 and RDoc's class (ruby, where the line is RDoc's and may be 0).
	rows := map[string][][]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<24)
	for sc.Scan() {
		c := strings.Split(sc.Text(), "\t")
		rows[c[0]] = append(rows[c[0]], c)
	}
	if sc.Err() != nil {
		t.Fatal(sc.Err())
	}
	// The file list is beside the dump, so a file with no dump row is read too.
	list, err := os.ReadFile(strings.TrimSuffix(truth, ".tsv") + ".list")
	if err != nil {
		t.Fatal(err)
	}
	files := strings.Split(strings.TrimSpace(string(list)), "\n")
	slices.Sort(files)
	r := newReader(t)
	var native, matched, missed, wrong, nosymbol, unread, badFiles, unchecked, cleanFiles int
	for _, p := range files {
		src, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			t.Fatal(err)
		}
		res := extract(t, r, p, string(src))
		ruby := strings.HasSuffix(p, ".rb")
		if res.Incomplete || res.Skipped != "" {
			unread++
		}
		if !ruby && len(rows[p]) > 0 && rows[p][0][5] == "1" {
			badFiles++
		}
		before := missed + wrong + unchecked
		lines := strings.Split(string(src), "\n")
		used := make([]bool, len(res.Symbols))
		for _, row := range rows[p] {
			line, _ := strconv.Atoi(row[1])
			name := row[2]
			at := -1
			for i, s := range res.Symbols {
				full, bare := strings.ReplaceAll(s.Name, "`", ""), strings.ReplaceAll(name, "`", "")
				same := full == bare || strings.HasSuffix(full, "."+bare) || strings.HasSuffix(full, "::"+bare) ||
					(ruby && (strings.HasSuffix(bare, "::"+full) || (bare == "new" && strings.HasSuffix("."+full, ".initialize"))))
				if !used[i] && same && (line == 0 || s.Line == line) {
					at = i
					break
				}
			}
			var want [2]int
			var text string
			if ruby {
				if row[3] != "-" {
					text = row[3]
				}
			} else {
				want[0], _ = strconv.Atoi(row[3])
				want[1], _ = strconv.Atoi(row[4])
			}
			documented := want[0] != 0 || text != ""
			if at < 0 {
				if documented {
					nosymbol++
				}
				continue
			}
			used[at] = true
			s := res.Symbols[at]
			got := [2]int{s.DocLine, s.DocEndLine}
			ok := got == want
			if ruby {
				// RDoc gives the text, not the lines: the bound lines must hold the same comment text.
				have := rubyDocText(lines, got)
				ok = have == rubyNativeText(text)
				documented = rubyNativeText(text) != ""
			}
			if documented {
				native++
			}
			switch {
			case ok:
				if documented {
					matched++
				}
			case got == [2]int{}:
				missed++
				t.Logf("MISS %s:%d %s %s want %v", p, s.Line, s.Kind, name, want)
			default:
				wrong++
				t.Logf("WRONG %s:%d %s %s got %v want %v %q", p, s.Line, s.Kind, name, got, want, text)
			}
		}
		// A span on a symbol the native dump has no row for was not judged.
		for i, s := range res.Symbols {
			if !used[i] && s.DocLine != 0 {
				unchecked++
				t.Logf("UNCHECKED %s:%d %s %s got %d-%d", p, s.Line, s.Kind, s.Name, s.DocLine, s.DocEndLine)
			}
		}
		if missed+wrong+unchecked == before {
			cleanFiles++
		}
	}
	t.Logf("files=%d parse_errors=%d unread=%d documented_with_symbol=%d matched=%d missed=%d wrong=%d documented_without_symbol=%d unchecked=%d clean_files=%d",
		len(files), badFiles, unread, native, matched, missed, wrong, nosymbol, unchecked, cleanFiles)
}

// rubyWords is a comment line without its markers and white space.
func rubyWords(s string) string {
	// RDoc's text drops what reads as a C comment (dir/**/*), so * and / go too.
	return strings.Join(strings.Fields(strings.NewReplacer("#", "", "*", "", "/", "").Replace(s)), "")
}

func rubyDocText(lines []string, span [2]int) string {
	var b strings.Builder
	for i := span[0]; i > 0 && i <= span[1]; i++ {
		l := strings.TrimSpace(lines[i-1])
		if strings.HasPrefix(l, "=begin") || strings.HasPrefix(l, "=end") || rubyNoise(l) {
			continue
		}
		b.WriteString(rubyWords(l))
	}
	return b.String()
}

func rubyNativeText(text string) string {
	var b strings.Builder
	for _, l := range strings.Split(text, "\x01") {
		if !rubyNoise("# " + l) {
			b.WriteString(rubyWords(l))
		}
	}
	return b.String()
}

// rubyNoise is a magic comment or an RDoc directive line, which RDoc keeps or drops apart from the block.
func rubyNoise(l string) bool {
	w := strings.ToLower(rubyWords(l))
	for _, p := range []string{"frozen_string_literal:", "frozen-string-literal:", "encoding:", "coding:", "warn_indent:", "shareable_constant_value:", "-*-", "!/", ":nodoc:", ":doc:", ":call-seq:", "--", "++"} {
		if strings.HasPrefix(w, p) {
			return true
		}
	}
	return false
}
