# LP2-184 C# delta entries against Roslyn

Read 2026-12-25. Two marks are missed, so `delta` and `review` stay closed for C#.
The judge is Roslyn (`Microsoft.CodeAnalysis.CSharp` 5.9.0, .NET SDK 10.0.401, language
version Preview). None of the three subjects was in the first C# reading.

| Mark | Needed | Read | Result |
|---|---|---|---|
| Valued declarations that agree | all of at least 5,000 | 10,374 of 10,376 | **missed, 2 disagree** |
| Recorded commits | at least 150 | 180 | met |
| Wrong entries | 0 | 34 of 18,291 | **missed** |
| Changed eligible declarations listed | at least 0.95 of at least 300 | 15,465 of 15,816 (0.978) | met |

## Subjects

| Project | Pin |
|---|---|
| autofac/Autofac | `4cb8569a2a050c5079e6d5402f4569c8caa6266b` |
| restsharp/RestSharp | `6da3160c6a201af4ae4189ef865ca063cb66aa68` |
| FluentValidation/FluentValidation | `5903fa65863ec66dabf10646b9c09b33130a03e8` |

## Values

Every tracked `.cs` file at the pin. A value agrees when the token texts the reader hashes
for its signature and body are Roslyn's tokens for the declaration at the same byte range.

| Project | Files | Conditional | Valued | Agree |
|---|---:|---:|---:|---:|
| Autofac | 720 | 33 | 6,234 | 6,232 |
| RestSharp | 257 | 27 | 1,826 | 1,826 |
| FluentValidation | 219 | 4 | 2,316 | 2,316 |

The two disagreements are a class and its constructor at
`src/Autofac/Core/InternalReflectionCaches.cs` lines 17 and 23. The reader holds one `>>`
token where Roslyn holds `>` and `>` to close two type argument lists. A short generic
initializer written by hand did not show it. No false equal value was seen.

## Delta entries

The sample is the newest 60 non-merge commits below each pin that touch a `.cs` file. Each
changed file is compared with its first parent, without rename detection.

| Project | Commits | Files | Conditional | Entries | Wrong | Changed | Listed |
|---|---:|---:|---:|---:|---:|---:|---:|
| Autofac | 60 | 1,610 | 90 | 15,257 | 0 | 13,538 | 13,431 |
| RestSharp | 60 | 492 | 100 | 2,271 | 34 | 1,949 | 1,717 |
| FluentValidation | 60 | 144 | 12 | 763 | 0 | 329 | 317 |

All 34 wrong entries are one form. The reader does not know the C# 14 `extension` block. It
lists the block as a method named `extension` and lists none of its members, with no syntax
error. RestSharp alone lists 0.881.

Misses by kind: 247 methods, 100 types, 4 constructors.

## How the grader decides

Roslyn names every type and member. A declaration is changed when the other side has none
of its kind and name path with equal tokens. An entry is wrong when Roslyn has no
declaration at its range. It is also wrong when Roslyn finds equal tokens and equal context
on both sides for what it calls added, removed or changed. Context is the enclosing type
headers, the namespace, the file's usings and global attributes, and the directives before
the declaration.

Fields, enum members and field-like events are not eligible. A file with a conditional
directive on either side is not eligible, and an entry for one would count as wrong.

## What was measured

The entries come from a build that compared C# and was not landed. It admitted C# as Java
is admitted, with three differences. A file with `#if`, `#elif`, `#else` or `#endif` was
not compared. A namespace was not counted. Repeated type names paired only by distinct
signatures. `calibration/oracles/lang-library/lp2-184` holds the judge and the grader. The
grader's `commits` mode reads nothing for C# until `view.Delta` compares it.

## Next

1. Read `extension` blocks in the C# reader, or give their file no value.
2. Split the `>>` that closes two type argument lists.
3. Run the marks again on three projects that are in neither C# reading.

## Limits

- No control planted a false entry or a false value.
- An entry that joins two declarations of one name passes when both are really gone and new.
- The misses were not traced one by one.
