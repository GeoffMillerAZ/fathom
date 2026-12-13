LX-3z verdict: PASS

# Generated grammar Unicode restoration

The generator pin moves from tree-sitter CLI 0.26.11 to 0.26.10. The C runtime stays on v0.26.11. The five grammar archives, patches, queries and entry points are unchanged. The production script reproduces the five old blobs and produces two byte-identical new builds for every row.

## Ordered lexer actions

| Grammar | Lexer functions | States | U+017F advances restored | U+212A advances restored | Written-set misses |
| --- | ---: | ---: | ---: | ---: | ---: |
| Elisp | 1 | 264 | 201 | 201 | 0 |
| GLSL | 2 | 1,072 | 87 | 87 | 3 |
| Jinja2 | 2 | 318 | 9 | 9 | 0 |
| SQL | 2 | 1,594 | 25 | 10 | 0 |
| Swift | 1 | 2,064 | 1,249 | 1,249 | 9 |

All 5,312 states were checked over code points zero to U+10FFFF with EOF false and once at EOF with lookahead zero, for 5,918,168,256 inputs on each side. There are no other action changes, no losses at either named point and no new case-fold keywords. The twelve written-set misses are widened fallback guards whose earlier guards already take the 472 other points. The independent generated-C sweep agrees with both Swift production action maps across all 2,064 states.

Each pair has byte-identical parser C after the approved masks. Across the full generated inventories, only parser.c and the exact F241 array.h pair differ. No compiled file reaches array.h through its local includes. The full files, masks, action partitions and old/new source digests are kept in the proof packet. The comparator lives beside the lock.

## Whole-file witnesses and grammar limits

The original replay recorded both letters for 99 pairs, including 37 independently accepted instances. Six retain equal diagnosed letters and equal complete trees because their written identifier rules exclude the points. The Jinja2 rule has an ASCII identifier pattern without case flags. Its four cases are `{{ K }}`, `{{ aK }}`, `{% set K = 1 %}` and `{{ ſ }}`. The two SQL cases are `SELECT 1 AS K;` and `SELECT 1 AS aK;`, with U+212A outside the unquoted identifier range ending at U+017F. Neither external scanner returns the bare identifier in question. Jinja2 3.1.6 and SQLite 3.53.1 accept the original cases and their twelve neighbours. Replacing the point by U+00E9 in Jinja2 or U+0180 in SQL keeps both blobs diagnosed. Replacing the point by its ASCII fold partner k or s makes both blobs read clean.

| Grammar | Restored gate contexts at both points | Additional context results |
| --- | --- | --- |
| Elisp | Double-quoted string, grammar.js lines 7–9 and 191 | Bare symbols and comments move from diagnosed to clean. |
| GLSL | Line comment, generated grammar.json lines 10179–10195 | Block comments at lines 10198–10212 also move from diagnosed to clean. |
| Jinja2 | Double-quoted string in an output tag, grammar.js lines 440–443 | Plain template text at lines 44–53 also moves to clean. Comments using scanner.c lines 104–142 and 151–153 read clean on both blobs. |
| SQL | Bare long-s alias and quoted Kelvin alias, grammar.js lines 3613–3621 and 3581 | Kelvin in a single-quoted string and a line comment also moves to clean at lines 3584–3595 and 641. |
| Swift | Bare simple identifier, grammar.js lines 78–84 and 288–295 | Kelvin later in the name, in a string and in a line comment also moves to clean. |

The control test observes ten diagnoses on the shipped modules, with the old generator pin reported, and ten clean reads on the rebuilt modules under race. The six excluded identifier witnesses are documented grammar limits.

## Dated reading populations

The eleven public pins reproduce all original file and byte totals, totaling
2,363 files and 14,545,956 bytes. None contains either code point under the
product's UTF-8 decoding. No matched-file replay was needed.

| Dialect | Files | Files containing either point | Historical measurement identity |
| --- | ---: | ---: | --- |
| Emacs Lisp | 202 | 0 | `9ea6da5f`, no Elisp lock row at the measurement commit |
| GLSL | 968 | 0 | `678ef71680ed0224d732400e55685ca16eba32b126382449497d193e048fcba6` |
| Jinja2 | 520 | 0 | `71680f5fead32c2881a5e486e8dc79a71656e3be60fff7b714667673b5f30e25` |
| SQL | 31 | 0 | `71d65822fb9af6262dcd4c3f9b54fd24d1b834609ecafd4d75e19ef8be71d4fc` |
| Swift | 642 | 0 | `765a6502`, no Swift lock row at the measurement commit |

The historical GLSL, Jinja2 and SQL tree-derived figures apply to inputs
covered by the exact ordered-action proof. The Elisp and Swift historical
figures remain tied to their measurement commits. The separately recorded
Swift refusal uses its retained old blob. All size, timing and memory
readings remain bound to their original builds. No dated reading was
regenerated.

## Reproduction

Run the ordered-action comparator and support-header checks described beside the grammar lock. The focused gate runs:

```sh
GOMAXPROCS=4 bash scripts/fathom-go.sh test -p 2 -race -count=1 -run '^(TestGeneratedGrammarUnicodeControls|TestProvenanceRenderedFromLock|TestGrammarLock|TestBuildScript)$' ./internal/extractor/tsengine
```
