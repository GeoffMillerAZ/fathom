# LP2-182 Java delta entries against javac

Read 2026-12-25. Every mark of the row is met, so `delta` and `review` compare Java.
The judge is javac 21.0.13.1. None of the three subjects was in the LX-54k reading.

## Subjects

| Project | Pin |
|---|---|
| mybatis/mybatis-3 | `b5f9844693e53d45f1add2e4be961acbca0d8458` |
| brettwooldridge/HikariCP | `a4d93f4f85517f90e632b795486d7102e933d7ff` |
| square/javapoet | `b9017a9503b76e11b4ad4c1a9f050e2d29112cb0` |

## Fingerprint values

Every `.java` file at the pin, judged by `calibration/oracles/java-fingerprints`.

| Project | Files | Declarations | With a value | Agree | Wrong |
|---|---:|---:|---:|---:|---:|
| mybatis-3 | 1,419 | 14,127 | 14,127 | 14,127 | 0 |
| HikariCP | 114 | 1,958 | 1,958 | 1,958 | 0 |
| javapoet | 39 | 1,166 | 1,153 | 1,153 | 0 |
| **Total** | **1,572** | **17,251** | **17,238** | **17,238** | **0** |

The 13 declarations with no value read `no-exact-node`.

## Delta entries

The sample is the newest 60 non-merge commits below each pin that touch a `.java` file. Each
changed file is compared with its first parent, without rename detection. The grader is
`calibration/oracles/lang-library/lp2-182`.

| Project | Commits | Files | Entries | Wrong | Changed declarations | Listed |
|---|---:|---:|---:|---:|---:|---:|
| mybatis-3 | 60 | 166 | 598 | 0 | 601 | 598 |
| HikariCP | 60 | 133 | 370 | 0 | 344 | 341 |
| javapoet | 60 | 166 | 779 | 0 | 777 | 758 |
| **Total** | **180** | **465** | **1,747** | **0** | **1,722** | **1,697 (0.985)** |

Marks: at least 5,000 values with 0 wrong, at least 150 commits, 0 wrong entries, and at least
0.95 of at least 300 changed declarations listed.

javac rejected a side of 2 javapoet files. They are not graded.

## How the grader decides

javac names every type, method and member field, enum constants and record components included.
A declaration is changed when the other side has none of its kind and name path with equal
scanner tokens. Of each name the larger of the two unmatched counts is the number changed.

An entry is wrong when javac has no declaration at its range. It is also wrong when javac finds
equal tokens and equal enclosing headers on both sides for what it calls added, removed or
changed. A control planted one false `changed` entry in each of 9 files and the grader reported 9.

## Limits

- The 25 missed declarations are 14 fields, 10 methods and 1 type. javapoet's residuals are
  16 `no-fingerprint` and 6 `unknown-occurrence`. The misses were not traced one by one.
- An entry that joins the wrong two declarations passes when both are really gone and new.
- Imports and the package name are not compared.
- No holdout was drawn.
