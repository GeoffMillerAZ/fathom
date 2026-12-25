// Judge writes, one JSON line a file, what Roslyn reads of each C# file of a
// list: its declarations with their byte ranges, tokens and enclosing context.
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using Microsoft.CodeAnalysis;
using Microsoft.CodeAnalysis.CSharp;
using Microsoft.CodeAnalysis.CSharp.Syntax;

var options = CSharpParseOptions.Default.WithLanguageVersion(LanguageVersion.Preview);
using var output = new StreamWriter(args[1]);
foreach (var path in File.ReadAllLines(args[0]).Where(p => p.Length > 0))
{
    var bytes = File.ReadAllBytes(path);
    var bom = bytes.Length >= 3 && bytes[0] == 0xef && bytes[1] == 0xbb && bytes[2] == 0xbf ? 3 : 0;
    var text = Encoding.UTF8.GetString(bytes, bom, bytes.Length - bom);
    var root = CSharpSyntaxTree.ParseText(text, options).GetRoot();
    var directives = root.DescendantTrivia().Where(t => t.IsDirective).ToList();
    var conditional = directives.Any(t => t.Kind() is SyntaxKind.IfDirectiveTrivia or SyntaxKind.ElifDirectiveTrivia
        or SyntaxKind.ElseDirectiveTrivia or SyntaxKind.EndIfDirectiveTrivia);
    var file = new StringBuilder();
    foreach (var n in root.DescendantNodes().Where(n => n is UsingDirectiveSyntax or ExternAliasDirectiveSyntax
        || n is AttributeListSyntax a && a.Parent is CompilationUnitSyntax))
        file.Append(Namespace(n)).Append('|').Append(Join(Tokens(n, int.MaxValue))).Append('\n');
    var decls = new List<object>();
    foreach (var m in root.DescendantNodes().OfType<MemberDeclarationSyntax>())
    {
        var kind = m switch
        {
            TypeDeclarationSyntax or EnumDeclarationSyntax => "type",
            DelegateDeclarationSyntax => "delegate",
            MethodDeclarationSyntax => "method",
            ConstructorDeclarationSyntax => "ctor",
            DestructorDeclarationSyntax => "destructor",
            OperatorDeclarationSyntax => "operator",
            ConversionOperatorDeclarationSyntax => "conversion",
            PropertyDeclarationSyntax => "property",
            IndexerDeclarationSyntax => "indexer",
            EventDeclarationSyntax => "event",
            _ => null,
        };
        if (kind == null) continue;
        var owners = m.Ancestors().OfType<BaseTypeDeclarationSyntax>().Reverse().ToList();
        var heads = new StringBuilder(file.ToString()).Append(Namespace(m)).Append('\n');
        foreach (var o in owners)
            heads.Append(Join(Tokens(o, o.OpenBraceToken.IsKind(SyntaxKind.None) ? int.MaxValue : o.OpenBraceToken.SpanStart))).Append('\n');
        foreach (var d in directives.Where(d => d.SpanStart < m.SpanStart
            && d.Kind() is not (SyntaxKind.RegionDirectiveTrivia or SyntaxKind.EndRegionDirectiveTrivia)))
            heads.Append(d.ToString().Trim()).Append('\n');
        var name = m switch
        {
            BaseTypeDeclarationSyntax t => t.Identifier.Text,
            DelegateDeclarationSyntax t => t.Identifier.Text,
            MethodDeclarationSyntax t => t.Identifier.Text,
            ConstructorDeclarationSyntax t => t.Identifier.Text,
            DestructorDeclarationSyntax t => "~" + t.Identifier.Text,
            OperatorDeclarationSyntax t => "operator" + t.OperatorToken.Text,
            ConversionOperatorDeclarationSyntax t => t.Type.ToString(),
            PropertyDeclarationSyntax t => t.Identifier.Text,
            IndexerDeclarationSyntax => "this",
            EventDeclarationSyntax t => t.Identifier.Text,
            _ => "",
        };
        var s = bom + Encoding.UTF8.GetByteCount(text.AsSpan(0, m.SpanStart));
        var e = s + Encoding.UTF8.GetByteCount(text.AsSpan(m.SpanStart, m.Span.Length));
        decls.Add(new
        {
            k = kind,
            s,
            e,
            n = name,
            id = Namespace(m) + "/" + string.Join(".", owners.Select(o => o.Identifier.Text)) + "/" + name,
            h = Convert.ToHexString(SHA256.HashData(Encoding.UTF8.GetBytes(heads.ToString()))),
            t = Tokens(m, int.MaxValue),
        });
    }
    var bad = root.GetDiagnostics().Any(d => d.Severity == DiagnosticSeverity.Error);
    output.WriteLine(JsonSerializer.Serialize(new { path, bad, conditional, decls }));
}

static string Join(List<string> tokens) => string.Join("\u0001", tokens);

static string Namespace(SyntaxNode n) =>
    string.Join(".", n.Ancestors().OfType<BaseNamespaceDeclarationSyntax>().Reverse().Select(x => x.Name.ToString()));

// Tokens is the node's written tokens before end. An interpolated string is one.
static List<string> Tokens(SyntaxNode n, int end)
{
    var o = new List<string>();
    var done = -1;
    foreach (var t in n.DescendantTokens())
    {
        if (t.SpanStart >= end) break;
        if (t.IsMissing || t.Span.Length == 0 || t.SpanStart < done) continue;
        var whole = t.Parent.AncestorsAndSelf().OfType<InterpolatedStringExpressionSyntax>().LastOrDefault();
        if (whole != null)
        {
            o.Add(whole.ToString());
            done = whole.Span.End;
            continue;
        }
        o.Add(t.Text);
    }
    return o;
}
