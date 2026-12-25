LP2-184 verdict: MISS

# LP2-184 C# delta entries against Roslyn

Two readings, both on 2026-12-25. Each missed two marks, so `delta` and `review` stay closed
for C#. The judge is Roslyn (`Microsoft.CodeAnalysis.CSharp` 5.9.0, .NET SDK 10.0.401,
language version Preview).

## Second reading

Made with the reader after the two causes of the first reading were fixed.
None of the three subjects is in either earlier C# reading. A second run of the same pins
gave the same numbers.

| Mark | Needed | Read | Result |
|---|---|---|---|
| Valued declarations that agree | all of at least 5,000 | 47,460 of 47,462 | **missed, 2 disagree** |
| Recorded commits | at least 150 | 180 | met |
| Wrong entries | 0 | 2,765 of 11,932 | **missed** |
| Changed eligible declarations listed | at least 0.95 of at least 300 | 5,425 of 5,633 (0.963) | met |

| Project | Pin |
|---|---|
| quartznet/quartznet | `0c511345ce4c69686a8896321d77a1903d5f48a0` |
| spectreconsole/spectre.console | `300c5746a49c1fcb7f7d3ed6471c046ba06fe1f9` |
| nodatime/nodatime | `b1dc3ad9ffe5b09f4b205578c62bf648c119092f` |

Values, over every tracked `.cs` file at the pin:

| Project | Files | Conditional | Valued | Agree |
|---|---:|---:|---:|---:|
| quartznet | 2,406 | 4 | 37,199 | 37,199 |
| spectre.console | 476 | 21 | 5,514 | 5,514 |
| NodaTime | 492 | 60 | 4,749 | 4,747 |

Entries, over the newest 60 non-merge commits below each pin that touch a `.cs` file:

| Project | Files | Conditional | Entries | Wrong | Changed | Listed |
|---|---:|---:|---:|---:|---:|---:|
| quartznet | 644 | 3 | 5,646 | 0 | 4,294 | 4,204 |
| spectre.console | 214 | 10 | 867 | 0 | 796 | 781 |
| NodaTime | 844 | 138 | 5,419 | 2,765 | 543 | 440 |

Misses by kind: 41 methods, 84 types, 3 constructors, 77 properties, 1 indexer, 2 operators.

### Causes

1. All 2,765 wrong entries are in one NodaTime commit,
   `89ad4e98e46b9e0be64389c6706e24ee77ba1077`, which changes block namespaces to file-scoped
   ones. The reader puts the two forms into the context value differently, so it lists
   declarations as `changed` when their tokens and context are equal to Roslyn. 2,764 are
   of this form. One more entry there has a range Roslyn has no declaration at (cause 2).
2. In `src/NodaTime.Test/DurationTest.Operators.cs` the range of
   `OperatorDivision_Int64` at line 77 left out the `[Test]` attribute before it, which
   follows `#region operator /`. The grammar reads the text of a region line that ends in a
   slash on into the next line. That line was lost, so the class at line 11 had 1,743 tokens
   where Roslyn has 1,746. The three it lacked are `[`, `Test` and `]`. These are both
   disagreeing values of this reading.

## First reading

| Mark | Needed | Read | Result |
|---|---|---|---|
| Valued declarations that agree | all of at least 5,000 | 10,374 of 10,376 | missed |
| Recorded commits | at least 150 | 180 | met |
| Wrong entries | 0 | 34 of 18,291 | missed |
| Changed eligible declarations listed | at least 0.95 of at least 300 | 15,465 of 15,816 (0.978) | met |

Subjects: autofac/Autofac `4cb8569a2a050c5079e6d5402f4569c8caa6266b`, restsharp/RestSharp
`6da3160c6a201af4ae4189ef865ca063cb66aa68` and FluentValidation/FluentValidation
`5903fa65863ec66dabf10646b9c09b33130a03e8`.

Causes: the reader held one `>>` token where two type argument lists close (2 values in
Autofac). It listed a C# 14 `extension` block as a method (all 34 wrong entries, in
RestSharp).

Both are fixed. Read again as a development check, Autofac values agree 6,234 of 6,234.
RestSharp has 0 wrong entries and lists 1,531 of 1,949 (0.786), because a file with an
`extension` block now reads unknown.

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

The entries of both readings come from a build that compares C#. It admits C# as Java is
admitted, with these differences. A file with `#if`, `#elif`, `#else`, `#endif` or an
`extension` block was not compared, and neither was a side with nothing valued. A namespace
was not counted. Partial types with a repeated signature value read unknown unless every
value was equal. That build is not in this repository, because the views stay closed.
`calibration/oracles/lang-library/lp2-184` holds the judge and the grader. The grader's
`values` mode needs the overlay and its `commits` mode needs a build that compares C#.

## Repaired since the second reading

No third reading was taken, so the verdict stays MISS.

1. A file-scoped namespace and a block namespace of one name now give one context value.
2. A region, error or warning line that ends in a slash or backslash is parsed without it,
   so the attribute after it belongs to its declaration.

A development check, not a reading, ran NodaTime again at the same pin. Values agree 4,749
of 4,749. Over the same 60 commits, 0 of 2,655 entries are wrong. Listed stays 440 of 543.

## Next

1. Run the marks again on three projects that are in no C# reading.

## Limits

- No control planted a false entry or a false value.
- An entry that joins two declarations of one name passes when both are really gone and new.
- The misses were not traced one by one.
- A region line with `/*` inside its text still reads as a syntax error, so the file has no
  fingerprint.
