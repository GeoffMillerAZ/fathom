LX-55a verdict: PASS

# Authored Go identifier ranges

The oracle is the standard Go lexer over the three frozen HLP-1 Go selections.
The input runner verifies the selected Git blob bytes before staging them.
The test reads native positions with source directives ignored and checks
each identifier against the authored bytes.

| Subject | Pinned commit | Files | Native identifier ranges matching the view |
|---|---|---:|---:|
| Cobra | `40b5bc1437a564fc795d388b23835e84f54cd1d1` | 36 | 24,776 / 24,776 |
| CLI | `45ffa3c668f7105e92089220d42aa64c9acbd11c` | 737 | 302,846 / 302,846 |
| Prometheus | `9ec59baffb547e24f1468a53eb82901e58feabd8` | 618 | 577,527 / 577,527 |
| Total | | 1,391 | 905,149 / 905,149 |

Each interval starts at a zero-based byte offset and ends at the exclusive
offset. The one-based line and UTF-8 byte columns reproduce that interval.
The lexical controls cover a BOM, CRLF, Unicode, an astral character before
a match, two matches on one line, a Go line directive and written escapes.
An invalid UTF-8 byte in a comment still counts as one authored byte.
The controls preserve a valid match on the next line and another after a
block comment on the same line. Other lexical errors can withhold the file.
String and comment matches are counted separately from identifier tokens.
The emitted ranges carry lexical positions only.

The SDK and CLI use the existing bounded tree inventory. Mixed inputs
disclose skip reasons for unmeasured dialects. The standalone JSON Lines
output preserves the literal tree path through brackets and punctuation.
The output and cookbook example validate against the embedded schema. Source
ranges and the CLI result contain no source text. The shared tree scheduler
preserves the prior 13-pin reading at one and four workers, and compiled find
reproduced 83,528 output lines byte for byte on LAND-84.

The capability test on LAND-89 checks the read prerequisite and the admitted
Go evidence. It checks unmeasured scope for every other dialect, using named
prechecks for Python, JavaScript and TypeScript and the LX-55 fallback
for dialects outside the generated table.

## Optional dialect precheck

T21 admits a dialect in this slice only after complete native range equality
on its frozen selection. The following files had no range disagreement.

| Dialect | Exact files | Remaining range differences |
|---|---:|---|
| Python | 1,075 / 1,314 | 48 misses in contextual and future-import positions, 1,197 extras inside strings including f-strings |
| JavaScript | 542 / 1,508 | 5,543 misses including `undefined`, export specifiers and one meta-property target, 966 constructor-name extras |
| TypeScript | 828 / 1,224 | 1,394 misses, 94 extras, 83 grammar recoveries and one native refusal |

The frozen per-construct comparison remains the baseline for separate dialect
readings. The admitted Go ranges reproduce with the staged source receipt.

```sh
FATHOM_LX55_GO_INPUT=go-corpus.jsonl \
  go test -race -count=1 -v ./pkg/lang/view -run '^TestLX55PinnedNativeGoRangeEquality$'
```
