// The LP2-194 oracle: the byte ranges of every Roslyn identifier token of each
// .cs file under the given folders, one JSON row per file.
//
//   TokenDump <corpus> <folder>... > csharp.jsonl
//
// Preprocessor symbols are not defined. Tokens of comments and directives are
// trivia and are not listed. A file with a parse error or bytes that are not
// UTF-8 is not accepted.
using System.Text;
using System.Text.Json;
using Microsoft.CodeAnalysis;
using Microsoft.CodeAnalysis.CSharp;

var utf8 = new UTF8Encoding(false, true);
var options = new CSharpParseOptions(LanguageVersion.Preview, DocumentationMode.Parse);
foreach (var folder in args.Skip(1))
{
    var files = Directory.GetFiles(Path.Combine(args[0], folder), "*.cs", SearchOption.AllDirectories);
    Array.Sort(files, StringComparer.Ordinal);
    foreach (var file in files)
    {
        var bytes = File.ReadAllBytes(file);
        var accepted = false;
        var names = new List<int[]>();
        try
        {
            var text = utf8.GetString(bytes);
            var tree = CSharpSyntaxTree.ParseText(text, options);
            accepted = !tree.GetDiagnostics().Any(d => d.Severity == DiagnosticSeverity.Error);
            int chars = 0, offset = 0;
            foreach (var token in tree.GetRoot().DescendantTokens())
            {
                if (!token.IsKind(SyntaxKind.IdentifierToken) || token.Span.Length == 0) continue;
                offset += utf8.GetByteCount(text.AsSpan(chars, token.SpanStart - chars));
                chars = token.SpanStart;
                names.Add([offset, offset + utf8.GetByteCount(text.AsSpan(chars, token.Span.Length))]);
            }
        }
        catch (DecoderFallbackException) { }
        var path = Path.GetRelativePath(args[0], file).Replace('\\', '/');
        Console.WriteLine(JsonSerializer.Serialize(new { path, source = bytes, accepted, names }));
    }
}
