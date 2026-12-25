# LP2-187: review reads C# tests

## Method

`TestCSharpTestsAgreeWithRoslyn` in `pkg/lang/view` reads every `.cs` file of three projects.
Roslyn from .NET SDK 10.0.401 parses the same files with `calibration/oracles/lang-library/lp2-187`.
Each project is a depth 1 clone. No sampling of files.

| Project | Framework | License | Commit |
|---|---|---|---|
| FluentValidation/FluentValidation | xUnit | Apache-2.0 | 5903fa65863ec66dabf10646b9c09b33130a03e8 |
| nodatime/nodatime | NUnit | Apache-2.0 | b1dc3ad9ffe5b09f4b205578c62bf648c119092f |
| CommunityToolkit/dotnet | MSTest | MIT | b135626dd54d33b8f05f2ff31591592c004aa848 |

Build the lister with `dotnet build -c Release` in a scratch copy of its folder.
Run the test with `CSHARP_CORPUS` set to the folder of clones and `CSHARP_LISTER` set to the built `ListTests.dll`.

Faults are seeded from Roslyn positions, not from the reader. The rule takes every step-th
test of a project in path order, with step equal to tests divided by 40. Each taken test gets
up to four faults: delete, skip, rename, and one assertion statement replaced by `;`.
A skip is a `Skip` argument on a bare `Fact` or `Theory`, else an `Ignore` attribute.

## Result

| Measure | Result | Mark |
|---|---|---|
| Files read whose test methods equal Roslyn's list | 1042 of 1042 (1.000) | 1.000 |
| Tests in those files | 3198 | |
| Seeded faults | 472 | at least 300 |
| Seeded faults reported on the faulted test | 472 of 472 | all |
| Reports on untouched tests, per fault and on unchanged files | 0 | 0 |

The faults are 122 deletes, 122 skips, 122 renames and 106 weakenings.
1 delete reads as renamed, because another test of the file has the same body.

54 files give an unknown and are outside the 1.000: 53 `conditional-directives`
(38 in CommunityToolkit, 15 in nodatime) and 1 syntax error in CommunityToolkit.

## Rules

- An assertion is an invocation on a receiver whose last name starts or ends with `Assert`,
  such as `CollectionAssert`, or of a method whose name starts with `Should` or `Verify`.
- A file that never writes a test attribute name has no tests, also when it cannot be read.

## Not proven

- An attribute derived from a test attribute, or a `using` alias of one, is not seen by the reader or the lister.
- A class `Ignore` on another part of a partial class or on a base class does not skip.
- An `Ignore` argument of `Test` or `TestCase` does not count as a skip.
- A dropped argument or a shorter assertion chain does not count as weakened.
