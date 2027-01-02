# LH-5. TypeScript release constructs

Base 108bdd74a. The eight ranges cover nine enrolled constructs. Each
construct passed the compiler at both ends of its range and failed one
minor before its introduction. The single-minor ranges
need only one positive run per construct.
These results concern the examples below. They do not certify intermediate
compilers, every patch release or an entire language.

| Construct | Earlier rejection | First acceptance | Last tested |
|---|---|---|---|
| Conditional type | 2.7.2 | 2.8.4 | 3.6.5 |
| Optional chaining, nullish coalescing | 3.6.5 | 3.7.5 | 3.7.5 |
| Type-only import | 3.7.5 | 3.8.3 | 3.9.10 |
| Variadic tuple | 3.9.10 | 4.0.8 | 4.0.8 |
| Template literal type | 4.0.8 | 4.1.6 | 4.8.4 |
| Satisfies operator | 4.8.4 | 4.9.5 | 4.9.5 |
| Const type parameter | 4.9.5 | 5.0.4 | 5.1.6 |
| Using declaration | 5.1.6 | 5.2.2 | 5.9.3 |

## Compiler answers

The [selection](../../../../pkg/lang/testdata/lh-5-typescript/selection.json)
precedes the compiler trial. Each of 14 pinned compilers must accept the
shared type alias and reject the malformed declaration. A separate exported
declaration using `satisfies` must fail on 4.8 and pass on 4.9. Both trials
gave the same 53 outcomes and diagnostic locations. A rejection requires
a nonzero exit and a diagnostic in the named input. This includes a type
error for the variadic tuple (TS2574), so a syntax check alone would miss
that boundary. The trials use `--noEmit` and skip checking library bodies.

## Reader and consumer

`TestTypeScriptCohorts` binds those answers to fixture bytes, including
the declaration that supplies the imported type. Require exact symbol
names, kinds and order, a complete read, a known empty grammar report
and one resolved import into `a.d.ts` for the type-only fixture. The
malformed control must produce a grammar error. The public reader still
withholds syntax positions. This does not change the check capability.

A package dependency's support applies to TypeScript, the first dialect
on the row. Node engines and compiler targets keep their own meanings.
The negative manifest test exposed dependencies and engines leaking from
`tsconfig.json` and compiler targets leaking from `package.json`. Neither
file supplies the other file's fields. Open or unresolved ranges cannot
establish support above the table.

## Replay

Use Node with the permission model (measured on v26.10.0). Place the
official TypeScript npm archives named `<version>.tgz` in an otherwise
empty external scratch directory. SHA-512 values in
[integrity.json](../../../../pkg/lang/testdata/lh-5-typescript/integrity.json)
are checked before extraction. Run from the repository root with
`TS_ARCHIVES` set to that directory. No installation or package resolution
is required.

```sh
python3 -I calibration/oracles/lang-library/lh-5-typescript/judge.py "$TS_ARCHIVES" > "$TS_ARCHIVES/replay.json"
cmp "$TS_ARCHIVES/replay.json" pkg/lang/testdata/lh-5-typescript/answers.json
go test -race -count=1 ./pkg/lang ./pkg/lang/view ./cmd/fathom-lang -run '^Test(TypeScriptCohorts|ScriptVersionsRequireTheirOwnManifest|FactsTypeScript.*|DialectsPrintsCohorts)$'
```
