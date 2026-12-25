LP2-47d verdict: PASS

# Authored Java identifier ranges

The oracle is JavaParser 3.28.2 at `BLEEDING_EDGE` over the guava, retrofit and
gson subjects pinned in `calibration/oracles/deps-java/pins.json`. A file is
native-accepted when it parses. An occurrence is an identifier token, or the
token of a `SimpleName` or `Name` node, except the inferred type `var`.

| Measure | Java | Bar |
|---|---:|---:|
| Native-accepted files | 1,181 | at least 1,000 |
| Files read | 1,176 (0.996) | at least 0.95 |
| Files read with exactly the native ranges | 1,176 of 1,176 | all |
| Name ranges in those files | 368,611 | |

The comparison covers every name range of a file at once, so it covers every
distinct name in it. The staged input has SHA-256
`64dceb04c4a29e24d47af76395a4c906712da3a3dcf0ad4599812354855aadb6`.

The 5 accepted files that are not read are guava `syntax-error` skips from
grammar recovery. The subjects hold no file the parser refuses. Comment and
string match counts have no native grade.

The rules were fitted on these subjects. No held-out repository was graded.
Forms the subjects do not hold are not proven.

LP2-185 records this reading in the capability table.

## Reproduce

Use JDK 21 and `javaparser-core-3.28.2.jar` with the digest in the pins file.
Check out each subject at its pin into one folder per subject name, outside this
repository.

```sh
java -cp javaparser-core-3.28.2.jar calibration/oracles/lang-library/lp2-47d/TokenDump.java \
  "$CORPUS" guava:guava:611 retrofit:.:306 gson:.:264 > java.jsonl
FATHOM_LP247D_INPUT="$PWD/java.jsonl" \
  go test -race -count=1 -v ./pkg/lang/view -run '^TestJavaOccurrencesAgreeWithJavaParser$'
```
