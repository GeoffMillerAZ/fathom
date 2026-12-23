package change

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"testing/fstest"
)

func exportedTrees(steps ...map[string]string) []Step {
	out := make([]Step, len(steps))
	for i, files := range steps {
		tree := fstest.MapFS{}
		for name, text := range files {
			tree[name] = &fstest.MapFile{Data: []byte(text)}
		}
		out[i] = Step{Label: fmt.Sprint(i), Tree: tree}
	}
	return out
}

func exportedLines(f Flips) []string {
	out := []string{}
	for _, s := range f.Sites {
		for _, p := range s.Flips {
			out = append(out, fmt.Sprintf("%s#%s %s>%s(%d,%d]", s.Path, s.Name, p.From, p.To, p.After, p.At))
			if p.Note != noteNotFollowed {
				out = append(out, "no note")
			}
		}
	}
	return out
}

func TestExportedFlips(t *testing.T) {
	for _, c := range []struct {
		name  string
		steps []map[string]string
		want  []string
		gap   string
	}{
		{
			name: "go method of a private type is not public",
			steps: []map[string]string{
				{"a.go": "package a\n"},
				{"a.go": "package a\ntype t struct{ F int }\nfunc (t) M() {}\ntype T struct{}\nfunc (*T) M() {}\n"},
			},
			want: []string{"a.go#T no>yes(0,1]", "a.go#T.M no>yes(0,1]"},
		},
		{
			name: "a deleted and restored file is two flips",
			steps: []map[string]string{
				{"a.go": "package a\nfunc F() {}\n"}, {}, {"a.go": "package a\nfunc F() {}\n"},
			},
			want: []string{"a.go#F yes>no(0,1]", "a.go#F no>yes(1,2]"},
		},
		{
			name: "build-constrained duplicates and a move are apart",
			steps: []map[string]string{
				{"a_linux.go": "//go:build linux\n\npackage a\nfunc F() {}\n", "a_other.go": "//go:build !linux\n\npackage a\nfunc F() {}\n"},
				{"a_linux.go": "//go:build linux\n\npackage a\n", "a_other.go": "//go:build !linux\n\npackage a\nfunc F() {}\n", "b.go": "package a\nfunc F() {}\n"},
			},
			want: []string{"a_linux.go#F yes>no(0,1]", "b.go#F no>yes(0,1]"},
		},
		{
			name: "a syntax error is a window",
			steps: []map[string]string{
				{"a.go": "package a\nfunc F() {}\n"}, {"a.go": "package a\nfunc {\n"}, {"a.go": "package a\n"},
			},
			want: []string{"a.go#F yes>no(0,2]"}, gap: "syntax-error",
		},
		{
			name: "a literal __all__ wins over the underscore rule",
			steps: []map[string]string{
				{"m.py": "def a():\n    pass\ndef _b():\n    pass\n"},
				{"m.py": "__all__ = ['_b']\ndef a():\n    pass\ndef _b():\n    pass\n"},
			},
			want: []string{"m.py#_b no>yes(0,1]", "m.py#a yes>no(0,1]"},
		},
		{
			name: "members of a private class are not public",
			steps: []map[string]string{
				{"m.py": "class _C:\n    def m(self):\n        pass\n"},
				{"m.py": "class C:\n    def m(self):\n        pass\n"},
			},
			want: []string{"m.py#C no>yes(0,1]", "m.py#C.m no>yes(0,1]"},
		},
		{
			name: "a class attribute is named after its class, an instance attribute is not a name",
			steps: []map[string]string{
				{"m.py": "class C:\n    pass\n"},
				{"m.py": "class C:\n    a: int\n    b: int = 0\n    def __init__(self):\n        self.x = 1\n"},
			},
			want: []string{"m.py#C.__init__ no>yes(0,1]", "m.py#C.a no>yes(0,1]", "m.py#C.b no>yes(0,1]"},
		},
		{
			name: "a later target of a chained assignment is declared",
			steps: []map[string]string{
				{"m.py": ""},
				{"m.py": "a = b = _c = 1\n\"\"\"\nx = y = 1\n\"\"\"\n"},
			},
			want: []string{"m.py#a no>yes(0,1]", "m.py#b no>yes(0,1]"},
		},
		{
			name: "a literal __all__ covers a later target",
			steps: []map[string]string{
				{"m.py": ""},
				{"m.py": "__all__ = [\n    'b',  # [x]\n]\n_a = b = c = 1\n"},
			},
			want: []string{"m.py#b no>yes(0,1]"},
		},
		{
			name: "a list or starred target still declares",
			steps: []map[string]string{
				{"m.py": "X = 1\nY = 2\n"},
				{"m.py": "[X, *Y] = [1, 2]\n"},
			},
			want: []string{},
		},
		{
			name: "every target of an assignment declares",
			steps: []map[string]string{
				{"m.py": "class C:\n    pass\n"},
				{"m.py": "[a, b] = v\n(c, (d, e)) = v\n*f, g = v\nh = i, j = v\n(\n    k,\n) = v\nif v:\n    l = m = 1\nq.x = r[s] = n = v\n" +
					"class C:\n    o = _p = 1\n    [t] = v\ndef _u():\n    [w] = v\n"},
			},
			want: []string{
				"m.py#C.o no>yes(0,1]", "m.py#C.t no>yes(0,1]",
				"m.py#a no>yes(0,1]", "m.py#b no>yes(0,1]", "m.py#c no>yes(0,1]", "m.py#d no>yes(0,1]", "m.py#e no>yes(0,1]",
				"m.py#f no>yes(0,1]", "m.py#g no>yes(0,1]", "m.py#h no>yes(0,1]", "m.py#i no>yes(0,1]", "m.py#j no>yes(0,1]",
				"m.py#k no>yes(0,1]", "m.py#l no>yes(0,1]", "m.py#m no>yes(0,1]", "m.py#n no>yes(0,1]",
			},
		},
		{
			name: "append on __all__ is computed",
			steps: []map[string]string{
				{"m.py": "def a():\n    pass\n"}, {"m.py": "__all__ = []\n__all__.append('a')\ndef a():\n    pass\n"}, {"m.py": ""},
			},
			want: []string{"m.py#a yes>no(0,2]"}, gap: "computed-all",
		},
		{
			name: "+= on __all__ is computed",
			steps: []map[string]string{
				{"m.py": "def a():\n    pass\n"}, {"m.py": "__all__ = []\n__all__ += ['a']\ndef a():\n    pass\n"},
			},
			want: []string{}, gap: "computed-all",
		},
		{
			name: "a python syntax error is unknown",
			steps: []map[string]string{
				{"m.py": "def a():\n    pass\n"}, {"m.py": "def (:\n"},
			},
			want: []string{}, gap: "syntax-error",
		},
	} {
		got := FindFlips(context.Background(), exportedTrees(c.steps...), Exported())
		have, want := exportedLines(got), slices.Clone(c.want)
		slices.Sort(have)
		slices.Sort(want)
		if !slices.Equal(have, want) {
			t.Errorf("%s: %q, want %q", c.name, have, want)
		}
		if c.gap != "" && !slices.ContainsFunc(got.Gaps, func(g Gap) bool { return g.Reason == c.gap }) {
			t.Errorf("%s: gaps %v, want %s", c.name, got.Gaps, c.gap)
		}
	}
}

