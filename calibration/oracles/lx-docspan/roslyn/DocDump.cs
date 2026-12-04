// RoslynDocDump: LX-6 doc span truth for C#, the C# compiler's own documentation comment trivia (Roslyn).
//
//   dotnet RoslynDocDump.dll FILE.cs                  one JSON document
//   dotnet RoslynDocDump.dll -root DIR -list PATHS    JSON lines, one per listed path
//
// Syntax only: nothing is compiled. A file is parsed with documentation comments parsed
// (DocumentationMode.Parse) twice, with no preprocessor symbol and with every symbol its #if/#elif
// directives name, and the declarations are unioned by (kind, name, line), the first pass first, so
// members under either branch are seen. Every namespace, type, delegate, method, constructor,
// destructor, operator, conversion operator, property, indexer, event, field variable and enum member is
// {kind, name, line, col, end_line, lead_line, lead_col, doc_line, doc_end_line, doc_text,
// prefix_doc_line}. line and col are the name's; lead is the node's span start (its first attribute list
// or modifier, leading trivia excluded); doc spans the documentation comment trivia (/// or /** */) in
// the leading trivia of the node's first token, first to last, which is what the compiler reads (0 when
// there is none); prefix_doc_line is the first line of documentation comment trivia inside the node's
// prefix (after its first token, before its name), which the compiler does not read (0 when none).
// Nothing here imports pkg/lang or any reader code.
using System.Text;
using System.Text.RegularExpressions;
using Microsoft.CodeAnalysis;
using Microsoft.CodeAnalysis.CSharp;
using Microsoft.CodeAnalysis.CSharp.Syntax;

static class DocDump
{
    record Decl(string Kind, string Name, int Line, int Col, int EndLine, int LeadLine, int LeadCol,
                int DocLine, int DocEndLine, string DocText, int PrefixDocLine);

    static string Q(string s)
    {
        if (s == null) return "null";
        var b = new StringBuilder("\"");
        foreach (var c in s)
        {
            switch (c)
            {
                case '"': b.Append("\\\""); break;
                case '\\': b.Append("\\\\"); break;
                case '\n': b.Append("\\n"); break;
                case '\r': b.Append("\\r"); break;
                case '\t': b.Append("\\t"); break;
                default: if (c < 0x20) b.AppendFormat("\\u{0:x4}", (int)c); else b.Append(c); break;
            }
        }
        return b.Append('"').ToString();
    }

    static bool IsDoc(SyntaxTrivia t) =>
        t.IsKind(SyntaxKind.SingleLineDocumentationCommentTrivia) || t.IsKind(SyntaxKind.MultiLineDocumentationCommentTrivia);

    static int LineOf(SyntaxTree tree, int pos) => tree.GetLineSpan(new Microsoft.CodeAnalysis.Text.TextSpan(pos, 0)).StartLinePosition.Line + 1;

    static void Add(List<Decl> outp, SyntaxTree tree, string text, string kind, SyntaxNode node, SyntaxToken name, string nm)
    {
        var first = node.GetFirstToken();
        int docLine = 0, docEnd = 0, prefix = 0;
        string docText = null;
        var docs = first.LeadingTrivia.Where(IsDoc).ToList();
        if (docs.Count > 0)
        {
            int s = docs[0].Span.Start, e = docs[^1].Span.End;
            docLine = LineOf(tree, s);
            docEnd = LineOf(tree, Math.Max(s, e - 1));
            docText = text.Substring(s, e - s);
        }
        foreach (var tok in node.DescendantTokens())
        {
            if (tok.SpanStart >= name.SpanStart) break;
            if (tok == first) continue;
            var d = tok.LeadingTrivia.FirstOrDefault(IsDoc);
            if (IsDoc(d)) { prefix = LineOf(tree, d.SpanStart); break; }
        }
        var n = name.GetLocation().GetLineSpan().StartLinePosition;
        var lead = tree.GetLineSpan(new Microsoft.CodeAnalysis.Text.TextSpan(node.SpanStart, 0)).StartLinePosition;
        outp.Add(new Decl(kind, nm, n.Line + 1, n.Character + 1, LineOf(tree, Math.Max(node.SpanStart, node.Span.End - 1)),
            lead.Line + 1, lead.Character + 1, docLine, docEnd, docText, prefix));
    }

