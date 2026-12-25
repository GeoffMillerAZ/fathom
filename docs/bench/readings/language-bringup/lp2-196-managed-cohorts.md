# Java and C# cohorts

Read on 2026-12-25 (LP2-196). Fixtures are in `pkg/lang/testdata/cohorts/`. The recorded compiler answers are in
`managed-verdicts.json` there. The judge is `calibration/oracles/lang-library/lp2-196/judge.py`.

Judges: javac 25.0.5.1 (Temurin 25) with `--release`, and Roslyn csc 5.9.0 (.NET SDK 10.0.401) with `-langversion`.
C# compiled against the .NET 10 reference assemblies.

A construct passes when its compiler accepts the fixture at the first release of its range, and the reader reads it
with no syntax error and the expected symbols.

| Cohort | Constructs | Pass |
|---|---|---|
| java-10 | local_variable_type_inference | 1 of 1 |
| java-14 | switch_expression | 1 of 1 |
| java-15 | text_block | 1 of 1 |
| java-16 | record_declaration, instanceof_pattern | 2 of 2 |
| java-17 | sealed_interface | 1 of 1 |
| java-21 | record_pattern, switch_pattern | 2 of 2 |
| java-22 | unnamed_variable | 1 of 1 |
| java-25 | compact_source_file | 1 of 1 |
| csharp-8 | switch_expression, using_declaration | 2 of 2 |
| csharp-9 | record_declaration, top_level_statements | 2 of 2 |
| csharp-10 | file_scoped_namespace, global_using | 2 of 2 |
| csharp-11 | raw_string_literal, list_pattern | 2 of 2 |
| csharp-12 | collection_expression, primary_constructor | 2 of 2 |
| csharp-13 | params_collection | 1 of 1 |
| csharp-14 | field_keyword | 1 of 1 |

All 22 fixtures were also refused one release earlier. For C# 8 the earlier release is 7.3.

Limits:

- Each construct has one small fixture. It does not cover every form of the construct.
- A range that spans several releases was compiled at its first release only.
- A release outside every range stays unmeasured.
- The reader names no local function, so a local function is not an expected symbol.