// TestExportedFlipsAgreeWithNativeHistory replays recorded file histories of
// public projects, each version cut to its declared names. The native readings
// are go/ast and CPython ast over the original files.
func TestExportedFlipsAgreeWithNativeHistory(t *testing.T) {
	var corpus struct {
		Histories []struct {
			flipHistory
			Language string
		}
		Texts []string
	}
	var native []struct {
		Unread string
		Public []string
	}
	readGzipJSON(t, "testdata/exported/histories.json.gz", &corpus)
	readGzipJSON(t, "testdata/exported/native.json.gz", &native)

	type count struct{ steps, flips, up, down, windows int }
	counts, projects := map[string]*count{}, map[string]map[string]bool{}
	for _, h := range corpus.Histories {
		if counts[h.Language] == nil {
			counts[h.Language], projects[h.Language] = &count{}, map[string]bool{}
		}
		c := counts[h.Language]
		trees := make([]Step, len(h.Steps))
		public := make([]map[string]bool, len(h.Steps))
		names := map[string]bool{}
		for i, s := range h.Steps {
			tree := fstest.MapFS{}
			public[i] = map[string]bool{}
			if s[0] >= 0 {
				tree[h.Path] = &fstest.MapFile{Data: []byte(corpus.Texts[s[0]])}
				if native[s[1]].Unread != "" {
					public[i] = nil
				}
				for _, name := range native[s[1]].Public {
					public[i][name], names[name] = true, true
				}
			}
			trees[i] = Step{Label: fmt.Sprint(i), Tree: tree}
		}
		var want []string
		for name := range names {
			last, known := Unknown, 0
			for i, at := range public {
				if at == nil {
					continue
				}
				answer := No
				if at[name] {
					answer = Yes
				}
				if last != Unknown && last != answer {
					want = append(want, fmt.Sprintf("%s#%s %s>%s(%d,%d]", h.Path, name, last, answer, known, i))
					if answer == Yes {
						c.up++
					} else {
						c.down++
					}
					if i-known > 1 {
						c.windows++
					}
				}
				last, known = answer, i
			}
		}
		have := exportedLines(FindFlips(context.Background(), trees, Exported()))
		slices.Sort(have)
		slices.Sort(want)
		if !slices.Equal(have, want) {
			t.Errorf("%s %s:\n tool   %q\n native %q", h.Project, h.Path, have, want)
		}
		c.steps, c.flips = c.steps+len(h.Steps), c.flips+len(want)
		projects[h.Language][h.Project] = true
	}
	for _, language := range []string{"go", "python"} {
		c := counts[language]
		if c == nil {
			t.Fatalf("no %s history", language)
		}
		t.Logf("%s: projects=%d steps=%d flips=%d appeared=%d went=%d windows=%d",
			language, len(projects[language]), c.steps, c.flips, c.up, c.down, c.windows)
		if len(projects[language]) < 3 || c.steps < 1000 || c.flips < 40 || c.up < 10 || c.down < 10 || 10*c.windows > c.flips {
			t.Errorf("%s: the recorded histories are under the bar", language)
		}
	}
}