    static List<Decl> Pass(string text, string path, IEnumerable<string> symbols)
    {
        var opts = new CSharpParseOptions(LanguageVersion.Preview, DocumentationMode.Parse, SourceCodeKind.Regular, symbols);
        var tree = CSharpSyntaxTree.ParseText(text, opts, path);
        var outp = new List<Decl>();
        foreach (var node in tree.GetRoot().DescendantNodes())
        {
            switch (node)
            {
                case BaseNamespaceDeclarationSyntax ns: Add(outp, tree, text, "namespace", ns, ns.Name.GetLastToken(), ns.Name.ToString()); break;
                case RecordDeclarationSyntax r:
                    Add(outp, tree, text, r.ClassOrStructKeyword.IsKind(SyntaxKind.StructKeyword) ? "recordStruct" : "record", r, r.Identifier, r.Identifier.ValueText); break;
                case ClassDeclarationSyntax c: Add(outp, tree, text, "class", c, c.Identifier, c.Identifier.ValueText); break;
                case StructDeclarationSyntax s: Add(outp, tree, text, "struct", s, s.Identifier, s.Identifier.ValueText); break;
                case InterfaceDeclarationSyntax i: Add(outp, tree, text, "interface", i, i.Identifier, i.Identifier.ValueText); break;
                case EnumDeclarationSyntax e: Add(outp, tree, text, "enum", e, e.Identifier, e.Identifier.ValueText); break;
                case DelegateDeclarationSyntax d: Add(outp, tree, text, "delegate", d, d.Identifier, d.Identifier.ValueText); break;
                case MethodDeclarationSyntax m: Add(outp, tree, text, "method", m, m.Identifier, m.Identifier.ValueText); break;
                case ConstructorDeclarationSyntax c: Add(outp, tree, text, "constructor", c, c.Identifier, c.Identifier.ValueText); break;
                case DestructorDeclarationSyntax d: Add(outp, tree, text, "destructor", d, d.Identifier, d.Identifier.ValueText); break;
                case OperatorDeclarationSyntax o: Add(outp, tree, text, "operator", o, o.OperatorToken, o.OperatorToken.ValueText); break;
                case ConversionOperatorDeclarationSyntax c: Add(outp, tree, text, "conversionOperator", c, c.Type.GetFirstToken(), c.Type.ToString()); break;
                case PropertyDeclarationSyntax p: Add(outp, tree, text, "property", p, p.Identifier, p.Identifier.ValueText); break;
                case IndexerDeclarationSyntax x: Add(outp, tree, text, "indexer", x, x.ThisKeyword, "this"); break;
                case EventDeclarationSyntax e: Add(outp, tree, text, "event", e, e.Identifier, e.Identifier.ValueText); break;
                case EventFieldDeclarationSyntax ef:
                    foreach (var v in ef.Declaration.Variables) Add(outp, tree, text, "event", ef, v.Identifier, v.Identifier.ValueText);
                    break;
                case FieldDeclarationSyntax f:
                    foreach (var v in f.Declaration.Variables) Add(outp, tree, text, "field", f, v.Identifier, v.Identifier.ValueText);
                    break;
                case EnumMemberDeclarationSyntax em: Add(outp, tree, text, "enumMember", em, em.Identifier, em.Identifier.ValueText); break;
            }
        }
        return outp;
    }

    static string Dump(string file, string rel)
    {
        var all = new List<Decl>();
        string err = "";
        try
        {
            var text = File.ReadAllText(file);
            var syms = Regex.Matches(text, @"^[ \t]*#[ \t]*(?:if|elif)\b(.*)$", RegexOptions.Multiline)
                .SelectMany(m => Regex.Matches(m.Groups[1].Value, @"[A-Za-z_][A-Za-z0-9_]*").Select(x => x.Value))
                .Where(s => s != "true" && s != "false").Distinct().OrderBy(s => s, StringComparer.Ordinal).ToList();
            var seen = new HashSet<(string, string, int)>();
            foreach (var pass in new[] { new List<string>(), syms })
            {
                foreach (var d in Pass(text, rel, pass))
                {
                    if (seen.Add((d.Kind, d.Name, d.Line))) all.Add(d);
                }
                if (syms.Count == 0) break;
            }
        }
        catch (Exception e) { err = e.GetType().Name + ": " + e.Message; }
        all.Sort((a, b) => a.Line != b.Line ? a.Line.CompareTo(b.Line) : a.Col != b.Col ? a.Col.CompareTo(b.Col) : string.CompareOrdinal(a.Name, b.Name));
        var sb = new StringBuilder();
        sb.Append("{\"tool\":\"roslyn\",\"version\":").Append(Q(typeof(CSharpSyntaxTree).Assembly.GetName().Version.ToString()))
          .Append(",\"path\":").Append(Q(rel)).Append(",\"error\":").Append(Q(err)).Append(",\"decls\":[");
        for (int i = 0; i < all.Count; i++)
        {
            var d = all[i];
            if (i > 0) sb.Append(',');
            sb.Append("{\"kind\":").Append(Q(d.Kind)).Append(",\"name\":").Append(Q(d.Name))
              .Append(",\"line\":").Append(d.Line).Append(",\"col\":").Append(d.Col)
              .Append(",\"end_line\":").Append(d.EndLine).Append(",\"lead_line\":").Append(d.LeadLine)
              .Append(",\"lead_col\":").Append(d.LeadCol).Append(",\"doc_line\":").Append(d.DocLine)
              .Append(",\"doc_end_line\":").Append(d.DocEndLine).Append(",\"doc_text\":").Append(Q(d.DocText))
              .Append(",\"prefix_doc_line\":").Append(d.PrefixDocLine).Append('}');
        }
        return sb.Append("]}").ToString();
    }

    static int Main(string[] args)
    {
        if (args.Length == 1) { Console.WriteLine(Dump(args[0], args[0])); return 0; }
        if (args.Length == 4 && args[0] == "-root" && args[2] == "-list")
        {
            foreach (var rel in File.ReadAllLines(args[3]))
                if (rel.Length > 0) Console.WriteLine(Dump(Path.Combine(args[1], rel), rel));
            return 0;
        }
        Console.Error.WriteLine("usage: RoslynDocDump FILE.cs | -root DIR -list PATHS");
        return 2;
    }
}
