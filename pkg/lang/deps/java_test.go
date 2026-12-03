package deps_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const javaPlainPOM = `<?xml version="1.0"?>
<project>
  <modelVersion>4.0.0</modelVersion>
  <groupId>ex</groupId>
  <artifactId>app</artifactId>
  <version>1</version>
  <build><plugins><plugin><artifactId>maven-compiler-plugin</artifactId></plugin></plugins></build>
</project>
`

func javaRepo(files map[string]string) fstest.MapFS {
	repo := fstest.MapFS{}
	for name, data := range files {
		repo[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return repo
}

func javaBase() map[string]string {
	return map[string]string{
		"app/pom.xml": javaPlainPOM,
		"app/src/main/java/ex/lib/Util.java": `package ex.lib;
public class Util {
  public static class Inner {}
  public static void helper() {}
}
`,
		"app/src/main/java/ex/lib/Twin.java":       "package ex.lib;\nclass Twin {}\n",
		"app/src/main/java/ex/lib/more/Twin2.java": "package ex.lib;\nclass Twin {}\n",
		"app/src/test/java/ex/lib/UtilTest.java":   "package ex.lib.test;\nclass UtilTest {}\n",
		"app/samples/ex/sample/Sample.java":        "package ex.sample;\npublic class Sample {}\n",
	}
}

type javaSite struct {
	line int
	res  deps.Resolution
	to   string
}

func readJava(t *testing.T, repo fstest.MapFS, file string) deps.FileDeps {
	t.Helper()
	r, err := deps.New(deps.TrustUnmeasured("java"))
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.ReadFiles(t.Context(), repo, []deps.Input{{Path: file}})
	if err != nil {
		t.Fatal(err)
	}
	return files[0]
}

func javaSites(f deps.FileDeps) []javaSite {
	var out []javaSite
	for _, e := range f.Edges {
		out = append(out, javaSite{e.Line, e.Resolution, e.To})
	}
	return out
}

func hasJavaUnknown(f deps.FileDeps, code deps.UnknownCode, line int) bool {
	return slices.ContainsFunc(f.Unknowns, func(u deps.Unknown) bool { return u.Code == code && u.Line == line })
}

func TestJavaExactBindings(t *testing.T) {
	files := javaBase()
	files["app/src/main/java/ex/app/Main.java"] = `package ex.app;

import ex.lib.Util;
import ex.lib.Util.Inner;
import static ex.lib.Util.helper;
import java.util.List;

public class Main {
  private final List<Inner> items = null;
  void run(Util util) {
    Util.helper();
    helper();
    util.toString();
    int x = 1;
  }
}
`
	got := readJava(t, javaRepo(files), "app/src/main/java/ex/app/Main.java")
	if got.Dialect != "java" || got.Complete || got.Measured || !got.Trusted {
		t.Fatalf("flags: %+v", got)
	}
	sites := javaSites(got)
	for _, want := range []javaSite{
		{3, deps.ResolvedFile, "app/src/main/java/ex/lib/Util.java"},
		{4, deps.ResolvedFile, "app/src/main/java/ex/lib/Util.java"},
		{5, deps.ResolvedFile, "app/src/main/java/ex/lib/Util.java"},
		{6, deps.ResolvedUnknown, ""},
	} {
		if !slices.Contains(sites, want) {
			t.Errorf("missing %+v in %+v", want, sites)
		}
	}
	// The JDK import is recognized from the pinned inventory, but the wire
	// contract carries runtime targets for Go only: it stays an unknown.
	// The static single member may be inherited from another file (L3).
	if !hasJavaUnknown(got, deps.UnknownUnsupportedConstruct, 5) || !hasJavaUnknown(got, deps.UnknownUnsupportedConstruct, 6) || len(got.Unknowns) != 2 {
		t.Fatalf("unknowns: %+v", got.Unknowns)
	}
}

func TestJavaCompleteWithOnlyTreeBindings(t *testing.T) {
	files := javaBase()
	files["app/src/main/java/ex/app/Only.java"] = `package ex.app;

import ex.lib.Util;

class Only {
  Util make(Util other) { return other; }
}
`
	got := readJava(t, javaRepo(files), "app/src/main/java/ex/app/Only.java")
	if !got.Complete || len(got.Edges) != 1 || got.Edges[0].To != "app/src/main/java/ex/lib/Util.java" {
		t.Fatalf("want one exact binding and complete: %+v", got)
	}
}

func TestJavaUnknowns(t *testing.T) {
	for _, tc := range []struct {
		name  string
		src   string
		extra map[string]string
		code  deps.UnknownCode
		line  int
		edge  string
	}{
		{"ambiguous key", "package ex.app;\nimport ex.lib.Twin;\nclass A {}\n", nil, deps.UnknownUnresolvedAlias, 2, ""},
		// Issue 403 (LX-65): still no binding, now by rule S's first cut (the
		// declarer's Maven module has read roots and the declarer is outside them).
		{"declared outside roots", "package ex.app;\nimport ex.sample.Sample;\nclass A {}\n", nil, deps.UnknownUnsupportedConstruct, 2, ""},
		{"tree-absent", "package ex.app;\nimport org.other.Thing;\nclass A {}\n", nil, deps.UnknownMissingConfig, 2, ""},
		{"kotlin source stops the tree", "package ex.app;\nimport org.other.Thing;\nclass A {}\n",
			map[string]string{"app/src/main/kotlin/K.kt": "package org.other\nclass Thing\n"}, deps.UnknownUnsupportedConstruct, 2, ""},
		{"tree-absent beside a parse gap", "package ex.app;\nimport org.other.Thing;\nclass A {}\n",
			map[string]string{"app/src/main/java/ex/bad/Bad.java": "package ex.bad;\nclass Bad {\n"}, deps.UnknownMissingConfig, 2, ""},
		{"wildcard tree package", "package ex.app;\nimport ex.lib.*;\nclass A {}\n", nil, deps.UnknownUnsupportedConstruct, 2, ""},
		{"wildcard jdk package", "package ex.app;\nimport java.util.*;\nclass A {}\n", nil, deps.UnknownUnsupportedConstruct, 2, ""},
		{"static wildcard", "package ex.app;\nimport static ex.lib.Util.*;\nclass A {}\n", nil,
			deps.UnknownUnsupportedConstruct, 2, "app/src/main/java/ex/lib/Util.java"},
		{"type member wildcard", "package ex.app;\nimport ex.lib.Util.*;\nclass A {}\n", nil,
			deps.UnknownUnsupportedConstruct, 2, "app/src/main/java/ex/lib/Util.java"},
		{"same package type", "package ex.lib;\nclass A { Util u; }\n", nil, deps.UnknownUnsupportedConstruct, 2, ""},
		{"inline qualified name", "package ex.app;\nclass A {\n  ex.lib.Util u;\n}\n", nil, deps.UnknownUnsupportedConstruct, 3, ""},
		{"inline qualified call", "package ex.app;\nclass A {\n  Object o = org.other.Thing.make();\n}\n", nil, deps.UnknownUnsupportedConstruct, 3, ""},
		{"local in another scope", "package ex.app;\nclass A {\n  void f() { int org = 1; }\n  Object g() { return org.other.Thing.make(); }\n}\n", nil,
			deps.UnknownUnsupportedConstruct, 4, ""},
		{"parse error", "package ex.app;\nclass A {\n", nil, deps.UnknownParseError, 2, ""},
		{"module file", "module ex.app {\n  requires java.base;\n}\n", nil, deps.UnknownUnsupportedConstruct, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := javaBase()
			for k, v := range tc.extra {
				files[k] = v
			}
			file := "app/src/main/java/ex/app/A.java"
			if tc.name == "same package type" {
				file = "app/src/main/java/ex/lib/A.java"
			}
			if tc.name == "module file" {
				file = "app/src/main/java/module-info.java"
			}
			files[file] = tc.src
			got := readJava(t, javaRepo(files), file)
			if got.Complete || !hasJavaUnknown(got, tc.code, tc.line) {
				t.Fatalf("want %s at %d: %+v", tc.code, tc.line, got.Unknowns)
			}
			var bound []string
			for _, e := range got.Edges {
				if e.Resolution == deps.ResolvedFile {
					bound = append(bound, e.To)
				}
			}
			if (tc.edge == "" && len(bound) != 0) || (tc.edge != "" && !slices.Equal(bound, []string{tc.edge})) {
				t.Fatalf("bindings %v, want %q", bound, tc.edge)
			}
		})
	}
}

func TestJavaDeclaredVariablesAreNotPackages(t *testing.T) {
	files := javaBase()
	files["app/src/main/java/ex/app/V.java"] = `package ex.app;

import ex.lib.Util;

class V {
  private Util field;
  void f(Util param) {
    Util local = param;
    local.toString();
    param.toString();
    field.toString();
    Util.helper();
    for (Util each : new Util[0]) { each.toString(); }
    Runnable r = () -> field.toString();
  }
}
`
	got := readJava(t, javaRepo(files), "app/src/main/java/ex/app/V.java")
	if !got.Complete {
		t.Fatalf("declared names must not read as packages: %+v", got.Unknowns)
	}
}

// TestJavaRoots: D3 decides whether a file reads complete. Since LX-65
// (issue 403) it no longer gates the binding: the import binds by unique
// declaration in every case, because the declarer lies inside its module's
// read roots or its module's roots are not read (rule S's first cut).
func TestJavaRoots(t *testing.T) {
	src := "package ex.app;\nimport ex.lib.Util;\nclass A {}\n"
	for _, tc := range []struct {
		name  string
		files map[string]string
		file  string
		ok    bool
	}{
		{"default root", nil, "app/src/main/java/ex/app/A.java", true},
		{"test root", nil, "app/src/test/java/ex/app/A.java", true},
		{"outside roots", nil, "app/other/ex/app/A.java", false},
		{"no build file", map[string]string{"app/pom.xml": ""}, "app/src/main/java/ex/app/A.java", false},
		{"gradle", map[string]string{"app/build.gradle": "plugins { id 'java' }\n"}, "app/src/main/java/ex/app/A.java", false},
		{"non-core plugin", map[string]string{"app/pom.xml": `<project><groupId>ex</groupId><artifactId>app</artifactId><version>1</version>
<build><plugins><plugin><groupId>org.codehaus.mojo</groupId><artifactId>build-helper-maven-plugin</artifactId></plugin></plugins></build></project>`},
			"app/src/main/java/ex/app/A.java", false},
		{"profile", map[string]string{"app/pom.xml": `<project><groupId>ex</groupId><artifactId>app</artifactId><version>1</version><profiles><profile/></profiles></project>`},
			"app/src/main/java/ex/app/A.java", false},
		{"compiler roots", map[string]string{"app/pom.xml": `<project><groupId>ex</groupId><artifactId>app</artifactId><version>1</version>
<build><plugins><plugin><artifactId>maven-compiler-plugin</artifactId><configuration><compileSourceRoots/></configuration></plugin></plugins></build></project>`},
			"app/src/main/java/ex/app/A.java", false},
		{"compiler excludes", map[string]string{"app/pom.xml": `<project><groupId>ex</groupId><artifactId>app</artifactId><version>1</version>
<build><plugins><plugin><artifactId>maven-compiler-plugin</artifactId><configuration><excludes><exclude>**/Gen.java</exclude></excludes></configuration></plugin></plugins></build></project>`},
			"app/src/main/java/ex/app/A.java", false},
		{"compiler testExcludes", map[string]string{"app/pom.xml": `<project><groupId>ex</groupId><artifactId>app</artifactId><version>1</version>
<build><plugins><plugin><artifactId>maven-compiler-plugin</artifactId><configuration><testExcludes><testExclude>**/T.java</testExclude></testExcludes></configuration></plugin></plugins></build></project>`},
			"app/src/main/java/ex/app/A.java", false},
		{"compiler includes", map[string]string{"app/pom.xml": `<project><groupId>ex</groupId><artifactId>app</artifactId><version>1</version>
<build><plugins><plugin><artifactId>maven-compiler-plugin</artifactId><configuration><includes><include>ex/**</include></includes></configuration></plugin></plugins></build></project>`},
			"app/src/main/java/ex/app/A.java", false},
		{"literal root", map[string]string{"app/pom.xml": `<project><groupId>ex</groupId><artifactId>app</artifactId><version>1</version>
<build><sourceDirectory>src</sourceDirectory></build></project>`}, "app/src/ex/app/A.java", true},
		{"property root", map[string]string{"app/pom.xml": `<project><groupId>ex</groupId><artifactId>app</artifactId><version>1</version>
<build><sourceDirectory>${basedir}/src</sourceDirectory></build></project>`}, "app/src/main/java/ex/app/A.java", false},
		{"tracked parent", map[string]string{
			"pom.xml":     `<project><groupId>ex</groupId><artifactId>parent</artifactId><version>1</version><packaging>pom</packaging></project>`,
			"app/pom.xml": `<project><parent><groupId>ex</groupId><artifactId>parent</artifactId><version>1</version></parent><artifactId>app</artifactId></project>`,
		}, "app/src/main/java/ex/app/A.java", true},
		{"parent mismatch", map[string]string{
			"pom.xml":     `<project><groupId>ex</groupId><artifactId>other</artifactId><version>1</version><packaging>pom</packaging></project>`,
			"app/pom.xml": `<project><parent><groupId>ex</groupId><artifactId>parent</artifactId><version>1</version></parent><artifactId>app</artifactId></project>`,
		}, "app/src/main/java/ex/app/A.java", false},
		{"untracked parent", map[string]string{
			"app/pom.xml": `<project><parent><groupId>ex</groupId><artifactId>parent</artifactId><version>1</version></parent><artifactId>app</artifactId></project>`,
		}, "app/src/main/java/ex/app/A.java", false},
		{"parent plugin", map[string]string{
			"pom.xml": `<project><groupId>ex</groupId><artifactId>parent</artifactId><version>1</version><packaging>pom</packaging>
<build><pluginManagement><plugins><plugin><groupId>com.example</groupId><artifactId>gen-maven-plugin</artifactId></plugin></plugins></pluginManagement></build></project>`,
			"app/pom.xml": `<project><parent><groupId>ex</groupId><artifactId>parent</artifactId><version>1</version></parent><artifactId>app</artifactId></project>`,
		}, "app/src/main/java/ex/app/A.java", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := javaBase()
			for k, v := range tc.files {
				if v == "" {
					delete(files, k)
					continue
				}
				files[k] = v
			}
			files[tc.file] = src
			got := readJava(t, javaRepo(files), tc.file)
			bound := slices.ContainsFunc(got.Edges, func(e deps.Edge) bool { return e.Resolution == deps.ResolvedFile })
			if !bound || got.Complete != tc.ok {
				t.Fatalf("bound=%v complete=%v, want bound, complete %v: %+v", bound, got.Complete, tc.ok, got)
			}
		})
	}
}

