# LX-54k Java declaration fingerprints (development reading)

Development pool only. No holdout was drawn or read and no bars were preregistered, so the state is
partial and LX-54 stays open. Read 2026-12-23.

## Method

The judge is javac 21.0.13.1: its own scanner gives the token positions and `JavacTask.parse` with
`SourcePositions` gives each declaration's start, end, body and initializer. For every symbol with a
value, the expected signature and body values are hashed from javac's tokens over javac's ranges and
compared with the door's (`calibration/oracles/java-fingerprints`). Agreement means the node range and both values are identical.

| Subject (pin) | Files | Emitted | Eligible | Agree | Wrong |
|---|---:|---:|---:|---:|---:|
| guava `c5b5a383` | 3,227 | 76,582 | 76,554 | 76,554 | 0 |
| retrofit `3ab0f1a2` | 306 | 4,204 | 4,204 | 4,204 | 0 |
| gson `fcd41690` | 264 | 5,331 | 5,331 | 5,331 | 0 |
| **Total** | **3,797** | **86,117** | **86,089** | **86,089** | **0** |

Emitted counts every non-import symbol. Withheld: 28 `shared-spec` (one field declaration with
several names). Before `java-varargs-annotations`, 326 more read `no-exact-node` in 13 files where
the pinned grammar rejected `Object @Nullable ... args` and javac accepts it.

## What a value means

Equal values mean equal javac scanner tokens over the range, never equal behavior. Imports and the
package name are not in the context value, so a changed import that gives a name another meaning
moves no value. A doc comment that says `@deprecated` or holds a Unicode escape is in the context
as written. These read "changed" though javac reads the same program: its wording, a re-indented text block,
a text block's line endings, `> >` written for `>>` in type arguments, reordered modifiers, and a
literal respelled (`0x10` for `16`, `"\u00e9"` for its character).

A file reads no value when it has a syntax error, a byte the scanner does not admit, a bare carriage
return, a byte order mark, or a Unicode escape that would change what javac lexes.

The context value is checked by the hand-written fixtures in `pkg/lang/fingerprint_java_test.go`,
not by javac.

## Not measured

A holdout, the seeded token mutation and reformat bars of LX-54, and the `delta` and `review` views,
which do not compare Java values.
