LX-53c verdict: PASS

# LX-53c TypeScript ambient variables

T89-R6 admits direct-identifier ambient variable declarations at program level,
including declarations directly under an export statement. Their kind matches
the reader's ordinary module-level form for the same keyword. This does not add
a kind or canonical kind. Binding patterns and ambient namespaces remain
unread.

## B1: counted declarations

The frozen TypeScript and TSX pool contains 87 counted declarations across 41
file memberships. All 87 are native top-level declarations. Their keyword and
kind counts are:

| Keyword | Counted sites | Emitted | Kind | Unread |
| --- | ---: | ---: | --- | ---: |
| `const` | 87 | 87 | `JSConst` | 0 |
| `let` | 0 | 0 | same as ordinary form | 0 |
| `var` | 0 | 0 | same as ordinary form | 0 |

All emitted names use the native start line. Every site whose keyword is read
in ordinary program-level declarations was emitted. No site was left unread.

## B2: top-level precision

All 87 emitted names join native top-level declarations, with zero extra names.
The census found zero native nonmatches.

## B3: pooled replay

The before/after replay covers 7,331 file memberships in 19 frozen pools.
There are 109,049 symbols before and 109,136 after. The only differences are
the 87 counted ambient symbols: zero symbols were removed or changed, and
there are zero unexpected additions.

## B4: excluded forms

The focused controls confirm that a destructured ambient declaration emits no
symbol and an ambient namespace emits neither its name nor nested declarations.
The fourth TypeScript holdout includes this row as one shape; it is not a
separate campaign.

## Reproduction bindings

The input manifest SHA-256 is
`a164715ffa0ce0d33acf088607f608ffa23b84a7673158460383a043996eed09`.
The source-binding receipt SHA-256 is
`7d6cd3ed425204ea83275ac820005b87dcfba45cdc06d46326196122ad6a7f27`.
The candidate receipt SHA-256 is
`2477d1d865642a06790255e8a39c450ce6c4cb95cc93ae0c4e0d8cb880a0112c`.
The aggregate-only replay comparator is `lx-53c/compare_replay.py`, SHA-256
`97f1256324519bb282b88b995acab61a61ff70a5b32a62ed4dc45ab7a9221614`. The
tracked Go replay driver `lx-53c/replay_symbols.go` has SHA-256
`a66eb83ad1e9d5059df9a460284a8f43c7614f2587ff645e480650f1d4354ae2`. The
aggregate summary SHA-256 is
`3195bbcb0bdbfbf4c882cdd7090f02346acc1c35e07c447856b5f9feb6e557d5`. It
checks frozen source digests, maps candidate byte offsets to native start lines,
and verifies that the full before/after symbol difference is exactly those
candidates. Its output contains counts and input digests only.
The baseline reader is public commit `aad3518c1f2c6a27833525ff31057328ef4e7c0a`.
The ambient query source SHA-256 is
`8893dd5edf67a4a35d42558075db1e6b337360ecd2176a31ffd7a84e22e69840`.
Replay output SHA-256 values are
`1dda8f84dcb45d224ab612f1f80a5384a028fc84f448b2dd7d0053553a2ef6a3`
(before) and
`58bc24659dbaa5567cdea99c50b0f62e6c0a91a066dc64f4d754e5a4fe62b416`
(after). The corresponding replay-harness binary SHA-256 values are
`0e451fa6d97dc1b17719f8f8fac46908c7e3365cf099493d7ee2840d10f76876`
(baseline) and
`671ae3fa02299a39c46dc6cc7d911762431a601f4872fc70b4a339ef39d81edb`
(updated). These are harness digests, not reader binary digests.