func TestJavaSymlinkAndDialect(t *testing.T) {
	files := javaBase()
	files["app/src/main/java/ex/app/A.java"] = "package ex.app;\nimport ex.lib.Util;\nclass A {}\n"
	repo := javaRepo(files)
	repo["app/src/main/java/ex/lib/Link.java"] = &fstest.MapFile{Data: []byte("x"), Mode: 0o777 | 1<<27}
	got := readJava(t, repo, "app/src/main/java/ex/app/A.java")
	// Round 3: the walk never follows a link, so a link stops the tree.
	if got.Dialect != "java" || got.Complete {
		t.Fatalf("inferred dialect, and a symlink in the tree stops it: %+v", got)
	}
	delete(repo, "app/src/main/java/ex/lib/Link.java")
	if got := readJava(t, repo, "app/src/main/java/ex/app/A.java"); !got.Complete {
		t.Fatalf("exact read without the link: %+v", got)
	}
	r := &deps.Reader{}
	info := r.Dialects()
	if !slices.ContainsFunc(info, func(d deps.DialectInfo) bool {
		return d.ID == "java" && !d.Measured && slices.Equal(d.Kinds, []deps.Kind{deps.KindImport})
	}) {
		t.Fatalf("java dialect info: %+v", info)
	}
}

// Round 2, part A: each way a file could read complete with a dependency
// missing.
func TestJavaVariableDoesNotHideTypeHead(t *testing.T) {
	files := javaBase()
	file := "app/src/main/java/ex/app/Svc.java"
	// JLS 6.5.4.1: in a type position a variable named org is not in
	// scope, so org.acme.model.Audit names a package-qualified type.
	files[file] = "package ex.app;\nclass Svc {\n  Object org;\n  org.acme.model.Audit a;\n  void f() { org.toString(); }\n}\n"
	got := readJava(t, javaRepo(files), file)
	if got.Complete || !hasJavaUnknown(got, deps.UnknownUnsupportedConstruct, 4) {
		t.Fatalf("type-position head must stop: %+v", got.Unknowns)
	}
	files[file] = "package ex.app;\nclass Svc {\n  Object org;\n  void f() { org.toString(); }\n}\n"
	if got := readJava(t, javaRepo(files), file); !got.Complete {
		t.Fatalf("expression-position variable head is declared: %+v", got.Unknowns)
	}
}

