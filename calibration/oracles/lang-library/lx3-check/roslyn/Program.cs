using System;
using System.IO;
using System.Linq;
using System.Text.Json;
using Microsoft.CodeAnalysis;
using Microsoft.CodeAnalysis.CSharp;
Console.WriteLine(JsonSerializer.Serialize(args.Select(path => !CSharpSyntaxTree.ParseText(File.ReadAllText(path), new CSharpParseOptions(LanguageVersion.Preview))
  .GetDiagnostics().Any(d => d.Severity == DiagnosticSeverity.Error))));
