# LP2-40 symbol visibility

Test: `TestReadVisibilityAgreesWithNativeListings` in `pkg/lang`.

## Rules

Visibility is declared, never effective. A public method of a private type reads public.

| Language | public | private | unknown |
|---|---|---|---|
| Go | upper-case identifier | anything else | none |
| Python | listed in a literal `__all__`, else no leading underscore or a dunder | the rest, and function locals | module names when `__all__` is computed |
| TypeScript | export modifier or export list, member not private or `#name` | the rest, and block locals | top-level names of a file with no import or export |
| Java | `public`, `protected`, interface member without `private` | the rest, and block locals | none |

A broken Python, TypeScript or Java tree reads `syntax-error`. Go fails the read as before.

## Agreement

| Oracle | Corpus | Result |
|---|---|---|
| Hand labels | 200 files written for this row, 50 per language, `pkg/lang/testdata/visibility` | all agree |
| `go/doc`, the listing behind `go doc` | ten standard library packages of the local toolchain | exported sets equal |
| CPython `ast` with the `__all__` convention | fifteen standard library modules of the local interpreter | exported sets equal |
| `tsc` 5.6.3 declaration emit | colinhacks/zod v3.23.8, 164 files | 593 exported top-level names agree |

The `tsc` comparison needs `FATHOM_TSC` and `FATHOM_TS_CORPUS` and is skipped without them. The exported names of the
emit are listed with TypeScript's own parser. Every top-level name read public must be among them.

## Not proven

- Java has no native listing here. Only the hand labels check it, and they are small written files.
- TypeScript members and namespace members are checked by hand labels only.
- Python class members are checked by hand labels only.
- Java interface constants, annotation elements and enum constants are not symbols, so they have no visibility.
- JavaScript and the other languages carry no visibility.