func TestJavaUnicodeEscapeFileUnknown(t *testing.T) {
	files := javaBase()
	file := "app/src/main/java/ex/app/A.java"
	// The compiler reads the escape as a line break: B b; is a field.
	files[file] = "package ex.app;\nimport ex.lib.Util;\nclass A {\n  Util u;\n  // \\u000a Twin b;\n}\n"
	got := readJava(t, javaRepo(files), file)
	if got.Complete || len(got.Unknowns) == 0 {
		t.Fatalf("a unicode escape must make the file unknown: %+v", got)
	}
	if slices.ContainsFunc(got.Edges, func(e deps.Edge) bool { return e.Resolution == deps.ResolvedFile }) {
		t.Fatalf("no binding from an unescaped reading: %+v", got.Edges)
	}
}

func TestJavaIndexGaps(t *testing.T) {
	samePkg := "package ex.lib;\nclass A {}\n"
	importer := "package ex.app;\nimport ex.lib.Util;\nclass A {\n  Util u;\n}\n"
	other := "package ex.other;\nclass A {}\n"
	for _, tc := range []struct {
		name     string
		extra    map[string]string
		file     string
		src      string
		complete bool
	}{
		{"control same package", nil, "app/src/main/java/ex/lib/A.java", samePkg, true},
		{"control importer", nil, "app/src/main/java/ex/app/A.java", importer, true},
		{"parse gap stops same package", map[string]string{"app/src/main/java/ex/lib/Bad.java": "package ex.lib;\nclass Bad {\n  Hidden h;\n"},
			"app/src/main/java/ex/lib/A.java", samePkg, false},
		{"parse gap stops imports into its package", map[string]string{"app/src/main/java/ex/lib/Bad.java": "package ex.lib;\nclass Bad {\n"},
			"app/src/main/java/ex/app/A.java", importer, false},
		{"parse gap leaves another package", map[string]string{"app/src/main/java/ex/lib/Bad.java": "package ex.lib;\nclass Bad {\n"},
			"app/src/main/java/ex/other/A.java", other, true},
		{"parse gap without a package stops the tree", map[string]string{"app/src/main/java/ex/lib/Bad.java": "class Bad {\n"},
			"app/src/main/java/ex/other/A.java", other, false},
		{"type inside an error node", map[string]string{"app/src/main/java/ex/lib/Bad.java": "package ex.lib;\n)) class Hidden {}\n"},
			"app/src/main/java/ex/lib/A.java", "package ex.lib;\nclass A { Hidden h; }\n", false},
		{"escaped package hides a same-package type", map[string]string{"app/src/main/java/ex/lib/Esc.java": "// \\u000a package ex.lib; class Hidden {}\n"},
			"app/src/main/java/ex/lib/A.java", "package ex.lib;\nclass A { Hidden h; }\n", false},
		{"escape in a string is read through", map[string]string{"app/src/main/java/ex/lib/Esc.java": "package ex.lib;\nclass Esc { String s = \"\\u00e9\"; }\n"},
			"app/src/main/java/ex/lib/A.java", samePkg, true},
		{"lone surrogate in a string is read through", map[string]string{"app/src/main/java/ex/other/Esc.java": "package ex.other;\nclass Esc { String s = \"\\uD800\"; }\n"},
			"app/src/main/java/ex/lib/A.java", samePkg, true},
		{"malformed escape stops the tree", map[string]string{"app/src/main/java/ex/other/Esc.java": "package ex.other;\n// \\u00g0\nclass Esc {}\n"},
			"app/src/main/java/ex/lib/A.java", samePkg, false},
		{"aspectj source stops the tree", map[string]string{"app/src/main/aspect/ex/lib/Hidden.aj": "package ex.lib;\npublic class Hidden {}\n"},
			"app/src/main/java/ex/lib/A.java", "package ex.lib;\nclass A { Hidden h; }\n", false},
		{"clojure source stops the tree", map[string]string{"app/src/main/clojure/ex/core.clj": "(ns ex.core (:gen-class :name ex.lib.Hidden))\n"},
			"app/src/main/java/ex/lib/A.java", "package ex.lib;\nclass A { Hidden h; }\n", false},
		{"kotlin source stops the tree", map[string]string{"app/src/main/kotlin/ex/lib/Hidden.kt": "package ex.lib\nclass Hidden\n"},
			"app/src/main/java/ex/lib/A.java", "package ex.lib;\nclass A { Hidden h; }\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := javaBase()
			for k, v := range tc.extra {
				files[k] = v
			}
			files[tc.file] = tc.src
			got := readJava(t, javaRepo(files), tc.file)
			if got.Complete != tc.complete {
				t.Fatalf("complete=%v, want %v: %+v", got.Complete, tc.complete, got)
			}
		})
	}
}

