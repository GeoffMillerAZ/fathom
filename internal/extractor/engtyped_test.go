package extractor

// Issue #363 (engine fixes for Java, C#, Kotlin and C++ symbols): each test
// is one item's input, failing before its fix.

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

func engTypedExtract(t *testing.T, dialect, path, src string) []core.SymbolNode {
	t.Helper()
	e, err := NewTSExtractor(dialect)
	if err != nil {
		t.Fatalf("NewTSExtractor(%s): %v", dialect, err)
	}
	nodes, err := e.Extract("svc", path, []byte(src))
	if err != nil {
		t.Fatalf("extract %s: %v", path, err)
	}
	return nodes
}

// B4: a package annotation is not the package's name. tree-sitter-java puts
// the annotation before the name among package_declaration's children.
func TestEngTypedB4JavaPackageAnnotation(t *testing.T) {
	nodes := engTypedExtract(t, "java", "org/example/api/package-info.java", `@NonNullApi
package org.example.api;
import org.springframework.lang.NonNullApi;
`)
	if len(nodes) == 0 {
		t.Fatal("no symbols")
	}
	for _, n := range nodes {
		if n.Package != "org.example.api" {
			t.Errorf("%s %s: package %q, want org.example.api", n.Kind, n.Name, n.Package)
		}
	}
}

func engTypedFind(nodes []core.SymbolNode, name string) *core.SymbolNode {
	for i := range nodes {
		if nodes[i].Name == name {
			return &nodes[i]
		}
	}
	return nil
}

// B7: `record struct` is a struct (Roslyn's recordStruct, the manifest's
// oracle_kinds.tool maps it to struct); `record` and `record class` are
// classes.
func TestEngTypedB7CSharpRecordStruct(t *testing.T) {
	nodes := engTypedExtract(t, "csharp", "Point.cs", `public record struct Point(int X, int Y);
public readonly record struct Size(int W);
public record class Named(string N);
public record Plain(int B);
public record Holder
{
    public record struct In(int Z);
}
[Obsolete("use the record struct")] public record Foo(int X);
[Serializable, Display(Name = "a [record struct]")]
// a record struct, once
public readonly record struct Bar(int Y);
`)
	seen := map[string]int{}
	for _, n := range nodes {
		seen[n.Name]++
	}
	for name, c := range seen {
		if c > 1 {
			t.Errorf("%s: %d symbols, want 1", name, c)
		}
	}
	for name, want := range map[string]string{"Point": "CSharpStruct", "Size": "CSharpStruct", "Named": "CSharpClass", "Plain": "CSharpClass", "Holder": "CSharpClass", "Holder.In": "CSharpStruct", "Foo": "CSharpClass", "Bar": "CSharpStruct"} {
		n := engTypedFind(nodes, name)
		if n == nil {
			t.Errorf("%s: no symbol", name)
			continue
		}
		if string(n.Kind) != want {
			t.Errorf("%s: kind %s, want %s", name, n.Kind, want)
		}
	}
}

// B16: a function declared in an init block is a local of that block;
// Kotlin has no member Store.load.
func TestEngTypedB16KotlinInitLocalFunction(t *testing.T) {
	nodes := engTypedExtract(t, "kotlin", "p/Store.kt", `package p
class Store {
    init {
        fun load() {}
        load()
    }
    fun save() {}
}
`)
	if n := engTypedFind(nodes, "Store.load"); n != nil {
		t.Errorf("%s %s at line %d: a local function of init is not a member", n.Kind, n.Name, n.Line)
	}
	for _, want := range []string{"Store", "Store.save"} {
		if engTypedFind(nodes, want) == nil {
			t.Errorf("%s: no symbol", want)
		}
	}
}

// B3 round 2: the lift of a reference above a declaration's name is Java's
// (JLS 9.7.4). A Kotlin annotation or a TypeScript decorator above a method
// keeps its own line in the dialects that do not opt in.
func TestEngTypedB3LiftIsJavaOnly(t *testing.T) {
	cases := []struct {
		dialect, path, src, name string
		line                     int
	}{
		{"java", "p/Outer.java", "package p;\npublic class Outer {\n    @Tracked\n    public void run() {}\n}\n", "Tracked", 4},
		{"kotlin", "p/Screen.kt", "package p\nclass Screen {\n    @Tracked\n    fun run() {}\n}\n", "Tracked", 3},
		{"typescript", "src/ctl.ts", "import { UseGuards } from './guards';\nimport { JwtAuthGuard } from './jwt';\nexport class Ctl {\n  @UseGuards(JwtAuthGuard)\n  find() {}\n}\n", "JwtAuthGuard", 4},
		{"typescript", "src/svc.ts", "import { Injectable } from './di';\n@Injectable()\nclass Svc {\n  find() {}\n}\n", "Injectable", 2},
	}
	for _, c := range cases {
		t.Run(c.dialect+"/"+c.path, func(t *testing.T) {
			e, err := NewTSExtractor(c.dialect)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			fs, err := e.ExtractFileSpecs(c.path, []byte(c.src))
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range fs.Refs {
				if r.Name == c.name {
					if len(r.Lines) != 1 || r.Lines[0] != c.line {
						t.Errorf("%s lines %v, want [%d] (refs %v)", r.Name, r.Lines, c.line, refStrings(fs.Refs))
					}
					return
				}
			}
			t.Errorf("no reference %s among %v", c.name, refStrings(fs.Refs))
		})
	}
}
