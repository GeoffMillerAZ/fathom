# C# exact-node fingerprints (2026-12-23)

A development reading. No holdout was run.

## Judge

Roslyn from .NET SDK 8.0.134, language version Preview. For every declaration
the reader fingerprints, the tokens it hashes were compared, one by one, with
the text of Roslyn's tokens for the declaration with the same byte range. An
interpolated string is one token on both sides. Equal token streams from the
reader therefore mean equal Roslyn tokens on these subjects. The context value
(usings, namespace, enclosing type headers, directives) has hand-written tests
in `pkg/lang/fingerprint_csharp_test.go` and was not compared with Roslyn.

## Subjects

| Repository | Commit |
|---|---|
| DapperLib/Dapper | 03e41f4fdb7f11c961bf30ce3455725cafa94190 |
| App-vNext/Polly | 2f2627dd1dc7e28d3112aef375ad55f4152c45fb |
| serilog/serilog | f951c20cbccf2154eb09920437bd95e8b37f75c0 |

1,793 `.cs` files; Roslyn reports a syntax error in 3 and the reader
fingerprints nothing in those. Token mismatches: 0 of 10,736. Declarations
with no Roslyn declaration at the same range: 0.

## Eligibility

| emitted symbols | fingerprinted |
|---:|---:|
| 20,381 | 10,736 |

Of the other 9,645: 2,731 are fields and enum members; 1,745 are namespaces
(1,552 in files with no conditional directive); 4,778 other declarations are
in files with `#if`; 391 are other declarations in files without one (parse
errors, and declarations with a directive inside them, among them).

## Limits

- A file with `#if`, `#elif` or `#else` gives no fingerprint: which branch
  compiles is the build's choice.
- A declaration with a directive other than `#region` inside it gives no
  value. A directive before it is part of its context.
- Equal values mean equal written tokens, not equal behavior. No project file
  is read, and a `global using` or a constant in another file is outside the
  context value. Attributes that record the caller's line or argument text
  (`CallerLineNumber`, `CallerArgumentExpression`) can make a layout change
  alter a call's run-time value.
- `fathom-lang delta` does not compare C# fingerprints yet.

## Judge source

`Program.cs` of a console project that references
`Microsoft.CodeAnalysis.CSharp.dll` from the SDK. It takes a list of files and
prints one JSON line a file.

```csharp
using System; using System.Collections.Generic; using System.IO; using System.Linq; using System.Text; using System.Text.Json;
using Microsoft.CodeAnalysis; using Microsoft.CodeAnalysis.CSharp; using Microsoft.CodeAnalysis.CSharp.Syntax;

class Program {
  static List<string> Tokens(SyntaxNode n, string text) {
    var o = new List<string>(); int done = -1;
    foreach (var t in n.DescendantTokens()) {
      if (t.IsMissing || t.Span.Length == 0 || t.SpanStart < done) continue;
      var interp = t.Parent.AncestorsAndSelf().OfType<InterpolatedStringExpressionSyntax>().LastOrDefault();
      if (interp != null) { o.Add(interp.ToString()); done = interp.Span.End; continue; }
      o.Add(t.Text);
    }
    return o;
  }
  static void Main(string[] args) {
    var opts = CSharpParseOptions.Default.WithLanguageVersion(LanguageVersion.Preview);
    foreach (var path in File.ReadAllLines(args[0])) {
      var bytes = File.ReadAllBytes(path);
      var bom = bytes.Length >= 3 && bytes[0] == 0xef && bytes[1] == 0xbb && bytes[2] == 0xbf ? 3 : 0;
      var text = Encoding.UTF8.GetString(bytes, bom, bytes.Length - bom);
      var root = CSharpSyntaxTree.ParseText(text, opts).GetRoot();
      var decls = new List<object>();
      foreach (var m in root.DescendantNodes().Where(x => x is MemberDeclarationSyntax && !(x is BaseNamespaceDeclarationSyntax))) {
        int s = bom + Encoding.UTF8.GetByteCount(text.AsSpan(0, m.SpanStart));
        int e = s + Encoding.UTF8.GetByteCount(text.AsSpan(m.SpanStart, m.Span.Length));
        decls.Add(new { s, e, t = Tokens(m, text) });
      }
      var errs = root.GetDiagnostics().Count(d => d.Severity == DiagnosticSeverity.Error);
      Console.WriteLine(JsonSerializer.Serialize(new { path, errs, decls }));
    }
  }
}
```
