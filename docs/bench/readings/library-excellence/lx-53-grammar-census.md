LX-53 verdict: CEILING (7 TypeScript and 42 Dockerfile false alarms persist on newer pins)

The census replays the frozen LX-3 native grades and the complete
`src/*.ts` scope of the pinned fp-ts tree. It compares raw error and
missing-node positions using the same Tree-sitter C runtime for each
grammar pair. The walker records outermost nodes and stops descending
when it records an error or missing node. The existing grammar decisions agree with the LX-3
receipt on all 2,696 input files. The separate inapplicable Dockerfile
case has no bytes to parse.

| Proof population | Current | Newer upstream pin |
| --- | ---: | ---: |
| TypeScript false alarms on 257 native-accepted originals | 7 | 7 |
| TypeScript detections on 1,420 native-rejected mutants | 1,408 | 1,408 |
| Dockerfile false alarms on 43 native-accepted originals | 42 | 42 |
| Dockerfile detections on 24 native-rejected mutants | 22 | 22 |
| fp-ts sources with error nodes out of 123 | 38 | 38 |

Every recorded outermost diagnostic span, kind and parent kind matched
across the two pins for each of the 2,819 parser inputs. One TypeScript mutant stays
ungraded in the frozen native receipt.

## TypeScript

All flagged files contain adjacent newline-separated call signatures whose
next signature starts with generic type parameters. Occurrences include
curried return signatures in type literals and interface bodies. Some
earlier signatures return a type directly. The census inserts an explicit
separator at native TypeScript AST call-signature boundaries. Native
TypeScript 5.5.2 accepts all selected originals and controls, with
identical parsed structure after ignoring the separators. Both
Tree-sitter pins lose all errors on the seven original alarm files and
all 38 flagged fp-ts sources, including `src/Either.ts`.

| Changed separator context | Edits in the seven alarm files | Edits in fp-ts |
| --- | ---: | ---: |
| Type literal, curried return | 81 | 389 |
| Type literal, direct return | 4 | 24 |
| Interface, curried return | 105 | 198 |
| Interface, direct return | 0 | 28 |

Each row counts authored boundaries eligible for the control. A file
can contribute to more than one context. The fp-ts scope covers all
123 tracked TypeScript source files at
`669cd3ed7cb5726024331a7a1cf35125669feb30`. All 123 unique path and
SHA-256 pairs in the parser receipt match the pinned Git tree and blobs.
This census reports grammar errors only. F24 supplies the historical closure stop count separately.

## Dockerfile

All 42 alarms flag a leading `[` after a shell-form `RUN` line
continuation. The grammar's
shell-fragment rule excludes that character at the fragment start.
Joining only the offending continuation boundaries clears all 42
false alarms on both pins. The pinned BuildKit 0.33.1 parser and
instruction decoder accept all 42 resulting controls.

| Construct at the start of the continuation | Files | Error sites |
| --- | ---: | ---: |
| POSIX bracket test | 36 | 72 |
| PowerShell bracketed type literal | 6 | 6 |

## Pins and scope

- TypeScript current `f975a621f4e7f532fe322e13c4f79495e0a7b2e7`, newer
  `75b3874edb2dc714fb1fd77a32013d0f8699989f`. Parser and scanner sources
  are identical at these revisions. [Upstream comparison](https://github.com/tree-sitter/tree-sitter-typescript/compare/f975a621f4e7f532fe322e13c4f79495e0a7b2e7...75b3874edb2dc714fb1fd77a32013d0f8699989f)
- Dockerfile current `868e44ce378deb68aac902a9db68ff82d2299dd0`, newer
  `971acdd908568b4531b0ba28a445bf0bb720aba5`. [Upstream comparison](https://github.com/camdencheek/tree-sitter-dockerfile/compare/868e44ce378deb68aac902a9db68ff82d2299dd0...971acdd908568b4531b0ba28a445bf0bb720aba5)
- Native runtime Tree-sitter 0.25.10 at
  `da6fe9beb4f7f67beb75914ca8e0d48ae48d6406`. [Runtime release](https://github.com/tree-sitter/tree-sitter/releases/tag/v0.25.10)

The replay retains source hashes, pinned native grades, both grammar
readings and per-file controls. The census changes no grammar, source
rewrite or syntax coverage claim. The newer pins leave the same
withholding cases for the syntax-check fallback.
