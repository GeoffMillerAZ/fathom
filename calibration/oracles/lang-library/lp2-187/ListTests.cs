// Lists the xUnit, NUnit and MSTest methods of the C# files named on stdin with
// Roslyn. Offsets are UTF-16 code units of the file text without its mark.
using System;
using System.IO;
using System.Linq;
using Microsoft.CodeAnalysis;
using Microsoft.CodeAnalysis.CSharp;
using Microsoft.CodeAnalysis.CSharp.Syntax;

string[] testNames = { "Fact", "Theory", "Test", "TestCase", "TestCaseSource", "TestMethod", "DataTestMethod" };

string Short(NameSyntax name)
{
    var simple = name switch
    {
        QualifiedNameSyntax q => q.Right,
        AliasQualifiedNameSyntax a => a.Name,
        _ => (SimpleNameSyntax)name,
    };
    var text = simple.Identifier.Text;
    return text.EndsWith("Attribute") ? text[..^9] : text;
}

bool Skipped(SyntaxList<AttributeListSyntax> lists) => lists.SelectMany(l => l.Attributes).Any(a =>
    Short(a.Name) is "Ignore" or "Explicit" ||
    Short(a.Name) is "Fact" or "Theory" && a.ArgumentList != null &&
    a.ArgumentList.Arguments.Any(x => x.NameEquals?.Name.Identifier.Text == "Skip"));

bool Asserts(InvocationExpressionSyntax call)
{
    string name = "", receiver = "";
    switch (call.Expression)
    {
        case MemberAccessExpressionSyntax m:
            name = m.Name.Identifier.Text;
            var on = m.Expression.ToString();
            if (!on.Contains('(')) receiver = on[(on.LastIndexOfAny(new[] { '.', ':' }) + 1)..].Trim();
            break;
        case SimpleNameSyntax s: name = s.Identifier.Text; break;
        case MemberBindingExpressionSyntax b: name = b.Name.Identifier.Text; break;
    }
    return receiver.StartsWith("Assert") || receiver.EndsWith("Assert") || name.StartsWith("Should") || name.StartsWith("Verify");
}

string line;
while ((line = Console.ReadLine()) != null)
{
    var tree = CSharpSyntaxTree.ParseText(File.ReadAllText(line));
    var ok = !tree.GetDiagnostics().Any(d => d.Severity == DiagnosticSeverity.Error);
    Console.WriteLine($"file\t{line}\t{(ok ? "true" : "false")}");
    foreach (var method in tree.GetRoot().DescendantNodes().OfType<MethodDeclarationSyntax>())
    {
        var attributes = method.AttributeLists.SelectMany(l => l.Attributes).ToList();
        if (!attributes.Any(a => testNames.Contains(Short(a.Name)))) continue;
        var types = method.Ancestors().OfType<TypeDeclarationSyntax>().Reverse().ToList();
        var name = string.Join("", types.Select(t => t.Identifier.Text + ".")) + method.Identifier.Text;
        var skipped = Skipped(method.AttributeLists) || types.Any(t => Skipped(t.AttributeLists));
        // A skip is seeded as a Skip argument where the attribute takes one.
        var fact = attributes.FirstOrDefault(a => Short(a.Name) is "Fact" or "Theory");
        var skipAt = method.SpanStart;
        var skipText = "[Ignore] ";
        if (fact != null && fact.ArgumentList == null) { skipAt = fact.Name.Span.End; skipText = "(Skip = \"seeded\")"; }
        var body = (SyntaxNode)method.Body ?? method.ExpressionBody;
        var drop = body?.DescendantNodes().OfType<ExpressionStatementSyntax>()
            .FirstOrDefault(s => s.DescendantNodes().OfType<InvocationExpressionSyntax>().Any(Asserts));
        Console.WriteLine(string.Join("\t", "test", line, name, method.FullSpan.Start, method.Span.End,
            method.Identifier.SpanStart, skipped ? "true" : "false", drop?.SpanStart ?? -1, drop?.Span.End ?? -1, skipAt, skipText));
    }
}