// unreadableFS fails to list one directory, as a permission error would.
type unreadableFS struct {
	fstest.MapFS
	dir string
}

func (u unreadableFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == u.dir {
		return nil, fs.ErrPermission
	}
	return u.MapFS.ReadDir(name)
}

func TestJavaUnreadableDirectoryStopsTree(t *testing.T) {
	files := javaBase()
	file := "app/src/main/java/ex/other/A.java"
	files[file] = "package ex.other;\nclass A {}\n"
	files["app/src/main/java/ex/hidden/H.java"] = "package ex.other;\npublic class Hidden {}\n"
	r, err := deps.New(deps.TrustUnmeasured("java"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ReadFiles(t.Context(), unreadableFS{javaRepo(files), "app/src/main/java/ex/hidden"}, []deps.Input{{Path: file}})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Complete {
		t.Fatalf("an unreadable directory must stop every file: %+v", got[0])
	}
}

// Round 2, part B: a name no tracked Java file declares is not thereby
// external: generators and other JVM languages can supply it.
func TestJavaTreeAbsentIsNotExternal(t *testing.T) {
	files := javaBase()
	file := "app/src/main/java/ex/app/A.java"
	files[file] = "package ex.app;\nimport org.other.Thing;\nclass A {}\n"
	got := readJava(t, javaRepo(files), file)
	if got.Complete || !hasJavaUnknown(got, deps.UnknownMissingConfig, 2) {
		t.Fatalf("want missing-config at 2: %+v", got.Unknowns)
	}
	for _, u := range got.Unknowns {
		if u.Code == deps.UnknownExternalUnpinned {
			t.Fatalf("external claim without proof: %+v", u)
		}
	}
	for _, e := range got.Edges {
		if e.Resolution == deps.ResolvedExternal || e.Resolution == deps.ResolvedRuntime {
			t.Fatalf("external or runtime edge: %+v", e)
		}
	}
}

// Round 3: a symlink hides a declaration. The compiler follows the link;
// the walk does not, so any link it meets stops the tree, as an
// unlistable directory does.
func TestJavaSymlinkHidesDeclaration(t *testing.T) {
	hidden := "package ex.app;\nclass Hidden {}\n"
	for _, tc := range []struct {
		name string
		link func(t *testing.T, root, outside string)
	}{
		{"none", func(*testing.T, string, string) {}},
		{"file symlink", func(t *testing.T, root, outside string) {
			if err := os.Symlink(filepath.Join(outside, "Hidden.java"), filepath.Join(root, "app/src/main/java/ex/app/Hidden.java")); err != nil {
				t.Fatal(err)
			}
		}},
		{"directory symlink", func(t *testing.T, root, outside string) {
			if err := os.Symlink(outside, filepath.Join(root, "app/src/main/java/ex/app/linked")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			root, outside := filepath.Join(base, "repo"), filepath.Join(base, "outside")
			files := javaBase()
			files["app/src/main/java/ex/app/A.java"] = "package ex.app;\nclass A { Hidden h; }\n"
			for name, data := range files {
				p := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.MkdirAll(outside, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(outside, "Hidden.java"), []byte(hidden), 0o644); err != nil {
				t.Fatal(err)
			}
			tc.link(t, root, outside)
			r, err := deps.New(deps.TrustUnmeasured("java"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := r.ReadFiles(t.Context(), os.DirFS(root), []deps.Input{{Path: "app/src/main/java/ex/app/A.java"}})
			if err != nil {
				t.Fatal(err)
			}
			// With no link, Hidden is undeclared: the read is not complete
			// either way, so the control is a file with no use of Hidden.
			if tc.name == "none" {
				got, err = r.ReadFiles(t.Context(), os.DirFS(root), []deps.Input{{Path: "app/src/main/java/ex/lib/Util.java"}})
				if err != nil {
					t.Fatal(err)
				}
				if !got[0].Complete {
					t.Fatalf("control must read complete: %+v", got[0])
				}
				return
			}
			if got[0].Complete {
				t.Fatalf("a %s hiding a declaration must stop the file: %+v", tc.name, got[0])
			}
			// The tree stops, not only the link's package.
			got, err = r.ReadFiles(t.Context(), os.DirFS(root), []deps.Input{{Path: "app/src/main/java/ex/lib/Util.java"}})
			if err != nil {
				t.Fatal(err)
			}
			if got[0].Complete {
				t.Fatalf("a %s stops every file: %+v", tc.name, got[0])
			}
		})
	}
}

// Round 4 item 1: package annotations sit inside package_declaration, so
// skipping the whole node hid their tokens and heads.
func TestJavaPackageAnnotationsAreRead(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		line      int
	}{
		{"same-package annotation", "@Marker\npackage ex.app;\n", 1},
		{"qualified annotation head", "@ex.lib.Ann\npackage ex.app;\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := javaBase()
			files["app/src/main/java/ex/app/Marker.java"] = "package ex.app;\npublic @interface Marker {}\n"
			files["app/src/main/java/ex/app/package-info.java"] = tc.src
			got := readJava(t, javaRepo(files), "app/src/main/java/ex/app/package-info.java")
			if got.Complete || !hasJavaUnknown(got, deps.UnknownUnsupportedConstruct, tc.line) {
				t.Fatalf("a package annotation must go through the use rules: %+v", got)
			}
		})
	}
	// Control: a package line with no annotation still reads complete.
	files := javaBase()
	files["app/src/main/java/ex/app/Marker.java"] = "package ex.app;\npublic @interface Marker {}\n"
	files["app/src/main/java/ex/app/package-info.java"] = "package ex.app;\n"
	if got := readJava(t, javaRepo(files), "app/src/main/java/ex/app/package-info.java"); !got.Complete {
		t.Fatalf("control must read complete: %+v", got)
	}
}

// Round 4 item 2: a member type inherited from a tree supertype arrives with
// no token naming its file, so a tree supertype, an anonymous body of one,
// and a static single-member import of a tree type stop the file until L3.
// Round 4b: a member selected through an imported type (Base.Inner, also
// behind a generic qualifier) and a qualified creation (s.new Member()) name
// no file that declares the member, so they stop the file too.
func TestJavaInheritedMemberTypesStop(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		line      int
		complete  bool
	}{
		{"extends tree type", "package ex.app;\nimport ex.lib.Base;\nclass A extends Base { Inner i; }\n", 3, false},
		{"implements tree type", "package ex.app;\nimport ex.lib.Face;\nclass A implements Face { Inner i; }\n", 3, false},
		{"interface extends tree type", "package ex.app;\nimport ex.lib.Face;\ninterface A extends Face { Inner i = null; }\n", 3, false},
		{"anonymous body", "package ex.app;\nimport ex.lib.Base;\nclass A {\n  Object o = new Base() { Inner i; };\n}\n", 4, false},
		{"qualified anonymous body", "package ex.app;\nclass A {\n  Object f(A a) { return a.new N() {}; }\n  class N {}\n}\n", 3, false},
		{"static single-member import", "package ex.app;\nimport static ex.lib.Base.Inner;\nclass A { Inner i; }\n", 2, false},
		{"member through imported type", "package ex.app;\nimport ex.lib.Base;\nclass A { Base.Inner i; }\n", 3, false},
		{"member through generic qualifier", "package ex.app;\nimport ex.lib.GSub;\nclass A { GSub<String>.Member m; }\n", 3, false},
		{"qualified creation", "package ex.app;\nimport ex.lib.GSub;\nclass A {\n  Object f(GSub<String> s) { return s.new Member(); }\n}\n", 4, false},
		{"jdk supertype control", "package ex.app;\nclass A extends Exception {\n  Object o = new Object() { int x; };\n}\n", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := javaBase()
			files["app/src/main/java/ex/lib/Root.java"] = "package ex.lib;\npublic class Root { public static class Inner {} }\n"
			files["app/src/main/java/ex/lib/Base.java"] = "package ex.lib;\npublic class Base extends Root {}\n"
			files["app/src/main/java/ex/lib/Face.java"] = "package ex.lib;\npublic interface Face extends Other {}\n"
			files["app/src/main/java/ex/lib/Other.java"] = "package ex.lib;\npublic interface Other { class Inner {} }\n"
			files["app/src/main/java/ex/lib/GRoot.java"] = "package ex.lib;\npublic class GRoot<T> { public class Member {} }\n"
			files["app/src/main/java/ex/lib/GSub.java"] = "package ex.lib;\npublic class GSub<T> extends GRoot<T> {}\n"
			files["app/src/main/java/ex/app/A.java"] = tc.src
			got := readJava(t, javaRepo(files), "app/src/main/java/ex/app/A.java")
			if tc.complete {
				if !got.Complete {
					t.Fatalf("control must read complete: %+v", got)
				}
				return
			}
			if got.Complete || !hasJavaUnknown(got, deps.UnknownUnsupportedConstruct, tc.line) {
				t.Fatalf("want unsupported-construct at %d: %+v", tc.line, got)
			}
		})
	}
}
