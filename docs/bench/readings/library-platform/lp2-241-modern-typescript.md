LP2-241 verdict: PASS

# Modern TypeScript reads without a syntax error

## Subjects and method

| Project | Commit | Accepted files read | Syntax error before | after |
|---|---|---|---|---|
| colinhacks/zod | 43ef1883df72bf73116cd49c5f9e5be057a6ced1 | 522 | 4 | 0 |
| kysely-org/kysely | ed80b2c83e179a1eed486a4a7483a5785eeff776 | 494 | 16 | 0 |
| drizzle-team/drizzle-orm | 3bcb6a27ec1f4f1602aeeb0af2f5aec61010d72d | 943 | 11 | 1 |
| microsoft/vscode | bec937b615796a34883bad40427d3127aabb484d | 5401 (sample) | 15 | 11 |
| angular/angular | 70ea353a47673476d46724308220a7db1747e77d | 2169 (sample) | 10 | 0 |
| total | | 9529 | 56 (0.0059) | 12 (0.0013) |

- Accepted means `ts.createSourceFile` of TypeScript 5.9.3 gives no parse diagnostic.
- Sample rule: every third accepted file of vscode and angular in sorted path order. All accepted files of the other three. Symbolic links are left out.
- The count is `syntax_error_count` of the extractor's whole-file read, which `outline` prints.
- The bar is at most 0.002. The reading is 12 of 9529.

## No clean file changes

Of the files that read clean before, none changes a symbol or a fingerprint, and none reads an error now. Three vscode files fail to extract both before and after.

## Files the compiler refuses

- 200 seeded files: one edit each, seed 241, in sample files that hold a repaired form, kept when the compiler's parser refuses the result. The edit removes one bracket or inserts `out`, `= =` or `<`. 196 read a syntax error before. None of them reads clean now. The other 4 read clean before.
- 17 refused files of the projects themselves: 7 read a syntax error before and none reads clean now.

## Repaired forms

`in` and `out` on a type parameter of an interface, class or type alias. `export type *`. `using` as a name. The type arguments and `[]` after `import("x").T`, with a `readonly` before them. Type arguments that hold an object type before a template tag. `abstract override`.

## Constructs left (12 files)

| Construct | Files |
|---|---|
| `typeof import("x")` as a type argument | 4 |
| `&` in JSX text | 4 |
| `String.raw` template with backslashes | 2 |
| Template that starts a line with an escaped backtick before a substitution | 1 |
| Property named `abstract` in an object type in a return position | 1 |

The fourth `&` file is `extensions/copilot/src/extension/prompts/node/panel/search.tsx` of vscode. Its first error is at the class line. The file reads clean when the one `&` of a JSX text line is replaced.

## Not proven

- Two thirds of the accepted files of vscode and angular were not read.
- `ExtractImports` and the occurrence reader still parse the file as written.
- The `check` judge for TypeScript reads `ceiling` with `grammar-false-alarms`. This reading does not measure `check`. The cell is left to LP2-202.
