# LX-74a Markdown section fingerprint holdout

LX-74a holdout verdict: PASS

The independent operator invoked the reader once on the frozen H1
selection and graded the resulting stream once. Both exited 0.
The grader reported zero issues and its private case file held
zero cases. The development A6 compatibility proof is recorded
separately in the Markdown sections reading.

## Native preflight and admission

The dry pass used Node v24.21.0 and CommonMark 0.31.2 with seed
740053, without invoking the reader or a Go skip adapter. Both pins
resolved and the fallback was unused. The pool covers every tracked
Markdown file in `rust-lang/reference` at
`8ae7bb4e14595acba232a957446c440066bafeb3` and `kubernetes/community` at
`1b20e8f66c13f35a59b690958610bdcac51ae93a`.

| Subject | Tracked files | Native headings | Admitted headings | Admission | Predicted skips |
| --- | ---: | ---: | ---: | ---: | ---: |
| reference | 154 | 860 | 842 | 97.91% | 0 |
| community | 976 | 9,184 | 7,910 | 86.13% | 0 |
| Pooled | 1,130 | 10,044 | 8,752 | 87.14% | 0 |

The pooled H3 admission clears the fixed 70% floor. Natural
withholding by cause was 16 container files, 48 setext files,
11 empty-heading files and one invalid UTF-8 file. Causes may
coexist in one file. The instrument sealed 1,074 mutation records
from 160 distinct base files after native eligibility.

## Independent comparison

| Bar | Held population and result |
| --- | --- |
| A1 | 8,752 admitted sections across 1,038 files, zero disagreements. Floors 2,000 sections and 300 files. |
| A2 equal streams | 300 comparisons, split evenly among CRLF copies, added edge blanks and removed edge blanks. Zero disagreements. |
| A2 near misses | Six kinds, 50 sites and 30 distinct sections per kind. Zero disagreements. |
| A3 | Five seeded kinds, 80 edits on 80 distinct sections per kind. Zero disagreements. |
| A4 container | 16 natural and 14 seeded files with the required withheld outcome. |
| A4 other M7 causes | Ten seeded files each for setext, empty headings, bare CR, heading controls, byte order marks and invalid UTF-8. All withheld. |
| A5 | 44 natural front matter files from community and zero from reference, against a 30-file pooled floor. Zero heading-set disagreements. |

The product returned 2,204 results in order, with 1,130 originals
followed by 1,074 mutations. No generated skips were predicted and no
unexpected product skips were graded. The 1,292 symbols in naturally
withheld files carried the required withholding outcome.

## Reader provenance and custody

The operator verified a Git archive of product commit
`e6f4967820c5defef53fa924993827fe2c2abd08`, tree
`34dd3619992b5e8ad7ae05e143b640f293abc0a2`. The tar commit header
matched, and every blob hash and file mode matched over all 12,676
tracked paths, with zero missing or extra entries. The reviewed
adapter source matched the source copied into that archive. The
build used Go 1.27.4 on Darwin arm64 with CGO enabled, `-p=2` and
GOMAXPROCS=4. The build receipt does not record GOWORK.

The embedded VCS revision describes the enclosing checkout, so
the verified archive, adapter source and binary digests, and the
one-shot marker establish candidate identity. The marker checked
the frozen source, selection and mutation digests before invocation.

| Evidence | SHA-256 |
| --- | --- |
| Git archive | `961dd6a745249a2020b1bb84229b0169eda0581ce818393eab4ee5979ed05c23` |
| Adapter source | `5e9b7e9c1764425aa878e62410ae34884540f1c0963951ad34e8086adc6baf4f` |
| Adapter binary | `d62d97bc462d51ab73eccf4455f243e18f9790932a45ef1ba983a294427623e3` |
| Preregistration | `50e7a54f1028e85ffc768c0c52e4d1aeeefe46e2f3e03cea5cfc57e26b8033b2` |
| Pinned CommonMark tarball | `da3b40eb5a06824b4618ed5a2964bec3f4e6a95fd3dd904715f9293c777828f1` |
| Frozen source stream | `c8244e91b43baaca21ea3295ad546788bffb1679362bf15d2f823baa724f2a35` |
| Frozen selection | `1549e641850eeee562c116ec7cfb6e30f283f4a694d8ec39232ec3609d219181` |
| Prepared mutation stream | `6ce6f6f62b37c8645097d06fb93f85fc00749279beee2903615b15eb428ce94c` |
| Sole product outcome stream | `bd2b26791d8f4efcfd61263db14cf23ca4888fd06e7d0ee626218e7c3c6c4a64` |
| Private case file | `37517e5f3dc66819f61f5a7bb8ace1921282415f10551d2defa5c3eb0985b570` |

Raw inputs, product outcomes and private cases stay in independent
custody. This reading reports aggregate evidence.

## Reproducible instrument

The graded source is committed at `fef757a5e16241af1954577aee0c38c97591d862`. The [source
manifest](../../../../calibration/oracles/lang-library/lx74a-holdout/instrument-sources.sha256) has SHA-256
`17462322a6d8ed2eaaa6b9d83f6cba2ab81228c0d2fcaba43a0f5805879b4f1d` and binds all 14
tracked sources to the public operator inventory.
The [runtime artifact manifest](../../../../calibration/oracles/lang-library/lx74a-holdout/runtime-artifacts.sha256)
pins the CommonMark tarball and Node binary.

| Relayed receipt | SHA-256 |
| --- | --- |
| Native preflight | `25a8833b54f128239752295d2c34b1895e01fa54124506140236091e6c19f29d` |
| Holdout aggregate | `3a70dfbb5c1fa886332872bac65bbe6503e2f6c70d197fd1911cfde43dd4dacf` |
| Provenance supplement | `e29d37db422132bc210ee6d944fd359ba4f103a3384e820eae9ccea4e6c75857` |
| Operator instrument manifest | `3d604bb814cc74b653369b30347ed7799bab3b6fa0a5ec1b5fe15f2bf9542fba` |
