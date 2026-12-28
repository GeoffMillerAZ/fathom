LP2-193 verdict: PASS

# `check` for Java against javac's parser

Run on 2026-12-25. Java meets every part of the proven bar. No capability cell changed, LP2-202 records them.

## Judge

`calibration/oracles/lang-library/syntax_replay/JavaParse.java` calls `JavacTask.parse` of JDK 21.0.13 with `-proc:none`. A file is accepted when the parser gives no error diagnostic, rejected when it gives one and other when it throws. No source was run.

## Subjects

- Project: google/guava, License: Apache-2.0, Commit: 8828ed0cfa6f7c2b396982d87648854f5e8fc7a1
- Project: google/gson, License: Apache-2.0, Commit: e44a74aa314719656369f5f6773fe0d358f8a8cd
- Project: square/retrofit, License: Apache-2.0, Commit: 15c73375c1bd118fcb8ddab24b77c95585b13269

## Method

The runner is `syntax_replay/replay.rb` of LP2-191 with the same four edit classes. The sample is the 256 files with the lowest SHA-256 of `<project folder>/<path>`, out of 3776 Java files. Two runs from empty work folders gave the same receipt byte for byte. One run took under 2 minutes.

## Result

<!-- lx3-syntax-table:begin -->
Replay population: 2293 cases, 2293 applicable, 0 with no edit site, 256 accepted originals, 0 rejected originals, 1593 rejected mutants.

| Dialect | Accepted originals | False alarms | Accepted mutants with an error | Raw detected / rejected mutants | Uncovered | State |
|---|---:|---:|---:|---:|---:|---|
| java | 256 | 0 | 0 | 1551 / 1593 | 0 | proven |
<!-- lx3-syntax-table:end -->

Per-case receipt SHA-256 `175eb6b6122d03739cc39e2e2127ac3a83ec52f9e3f95bfcc297e52af98433ce`
Count receipt SHA-256 `831451329eb158b113746939a69c6206c4e2b56a33167fa6257d94aaa8d3b523`

The counts are in `lp2-193-java-syntax-replay-cases.json`.

## Repaired construct

The first run had 0 false alarms, 0 uncovered cases, 1551 of 1593 detected and 5 accepted mutants with an error. All 5 were one construct: a `package-info.java` cut short inside its first annotation, which leaves marker annotations and no declaration. javac's parser accepts that and the pinned grammar does not. The varargs step of the reader now blanks such a file before the second parse. An annotation with an argument is not repaired: `@A(1)` alone is accepted by javac and still reads as an error. The sample holds no such case.

The other constructs of the older reading did not show here. Guava annotated varargs was already repaired and no file raised a false alarm.

## Misses

42 of 1593 rejected mutants read clean.

- 40 have `@` put after the first word of a line, so a type or a modifier's next word reads as an annotation name. An example shape is `public @ T f()`.
- 2 come from a removed quote or bracket. One of them leaves an illegal escape in a string. The other was not traced.

## Not proven

- The sample is three projects and 256 files. It holds no rejected original.
- The older corpus of `lx-3-check.md` was not rerun. Its 18 uncovered cases are not traced here.
