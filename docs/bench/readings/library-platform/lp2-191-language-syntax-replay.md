LP2-191 verdict: PASS as a grading row. Each language has its grade: Ruby proven, Kotlin ceiling, PHP partial.

# `check` for Kotlin, PHP and Ruby against each language's own parser

Run on 2026-12-25. Ruby meets the proven bar. Kotlin is a ceiling: 3 false alarms in 256 accepted originals (0.0117, above 0.01). PHP is partial: 26 uncovered cases. The sample sizes are met for all three. No reader or grammar changed. No capability cell changed, LP2-202 records them.

## Judges

- Language: Kotlin, Parser: PSI of the kotlinc 2.2.20 distribution on JDK 21.0.13, accepted: no error element, rejected: an error element, other: the parser threw
- Language: PHP, Parser: `php -n -l`, PHP 8.4.23 static build, accepted: exit 0, rejected: a parse error, other: a compile error
- Language: Ruby, Parser: Prism bundled with Ruby 4.0.10, accepted: parse succeeds, rejected: parse errors, other: not used

No source was run.

## Subjects

- Language: Kotlin, Project: square/okhttp, License: Apache-2.0, Commit: d2dd1806973f7355b07a45fb1ef6a1bcfc094fdb
- Language: Kotlin, Project: square/okio, License: Apache-2.0, Commit: 2d23125790aa7a8496f476da5e232819ed1e989f
- Language: Kotlin, Project: Kotlin/kotlinx.coroutines, License: Apache-2.0, Commit: 5f8900478a8e20c073145b1608fbc71fe3d7378b
- Language: PHP, Project: guzzle/guzzle, License: MIT, Commit: b51ac707cfa420b7bfd4e4d5e510ba8008e822b4
- Language: PHP, Project: Seldaek/monolog, License: MIT, Commit: 10d85740180ecba7896c87e06a166e0c95a0e3b6
- Language: PHP, Project: symfony/console, License: MIT, Commit: 66c1440edf6f339fd82ed6c7caa76cb006211b44
- Language: Ruby, Project: sinatra/sinatra, License: MIT, Commit: 7b50a1bbb5324838908dfaa00ec53ad322673a29
- Language: Ruby, Project: rack/rack, License: MIT, Commit: b68251c03788ff39d4a4b25424df7360426e4afd
- Language: Ruby, Project: jekyll/jekyll, License: MIT, Commit: 1f319fb273b6cdf876bc6edd38d7477935cdda8c

## Method

`calibration/oracles/lang-library/syntax_replay/replay.rb` takes the dialect, the file glob and the judge command. The sample is the 256 files of each language with the lowest SHA-256 of `<project folder>/<path>`, out of 1854 Kotlin, 557 PHP and 400 Ruby files. Each file gives its original and up to two mutants of each class, at sites chosen by digest:

- close: one quote or closing bracket is removed
- trunc: the file is cut inside a word
- stray: ` ]` or ` @` goes after the first word of a line
- op: an operator or separator is written twice

The site patterns are for code. The GitLab CI script's `stray` and `op` patterns are for YAML keys and lists.

Two full runs from empty work folders gave the same receipt byte for byte. One run took under 4 minutes with 3 judge processes.

## Result

<!-- lx3-syntax-table:begin -->
Replay population: 6893 cases, 6893 applicable, 0 with no edit site, 768 accepted originals, 0 rejected originals, 5129 rejected mutants.

| Dialect | Accepted originals | False alarms | Accepted mutants with an error | Raw detected / rejected mutants | Uncovered | State |
|---|---:|---:|---:|---:|---:|---|
| kotlin | 256 | 3 | 1 | 1539 / 1690 | 0 | ceiling |
| php | 256 | 0 | 0 | 1723 / 1723 | 26 | partial |
| ruby | 256 | 0 | 0 | 1709 / 1716 | 0 | proven |
<!-- lx3-syntax-table:end -->

Per-case receipt SHA-256 `d06eab87411dd4f3bc73c74c8334c14dbf6c2ec486e0cce18757c1a6d41ade45`
Count receipt SHA-256 `1c15e6f982430b395b2334e47341949bd27b2bac41ca55735375012a2696321f`

The counts are in `lp2-191-language-syntax-replay-cases.json`.

## Constructs

Kotlin false alarms. Each was cut down to a hand-written case that the test pins.

- `actual constructor` on the line after the class name: 2 files, `okio/src/jvmMain/kotlin/okio/ByteString.kt` line 63 and `okio/src/nonAppleMain/kotlin/okio/ByteString.kt` line 57. The same header on one line reads clean.
- A call named `catch` with a type argument, at the start of a line with no receiver: 1 file, `kotlinx-coroutines-core/common/test/flow/operators/FlowOnTest.kt` line 128.

The one Kotlin accepted mutant with an error is a mutant of the first `ByteString.kt` and carries the original's false alarm.

Kotlin misses, 151 of 1690: 112 trunc, 20 op, 15 stray, 4 close. They were not traced to constructs. The rate is 0.911.

PHP uncovered: all 26 are op mutants with a doubled comma in an array. `php -l` parses them and refuses them with a compile error, so they are not a syntax verdict. `check` reports an error on all 26.

Ruby misses, 7 of 1716:

- a removed delimiter leaves an invalid regexp literal (2)
- a removed quote (3, one turns the rest of the line into a comment)
- a doubled `%` before a `%Q` literal (1)
- a cut inside a heredoc leaves it unterminated (1)

## Not proven

- Files outside the sample and the nine projects.
- Kotlin scripts (`.kts`) and PHP or Ruby under other file names.
- Column or line agreement of the errors. Only the presence of an error is graded.
- Older language versions. Each judge is one release.
