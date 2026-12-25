LP2-194 verdict: PASS

# Authored C# identifier ranges

The oracle is the identifier tokens of Roslyn (Microsoft.CodeAnalysis.CSharp
5.9.0, language version Preview, no preprocessor symbols). A file is
native-accepted when it parses with no error. Tokens in comments and directives
are not listed.

| Project | Commit | Accepted files |
|---|---|---:|
| App-vNext/Polly | 2f2627dd1dc7e28d3112aef375ad55f4152c45fb | 802 |
| serilog/serilog | f951c20cbccf2154eb09920437bd95e8b37f75c0 | 823 |
| JamesNK/Newtonsoft.Json | 4e13299d4b0ec96bd4df9954ef646bd2d1b5bf2a | 944 |

| Measure | C# | Bar |
|---|---:|---:|
| Native-accepted files | 2,569 | at least 1,000 |
| Accepted files without conditional directives | 1,889 | |
| Files read | 1,877 (0.994) | at least 0.95 |
| Files read with exactly the native ranges | 1,877 of 1,877 | all |
| Name ranges in those files | 219,406 | |

The comparison covers every name range of a file at once, so it covers every
distinct name in it. The staged input has SHA-256
`6dd9450b08a095d8f8f78c4b8a564972ee87e856d2e5c06dbc5c14d344afe93a`.

680 accepted files hold `#if`, `#elif` or `#else` and are skipped. The other 12
skips are `syntax-error` from grammar recovery, 9 in Newtonsoft.Json and 3 in
serilog. Comment and string match counts have no native grade.

The rules were fitted on these projects. No held-out repository was graded.
Forms the projects do not hold are not proven. Hand-written probes against the
same oracle found two the grammar refuses: `allows ref struct` with a static
abstract operator, and an `extension` block.

## Reproduce

Use .NET SDK 10. Check out each project at its pin into `polly`, `serilog` and
`newtonsoft` under one folder outside this repository. Copy the two files of
`calibration/oracles/lang-library/lp2-194` to a build folder outside it too.

```sh
dotnet build -c Release -o bin
dotnet bin/TokenDump.dll "$CORPUS" polly serilog newtonsoft > csharp.jsonl
FATHOM_LP2194_INPUT="$PWD/csharp.jsonl" \
  go test -count=1 -v ./pkg/lang/view -run '^TestCSharpOccurrencesAgreeWithRoslyn$'
```
