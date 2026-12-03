package deps_test

import (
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
	if !hasJavaUnknown(got, deps.UnknownUnsupportedConstruct, 6) || len(got.Unknowns) != 1 {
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
		{"declared outside roots", "package ex.app;\nimport ex.sample.Sample;\nclass A {}\n", nil, deps.UnknownUnsupportedConstruct, 2, ""},
		{"external", "package ex.app;\nimport org.other.Thing;\nclass A {}\n", nil, deps.UnknownExternalUnpinned, 2, ""},
		{"external blocked by kotlin", "package ex.app;\nimport org.other.Thing;\nclass A {}\n",
			map[string]string{"app/src/main/kotlin/K.kt": "package org.other\nclass Thing\n"}, deps.UnknownUnsupportedConstruct, 2, ""},
		{"external blocked by parse failure", "package ex.app;\nimport org.other.Thing;\nclass A {}\n",
			map[string]string{"app/src/main/java/ex/bad/Bad.java": "package ex.bad;\nclass Bad {\n"}, deps.UnknownUnsupportedConstruct, 2, ""},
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
			if bound != tc.ok || got.Complete != tc.ok {
				t.Fatalf("bound=%v complete=%v, want %v: %+v", bound, got.Complete, tc.ok, got)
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
	if got.Dialect != "java" || !got.Complete {
		t.Fatalf("inferred dialect and exact read: %+v", got)
	}
	r := &deps.Reader{}
	info := r.Dialects()
	if !slices.ContainsFunc(info, func(d deps.DialectInfo) bool {
		return d.ID == "java" && !d.Measured && slices.Equal(d.Kinds, []deps.Kind{deps.KindImport})
	}) {
		t.Fatalf("java dialect info: %+v", info)
	}
}
