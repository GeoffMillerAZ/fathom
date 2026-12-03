package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LX-65 (issue 403): an import binds by unique declaration whether or not
// the root rule (D3) admits the importing or the declaring file. D3 still
// makes an unrooted file incomplete. These fixtures have no build file, so
// D3 admits nothing.

func javaUnrooted() map[string]string {
	return map[string]string{
		"lib/ex/lib/Util.java": `package ex.lib;
public class Util {
  public static class Inner {}
  public static void helper() {}
}
`,
		"lib/ex/lib/Twin.java":   "package ex.lib;\npublic class Twin {}\n",
		"other/ex/lib/Twin.java": "package ex.lib;\npublic class Twin {}\n",
	}
}

func javaBound(f deps.FileDeps) []string {
	var out []string
	for _, e := range f.Edges {
		if e.Resolution == deps.ResolvedFile {
			out = append(out, e.To)
		}
	}
	return out
}

func TestJavaUniqueDeclarationBinds(t *testing.T) {
	const util = "lib/ex/lib/Util.java"
	for _, tc := range []struct {
		name, src string
		want      []string
		// static: the binding keeps the E7/L3 unknown at the import line.
		static bool
	}{
		{"unique declarer", "package ex.app;\nimport ex.lib.Util;\nclass A {}\n", []string{util}, false},
		{"nested import binds the top-level type's file", "package ex.app;\nimport ex.lib.Util.Inner;\nclass A {}\n", []string{util}, false},
		{"static single member binds the owning type's file", "package ex.app;\nimport static ex.lib.Util.helper;\nclass A {}\n", []string{util}, true},
		{"two declarers bind nothing", "package ex.app;\nimport ex.lib.Twin;\nclass A {}\n", nil, false},
		{"package wildcard binds nothing", "package ex.app;\nimport ex.lib.*;\nclass A {}\n", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := javaUnrooted()
			const file = "app/ex/app/A.java"
			files[file] = tc.src
			got := readJava(t, javaRepo(files), file)
			if !slices.Equal(javaBound(got), tc.want) {
				t.Fatalf("bindings %v, want %v: %+v", javaBound(got), tc.want, got)
			}
			if got.Complete {
				t.Fatalf("an unrooted file stays incomplete: %+v", got)
			}
			// D3's file-level unknown stays.
			if !slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool {
				return u.Code == deps.UnknownUnsupportedConstruct && u.Line == 0 && u.Raw == "" &&
					slices.Equal(u.DecidableBy, []deps.DecidableBy{deps.DecideConfigFile, deps.DecideToolchain})
			}) {
				t.Fatalf("D3's unknown is gone: %+v", got.Unknowns)
			}
			for _, e := range got.Edges {
				if e.Resolution == deps.ResolvedUnknown && tc.want != nil {
					t.Fatalf("the binding replaces the unknown edge: %+v", got.Edges)
				}
			}
			if tc.want != nil {
				atLine := slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Line == 2 })
				if atLine != tc.static {
					t.Fatalf("unknown at the import line %v, want %v: %+v", atLine, tc.static, got.Unknowns)
				}
			}
		})
	}
}

// Each stopper of the binding, one fixture each: the same import binds in
// the control and binds nothing with the stopper.
func TestJavaUniqueDeclarationStoppers(t *testing.T) {
	const file = "app/ex/app/A.java"
	control := "package ex.app;\nimport ex.lib.Util;\nclass A {}\n"
	for _, tc := range []struct {
		name  string
		src   string
		extra map[string]string
		link  string
	}{
		{"importer holds a unicode escape", "package ex.app;\nimport ex.lib.Util;\nclass A { char c = '\\u0041'; }\n", nil, ""},
		{"tracked kotlin source", control, map[string]string{"kt/K.kt": "package ex.other\nclass K\n"}, ""},
		{"symlink in the tree", control, nil, "lib/ex/lib/Link.java"},
		{"parse gap in the declarer's package", control, map[string]string{"lib/ex/lib/Bad.java": "package ex.lib;\nclass Bad {\n"}, ""},
		{"parse gap without a package line", control, map[string]string{"bad/Bad.java": "class Bad {\n"}, ""},
		{"identifier outside the admitted subset", "package ex.app;\nimport ex.lib.Ünï;\nclass A {}\n",
			map[string]string{"lib/ex/lib/Ünï.java": "package ex.lib;\npublic class Ünï {}\n"}, ""},
		{"two declared prefixes", "package ex.app;\nimport ex.lib.Util.Deep;\nclass A {}\n",
			map[string]string{"lib/ex/lib/Util/Deep.java": "package ex.lib.Util;\npublic class Deep {}\n"}, ""},
		{"declarer outside the read roots of its maven module", "package ex.app;\nimport ex.sample.Sample;\nclass A {}\n",
			map[string]string{"mod/pom.xml": javaPlainPOM, "mod/samples/ex/sample/Sample.java": "package ex.sample;\npublic class Sample {}\n"}, ""},
		{"a prefix in the jdk inventory", "package ex.app;\nimport java.util.Fake;\nclass A {}\n",
			map[string]string{"lib/java/util/Fake.java": "package java.util;\npublic class Fake {}\n"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := javaUnrooted()
			files[file] = control
			if got := javaBound(readJava(t, javaRepo(files), file)); !slices.Equal(got, []string{"lib/ex/lib/Util.java"}) {
				t.Fatalf("control: bindings %v", got)
			}
			for k, v := range tc.extra {
				files[k] = v
			}
			files[file] = tc.src
			repo := javaRepo(files)
			if tc.link != "" {
				repo[tc.link] = &fstest.MapFile{Data: []byte("x"), Mode: 0o777 | 1<<27}
			}
			got := readJava(t, repo, file)
			if bound := javaBound(got); len(bound) != 0 {
				t.Fatalf("bindings %v, want none", bound)
			}
			if got.Complete || !hasJavaUnknown(got, deps.UnknownUnsupportedConstruct, 2) {
				t.Fatalf("want the import's unknown at line 2: %+v", got)
			}
		})
	}
}

