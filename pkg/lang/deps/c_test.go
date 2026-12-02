package deps

import (
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// cTree is a from-scratch fixture: every name is invented for these tests.
func cTree() fstest.MapFS {
	return fstest.MapFS{
		"src/main.c":         {Data: []byte("int main(void) { return 0; }\n")},
		"src/util.h":         {Data: []byte("int util(void);\n")},
		"src/sub/deep.h":     {Data: []byte("int deep;\n")},
		"src/A.h":            {Data: []byte("int upper;\n")},
		"src/link.h":         {Mode: fs.ModeSymlink | 0o777, Data: []byte("util.h")},
		"src/linkdir":        {Mode: fs.ModeSymlink | 0o777, Data: []byte("sub")},
		"src/dir.h/x.h":      {Data: []byte("int x;\n")},
		"top.h":              {Data: []byte("int top;\n")},
		"src/weird name.h":   {Data: []byte("int w;\n")},
		"src/sub/other.c":    {Data: []byte("int o;\n")},
		"src/only/inner.h":   {Data: []byte("int i;\n")},
		"src/plain-file.txt": {Data: []byte("text\n")},
	}
}

func readC(t *testing.T, src string, opts ...Option) FileDeps {
	t.Helper()
	opts = append(opts, TrustUnmeasured("c"))
	r, err := New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ReadFile(t.Context(), cTree(), Input{Path: "src/main.c", Dialect: "c"}, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

type cUnknown struct {
	code UnknownCode
	line int
	raw  string
}

func cUnknowns(f FileDeps) []cUnknown {
	out := []cUnknown{}
	for _, u := range f.Unknowns {
		out = append(out, cUnknown{u.Code, u.Line, u.Raw})
	}
	return out
}

func cEdges(f FileDeps) []string {
	out := []string{}
	for _, e := range f.Edges {
		if e.Kind != KindInclude || e.Resolution != ResolvedFile || e.Provenance != ProvenanceBuiltin || e.Version != "" {
			out = append(out, "bad:"+e.To)
			continue
		}
		out = append(out, strings.Join([]string{e.Raw, e.To, itoa(e.Line)}, "|"))
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func TestCDialectRegistered(t *testing.T) {
	var defaults Reader
	i := slices.IndexFunc(defaults.Dialects(), func(d DialectInfo) bool { return d.ID == "c" })
	if i < 0 {
		t.Fatal("c dialect not listed")
	}
	if got := defaults.Dialects()[i]; got.Measured || !reflect.DeepEqual(got.Kinds, []Kind{KindInclude}) {
		t.Fatalf("c dialect metadata: %+v", got)
	}
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ReadFile(t.Context(), cTree(), Input{Path: "src/main.c", Dialect: "c"}, []byte("#include \"util.h\"\n"))
	if err != nil || got.Measured || got.Trusted || got.Complete || !hasUnknown(got, UnknownUnmeasuredReader) {
		t.Fatalf("untrusted c read: %+v %v", got, err)
	}
}

func TestCBesideEdges(t *testing.T) {
	src := "/* lead */\n#include \"util.h\"\n  #  include \"sub/deep.h\" /* trailing */ // done\n" +
		"%:include \"util.h\"\n/* c */ #include \"weird name.h\"\n#inc\\\nlude \"top.h\"\n#include \"util.h\"\n"
	got := readC(t, src)
	want := []string{"util.h|src/util.h|2", "sub/deep.h|src/sub/deep.h|3", "util.h|src/util.h|4",
		"***|src/weird name.h|5", "util.h|src/util.h|8"}
	if !reflect.DeepEqual(cEdges(got), want) {
		t.Fatalf("edges: %v", cEdges(got))
	}
	// top.h exists only at the root, so the beside search misses it.
	if u := cUnknowns(got); !reflect.DeepEqual(u, []cUnknown{{UnknownMissingConfig, 6, "top.h"}}) {
		t.Fatalf("unknowns: %+v", u)
	}
	if got.Complete {
		t.Fatal("a file with an unknown read complete")
	}
}

func TestCCompleteFiles(t *testing.T) {
	for _, src := range []string{
		"",
		"int x;\n",
		"#include \"util.h\"\n#define S \"#include \\\"top.h\\\"\"\n// #include <stdio.h>\n/* #include x */\nchar c = '\"';\n",
		"\xef\xbb\xbf#include \"util.h\"\n",
		"#if 0\n#endif\n#include \"sub/deep.h\"\r\n",
		"#include \"util.h\" /* a\n */\n#define X 1 /* b\n c */\n",
	} {
		got := readC(t, src)
		if !got.Complete || !got.Trusted || got.Measured || len(got.Unknowns) != 0 {
			t.Errorf("%q: %+v", src, got)
		}
	}
}

func TestCUnknownSites(t *testing.T) {
	cfg := []DecidableBy{DecideConfigFile}
	for _, tc := range []struct {
		name, src string
		want      []cUnknown
		decide    []DecidableBy
	}{
		{"angle", "#include <stdio.h>\n", []cUnknown{{UnknownMissingConfig, 1, "stdio.h"}}, cfg},
		{"parent", "#include \"../top.h\"\n", []cUnknown{{UnknownMissingConfig, 1, "***"}}, cfg},
		{"absolute", "#include \"/top.h\"\n", []cUnknown{{UnknownMissingConfig, 1, "***"}}, cfg},
		{"dot component", "#include \"./util.h\"\n", []cUnknown{{UnknownMissingConfig, 1, "***"}}, cfg},
		{"double slash", "#include \"sub//deep.h\"\n", []cUnknown{{UnknownMissingConfig, 1, "***"}}, cfg},
		{"backslash", "#include \"sub\\deep.h\"\n", []cUnknown{{UnknownMissingConfig, 1, "***"}}, cfg},
		{"missing", "#include \"nope.h\"\n", []cUnknown{{UnknownMissingConfig, 1, "nope.h"}}, cfg},
		{"case variant", "#include \"a.h\"\n", []cUnknown{{UnknownMissingConfig, 1, "a.h"}}, cfg},
		{"symlink target", "#include \"link.h\"\n", []cUnknown{{UnknownMissingConfig, 1, "link.h"}}, cfg},
		{"symlink directory", "#include \"linkdir/deep.h\"\n", []cUnknown{{UnknownMissingConfig, 1, "linkdir/deep.h"}}, cfg},
		{"directory target", "#include \"sub\"\n", []cUnknown{{UnknownMissingConfig, 1, "sub"}}, cfg},
		{"file as directory", "#include \"util.h/x.h\"\n", []cUnknown{{UnknownMissingConfig, 1, "util.h/x.h"}}, cfg},
		{"empty", "#include \"\"\n", []cUnknown{{UnknownMissingConfig, 1, ""}}, cfg},
		{"macro", "#include HEADER\n", []cUnknown{{UnknownComputedPath, 1, "***"}}, nil},
		{"macro call", "#include PATH(util)\n", []cUnknown{{UnknownComputedPath, 1, "***"}}, nil},
		{"no operand", "#include\n", []cUnknown{{UnknownUnsupportedConstruct, 1, ""}}, nil},
		{"trailing token", "#include \"util.h\" x\n", []cUnknown{{UnknownUnsupportedConstruct, 1, ""}}, nil},
		{"two operands", "#include \"util.h\" \"util.h\"\n", []cUnknown{{UnknownUnsupportedConstruct, 1, ""}}, nil},
		{"unclosed angle", "#include <stdio.h\n", []cUnknown{{UnknownUnsupportedConstruct, 1, ""}}, nil},
		{"prefixed string", "#include L\"util.h\"\n", []cUnknown{{UnknownComputedPath, 1, "***"}}, nil},
		{"include_next", "#include_next \"util.h\"\n", []cUnknown{{UnknownUnsupportedConstruct, 1, "include_next"}}, nil},
		{"import", "#import \"util.h\"\n", []cUnknown{{UnknownUnsupportedConstruct, 1, "import"}}, nil},
		{"embed", "#embed \"util.h\"\n", []cUnknown{{UnknownUnsupportedConstruct, 1, "embed"}}, nil},
		{"ifdef", "#ifdef X\n#include \"util.h\"\n#endif\n", []cUnknown{{UnknownUnsupportedConstruct, 2, ""}}, nil},
		{"guard", "#ifndef G\n#define G\n#include \"util.h\"\n#endif\n", []cUnknown{{UnknownUnsupportedConstruct, 3, ""}}, nil},
		{"nested else", "#if A\n#elif B\n#else\n# if C\n# endif\n#include \"util.h\"\n#endif\n", []cUnknown{{UnknownUnsupportedConstruct, 6, ""}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := readC(t, tc.src)
			if u := cUnknowns(got); !reflect.DeepEqual(u, tc.want) || len(got.Edges) != 0 || got.Complete {
				t.Fatalf("unknowns %+v edges %v complete %v", u, cEdges(got), got.Complete)
			}
			if d := got.Unknowns[0].DecidableBy; !slices.Equal(d, tc.decide) && !(len(d) == 0 && tc.decide == nil) {
				t.Fatalf("decidable by %v", d)
			}
		})
	}
}

func TestCFileWideUnknowns(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []cUnknown
		edges     int
	}{
		{"unterminated comment", "#include \"util.h\"\n/* open\n", []cUnknown{{UnknownParseError, 2, ""}}, 0},
		{"unterminated string", "#include \"util.h\"\nchar *s = \"open;\n", []cUnknown{{UnknownParseError, 2, ""}}, 0},
		{"unterminated char", "#error don't\n#include \"util.h\"\n", []cUnknown{{UnknownParseError, 1, ""}}, 0},
		{"unterminated header", "#include \"util.h\n", []cUnknown{{UnknownParseError, 1, ""}}, 0},
		{"unmatched endif", "#endif\n#include \"util.h\"\n", []cUnknown{{UnknownParseError, 1, ""}}, 0},
		{"unclosed if", "#include \"util.h\"\n#if X\n", []cUnknown{{UnknownParseError, 2, ""}}, 0},
		{"raw string", "#include \"util.h\"\nconst char *r = R\"(x)\";\n", []cUnknown{{UnknownUnsupportedConstruct, 2, ""}}, 0},
		{"raw string u8", "const char *r = u8R\"(x)\";\n", []cUnknown{{UnknownUnsupportedConstruct, 1, ""}}, 0},
		{"trigraph", "#include \"util.h\"\nchar *t = \"??/\";\n", []cUnknown{{UnknownUnsupportedConstruct, 2, ""}}, 0},
		{"digit separator", "#include \"util.h\"\nint n = 1'000;\n", []cUnknown{{UnknownUnsupportedConstruct, 2, ""}}, 0},
		{"splice with space", "#include \"util.h\"\n#define X 1 \\ \n", []cUnknown{{UnknownUnsupportedConstruct, 2, ""}}, 0},
		{"lone carriage return", "#include \"util.h\"\rint x;\n", []cUnknown{{UnknownUnsupportedConstruct, 1, ""}}, 0},
		{"comment spans into directive", "/* a\n */ #include \"util.h\"\n", []cUnknown{{UnknownUnsupportedConstruct, 2, ""}}, 0},
		{"hash after spanning comment", "int a; /* x\n */ #include \"util.h\"\n", []cUnknown{{UnknownUnsupportedConstruct, 2, ""}}, 0},
		{"has_include", "#include \"util.h\"\n#if __has_include(\"x.h\")\n#endif\n", []cUnknown{{UnknownUnsupportedConstruct, 2, ""}}, 1},
		{"has_include_next", "#include \"util.h\"\nint q = __has_include_next;\n", []cUnknown{{UnknownUnsupportedConstruct, 2, ""}}, 1},
		// Compilers drop a NUL byte as white space, so it can hide a directive.
		{"nul before hash", "\x00#include \"util.h\"\n", []cUnknown{{UnknownUnsupportedConstruct, 1, ""}}, 0},
		{"nul after hash", "#\x00include \"util.h\"\n", []cUnknown{{UnknownUnsupportedConstruct, 1, ""}}, 0},
		{"nul later", "#include \"util.h\"\nint a;\x00\n", []cUnknown{{UnknownUnsupportedConstruct, 2, ""}}, 0},
		// Some compilers treat non-ASCII code points such as U+00A0 as white space.
		{"nbsp before hash", "\xc2\xa0#include \"util.h\"\n", []cUnknown{{UnknownUnsupportedConstruct, 1, ""}}, 0},
		{"em space before hash", "#include \"util.h\"\n \xe2\x80\x83#include \"util.h\"\n", []cUnknown{{UnknownUnsupportedConstruct, 2, ""}}, 0},
		{"non-ascii after comment", "/* c */\xc2\xa0#include \"util.h\"\n", []cUnknown{{UnknownUnsupportedConstruct, 1, ""}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := readC(t, tc.src)
			if u := cUnknowns(got); !reflect.DeepEqual(u, tc.want) || len(got.Edges) != tc.edges || got.Complete {
				t.Fatalf("unknowns %+v edges %v complete %v", u, cEdges(got), got.Complete)
			}
		})
	}
}

func TestCLineNumbersFollowPhysicalLines(t *testing.T) {
	src := "#define A \\\n  1\n/* x\n y */\nint a; \\\n\n#include \"util.h\"\r\n#include \\\n\"sub/deep.h\"\n"
	want := []string{"util.h|src/util.h|7", "sub/deep.h|src/sub/deep.h|8"}
	if got := readC(t, src); !reflect.DeepEqual(cEdges(got), want) || !got.Complete {
		t.Fatalf("edges %v unknowns %+v", cEdges(got), cUnknowns(got))
	}
}

func TestCRootFileAndCaller(t *testing.T) {
	r, err := New(TrustUnmeasured("c"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ReadFile(t.Context(), cTree(), Input{Path: "top.c", Dialect: "c"}, []byte("#include \"top.h\"\n#include \"src/util.h\"\n"))
	want := []string{"top.h|top.h|1", "src/util.h|src/util.h|2"}
	if err != nil || !reflect.DeepEqual(cEdges(got), want) || !got.Complete {
		t.Fatalf("%v %+v %v", cEdges(got), cUnknowns(got), err)
	}
	// The reader never infers the c dialect: .c and .h are shared with other languages.
	got, err = r.ReadFile(t.Context(), cTree(), Input{Path: "top.c"}, []byte("#include \"top.h\"\n"))
	if err != nil || got.Dialect == "c" || len(got.Edges) != 0 {
		t.Fatalf("inferred: %+v %v", got, err)
	}
}

func TestCReadFilesFromView(t *testing.T) {
	tree := cTree()
	tree["src/main.c"] = &fstest.MapFile{Data: []byte("#include \"util.h\"\n#include <stdio.h>\n")}
	r, err := New(TrustUnmeasured("c"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ReadFiles(t.Context(), tree, []Input{{Path: "src/main.c", Dialect: "c"}, {Path: "src/util.h", Dialect: "c"}})
	if err != nil || len(got) != 2 || len(got[0].Edges) != 1 || got[0].Complete || !got[1].Complete {
		t.Fatalf("%+v %v", got, err)
	}
}
