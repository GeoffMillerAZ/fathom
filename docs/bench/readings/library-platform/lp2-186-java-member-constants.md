LP2-186 verdict: PASS

# Java interface constants and annotation type elements

The Java dialect now emits a symbol for each constant declared in an interface
or annotation type and for each annotation type element. A constant is never the
parent of another symbol, so methods of anonymous classes in its initializer
keep their keys. Both readings below were run on the final code.

## Subjects

The three pinned Java projects of `calibration/oracles/lx-docspan/pools.json`,
read whole: google/guava at `c5b5a383`, square/retrofit at `3ab0f1a2` and
apache/maven at `2bdd9fdd`, 4563 files. None is reserved. JDK 25.0.5.

## javac comparison

Truth is javac's parse tree (`JavacTask.parse`): every variable member of an
interface or annotation type and every method member of an annotation type. No
file had a parse error. The symbols counted are those the changed binary emits
and the parent binary (`d7845ed37`) does not, so an invented symbol is any new
one that javac does not list. A match is one symbol with the same path, simple
name, start line and end line. The start line is the line of the name, which is
the line of every fathom symbol.

| Subject | Constants | Elements | javac | Matched | Missed | Invented |
|---|---:|---:|---:|---:|---:|---:|
| google/guava | 4 | 48 | 52 | 52 | 0 | 0 |
| square/retrofit | 0 | 27 | 27 | 27 | 0 | 0 |
| apache/maven | 110 | 0 | 110 | 110 | 0 | 0 |
| all | 114 | 75 | 189 | 189 | 0 | 0 |

The share is 189/189, 1.000. In 10 maven declarations javac's declaration
starts on a line above the name, at a modifier or annotation. The symbol starts
at the name line, as a class field does. The start lines compared here are
name lines. Against the line of the first modifier or annotation, 179 of 189
would match.

## Existing symbols

The parent binary emits 141727 symbols over these files. The changed binary
keeps every one with the same key, kind, name, start and end line. 13 of them
have a new context fingerprint and no other change. All new symbols have
fingerprints.

## Frozen doc span pool

The Java part only. JavaParser 3.28.2 wrote the native records. The population
built from them equals the committed digest in `population/digests.json`.

| Would bind | Bound | Wrong bindings | Shortfalls | Inconclusive |
|---:|---:|---:|---:|---:|
| 18500 | 18500 | 0 | 0 | 0 |

The grade reads PROVEN. It was 18451 of 18500 with 49 shortfalls. The two
skipped files are generated and hold no positive.

| Files | Selected | Matched | Native rejected | Outside dispatch |
|---|---:|---:|---:|---:|
| Java pool files, LP2-186 | 4563 | 4561 | 0 | 2 |

The `java/docspan` capability cell stays `partial`. A proven cell needs every
selected file, and 2 generated files are outside dialect dispatch.

## Names

A constant is a `JavaField` with a bare name, as a class field is. An element is
a `JavaMethod` named `Annotation.element`.
