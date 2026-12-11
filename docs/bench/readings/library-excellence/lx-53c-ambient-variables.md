LX-53c verdict: DEVELOPMENT PASS

The cold review and the full gate passed, the row is on main at `0965cab4b`, and its holdout is not run.

# LX-53c TypeScript ambient variables

T89-R6 admits direct-identifier ambient variable declarations at program level,
including declarations directly under an export statement. Their kind matches
the reader's ordinary module-level form for the same keyword. This does not add
a kind or canonical kind. Binding patterns, namespaces, and nested exported
ambient declarations remain unread.

## B1: counted declarations

The frozen TypeScript and TSX pool contains 87 counted declarations across 41
file memberships. All 87 are native top-level declarations. A source-bound
native parser receipt records each candidate's keyword and byte span; the
comparator checks that span against the frozen source. The ordinary kinds are
measured by extracting ordinary `const`, `let`, and `var` declarations with the
same reader. Counts are:

| Keyword | Counted sites | Emitted | Kind | Unread |
| --- | ---: | ---: | --- | ---: |
| `const` | 87 | 87 | `JSConst` | 0 |
| `let` | 0 | 0 | `JSConst` | 0 |
| `var` | 0 | 0 | `JSConst` | 0 |

All emitted names use the native start line. No site was left unread.

## B2: top-level precision

All 87 emitted names join native top-level declarations, with zero extra names.
The census found zero native nonmatches. The exported branch of the TypeScript
tag query is rooted at a direct `program` child, so an `export declare` nested
inside a namespace is excluded.

## B3: pooled replay

The before/after replay covers the exact 7,331 `(pool, path)` memberships and
their frozen source digests in 19 pools. Duplicate identities, omitted
identities, unexpected identities, and changed source hashes fail before the
symbol comparison. There are 109,049 symbols before and 109,136 after. The only
differences are the 87 counted ambient symbols: zero symbols were removed or
changed, and there are zero unexpected additions.

The comparator unit tests include a paired omission/duplicate mutation and
require the exact frozen membership set. They also mutate a native keyword in
the parser receipt and require the source-byte check to fail.

## B4: excluded forms

Focused extractor controls confirm that a destructured ambient declaration
emits no symbol, an ambient namespace emits neither its name nor nested
declarations, and a nested `export declare` does not make its child visible.
The fourth TypeScript holdout includes this row as one shape; it is not a
separate campaign.

## Reproduction bindings

The input manifest SHA-256 is
`a164715ffa0ce0d33acf088607f608ffa23b84a7673158460383a043996eed09`.
The source-binding receipt SHA-256 is
`7d6cd3ed425204ea83275ac820005b87dcfba45cdc06d46326196122ad6a7f27`.
The candidate receipt SHA-256 is
`2477d1d865642a06790255e8a39c450ce6c4cb95cc93ae0c4e0d8cb880a0112c`.
The source-bound keyword receipt SHA-256 is
`cb37496fb153b541ab06fb9cee0c8b02a51507a7d73d4555f58ce73495244313`.
The ordinary-keyword kind receipt SHA-256 is
`e3811c4fa05a0d742db321b4dd6965401bc1de200c6c52c129940df044a39adc`.

The aggregate-only replay comparator `lx-53c/compare_replay.py` has SHA-256
`5ee44ec7dcd69a3fbd63c53860b05d38e66786b896a511b82e059508d34ab791`.
The tracked Go replay driver `lx-53c/replay_symbols.go` has SHA-256
`5b1e378281d442b7bf70ab391f711159e6873193fa19167322c6add165099530`.
Its executable SHA-256 is
`e95afdb24fa65b69f0de7f468de3e41039c7e062eafdfd2e92c447861b00c193`.
The comparator tests have SHA-256
`00100ca783dbb98aed6202eaea8b6622635cdd1df0e9f48f3afec5484aea128e`.
The ambient query source SHA-256 is
`166e241018019e0ee5e45eb4b6baaf74bd6b46c5505d68c01c330c5549ab59f1`.

The aggregate summary SHA-256 is
`56c88157fac34dd4d36c3477021c823e79779668b15f26ff23439bcde13c49c7`.
Before and after replay SHA-256 values are
`1dda8f84dcb45d224ab612f1f80a5384a028fc84f448b2dd7d0053553a2ef6a3` and
`58bc24659dbaa5567cdea99c50b0f62e6c0a91a066dc64f4d754e5a4fe62b416`.
The baseline reader is public commit
`aad3518c1f2c6a27833525ff31057328ef4e7c0a`. The baseline harness SHA-256 is
`0e451fa6d97dc1b17719f8f8fac46908c7e3365cf099493d7ee2840d10f76876`. Harness
digests are not reader binary digests.

The Python controls passed 4/4. The focused extractor race command passed:
`bash scripts/gate-lease.sh bash scripts/temp-path-canary.sh go test -race ./internal/extractor -run '^(TestTypeScriptAmbientVariablesUseExistingKinds|TestTSModuleLevelBindings|TestModuleLevelConstants)$' -count=1`.
The lane full gate and the single cold review remain pending. The plan row is
unchecked until `fathom verify` proves it.