// A declarer in a maven module whose roots D3 reads, inside them, binds.
func TestJavaUniqueDeclarationInsideReadRoots(t *testing.T) {
	files := javaUnrooted()
	files["mod/pom.xml"] = javaPlainPOM
	files["mod/src/main/java/ex/mod/M.java"] = "package ex.mod;\npublic class M {}\n"
	const file = "app/ex/app/A.java"
	files[file] = "package ex.app;\nimport ex.mod.M;\nclass A {}\n"
	got := readJava(t, javaRepo(files), file)
	if !slices.Equal(javaBound(got), []string{"mod/src/main/java/ex/mod/M.java"}) || got.Complete {
		t.Fatalf("want a binding inside read roots, file incomplete: %+v", got)
	}
}

// A declarer in the importing file itself states no self edge, as a
// rooted file states none today.
func TestJavaUniqueDeclarationNoSelfEdge(t *testing.T) {
	files := javaUnrooted()
	const file = "app/ex/app/A.java"
	files[file] = "package ex.app;\nimport ex.app.A.Mode;\nclass A { enum Mode { ON } }\n"
	got := readJava(t, javaRepo(files), file)
	for _, e := range got.Edges {
		if e.To == file {
			t.Fatalf("self edge: %+v", got.Edges)
		}
	}
	if got.Complete {
		t.Fatalf("an unrooted file stays incomplete: %+v", got)
	}
}

// Round 2 of issue 403, item 1: a rooted importer whose binding's declarer
// lies in no admitted root keeps the edge but reads incomplete, because the
// importer's build compiles only its own roots and may take the type from a
// jar. A declarer inside the module's roots still reads complete.
func TestJavaUniqueDeclarationRootedImporterOutsideRoots(t *testing.T) {
	const file = "app/src/main/java/ex/app/A.java"
	const src = "package ex.app;\nimport org.lib.Thing;\nclass A { Thing t; }\n"
	const thing = "package org.lib;\npublic class Thing {}\n"
	const pomPackaging = `<?xml version="1.0"?>
<project>
  <modelVersion>4.0.0</modelVersion>
  <groupId>ex</groupId>
  <artifactId>fixture</artifactId>
  <version>1</version>
  <packaging>pom</packaging>
</project>
`
	for _, tc := range []struct {
		name     string
		files    map[string]string
		declarer string
		complete bool
	}{
		{"declarer in a vendor directory with no build file",
			map[string]string{"vendor/org/lib/Thing.java": thing},
			"vendor/org/lib/Thing.java", false},
		{"declarer under test resources next to a pom-packaging POM",
			map[string]string{
				"app/src/test/resources/fixture/pom.xml":                          pomPackaging,
				"app/src/test/resources/fixture/src/main/java/org/lib/Thing.java": thing,
			},
			"app/src/test/resources/fixture/src/main/java/org/lib/Thing.java", false},
		{"control: declarer inside the module's roots",
			map[string]string{"app/src/main/java/org/lib/Thing.java": thing},
			"app/src/main/java/org/lib/Thing.java", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"app/pom.xml": javaPlainPOM, file: src}
			for k, v := range tc.files {
				files[k] = v
			}
			got := readJava(t, javaRepo(files), file)
			if !slices.Equal(javaBound(got), []string{tc.declarer}) {
				t.Fatalf("bindings %v, want %v: %+v", javaBound(got), tc.declarer, got)
			}
			if got.Complete != tc.complete {
				t.Fatalf("complete %v, want %v: %+v", got.Complete, tc.complete, got)
			}
			atLine := slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool {
				return u.Code == deps.UnknownUnsupportedConstruct && u.Line == 2 &&
					slices.Equal(u.DecidableBy, []deps.DecidableBy{deps.DecideConfigFile, deps.DecideToolchain})
			})
			if atLine == tc.complete {
				t.Fatalf("unknown at the import line %v, want %v: %+v", atLine, !tc.complete, got.Unknowns)
			}
		})
	}
}

// Round 2 of issue 403, item 5: a tracked source of another JVM language
// stops the whole tree, for every suffix the build tools compile.
func TestJavaUniqueDeclarationOtherJVMSuffixesStop(t *testing.T) {
	const file = "x/Y.java"
	for _, suffix := range []string{".cljc", ".gvy", ".gy", ".gsh", ".sc"} {
		t.Run(suffix, func(t *testing.T) {
			files := map[string]string{
				"a/b/C.java": "package a.b;\npublic class C {}\n",
				file:         "package x;\nimport a.b.C;\nclass Y {}\n",
			}
			if got := javaBound(readJava(t, javaRepo(files), file)); !slices.Equal(got, []string{"a/b/C.java"}) {
				t.Fatalf("control: bindings %v", got)
			}
			files["tools/build"+suffix] = "println 'x'\n"
			got := readJava(t, javaRepo(files), file)
			if bound := javaBound(got); len(bound) != 0 {
				t.Fatalf("bindings %v, want none", bound)
			}
		})
	}
}
