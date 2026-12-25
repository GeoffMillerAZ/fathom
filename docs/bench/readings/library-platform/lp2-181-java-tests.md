# LP2-181: review reads Java tests

## Method

`TestJavaTestsAgreeWithJavac` in `pkg/lang/view` reads every `.java` file of four projects.
javac 21 parses the same files with `calibration/oracles/lang-library/lp2-181/ListTests.java`.
Each project is a depth 1 clone. All four are Apache-2.0.

| Project | Commit |
|---|---|
| google/gson | e44a74aa314719656369f5f6773fe0d358f8a8cd |
| apache/commons-lang | 9f8fbc028f3d2b85c851fd1f194331cbe2eb0bd2 |
| apache/commons-csv | 67bc619ae41e1ebf9dcb9fe087e7dc1b43f745f3 |
| apache/commons-cli | dd32fcc838cc5f7ad19e9848d0fc964a6013b345 |

Run it with `JAVA_CORPUS` set to the folder of clones and `JAVA_HOME` set to a JDK.

Faults are seeded from javac positions, not from the reader. The rule takes every step-th
test of a project in path order, with step equal to tests divided by 40. Each taken test gets
up to four faults: delete, `@Disabled`, rename, and one assert statement replaced by `;`.

## Result

| Measure | Result | Mark |
|---|---|---|
| Files read whose annotated methods equal javac's list | 1082 of 1082 (1.000) | 1.000 |
| Seeded faults | 672 | at least 300 |
| Seeded faults reported on the faulted test | 672 of 672 | all |
| Reports on untouched tests, per fault and on unchanged files | 0 | 0 |

The faults are 169 deletes, 169 disables, 169 renames and 165 weakenings.
1 delete reads as renamed, because another test of the file has the same body.
This is the rule the Go reader follows.

6 files were not read and give an unknown: 4 `junit3` in commons-cli, and 1 `junit3` and
1 `parse-failed` in commons-lang. They are outside the 1.000.

A class with a superclass and a public void `test` method without a parameter or a test
annotation reads `junit3`. The commons-lang `junit3` file is `MethodUtilsTest`. It holds
JUnit 5 tests and reflection fixtures of that shape, so its tests read unknown.

## Not proven

- A test annotation composed from another annotation is not seen, by the reader or the lister.
- A JUnit 3 class with no test method of its own, under a base not named `*TestCase`, is not known as JUnit 3.
- Conditional annotations such as `@DisabledOnOs` do not count as a skip.
- A dropped `expected` argument or a shorter assertion chain does not count as weakened.
