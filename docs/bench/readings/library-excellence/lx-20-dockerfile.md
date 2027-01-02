LX-20 verdict: PASS

**Verdict.** Projected-record agreement passed on the 75 comparable files, with 1,816 matching records and no missing or extra records. The 86-file selection includes two native instruction rejections and nine native-accepted files outside the unchanged filename dispatch. Legacy tag calls are outside the projected-record claim. L3 is unmet. Build-context dependencies remain detect-only.

# LX-20 Dockerfile

## Semantic reading

The corpus is the frozen three-subject selection in [DEP-M3](../../../../calibration/oracles/deps-docker/pins.json). The standalone reader used its normal dispatch. The independent reader used BuildKit v0.33.1, its instruction parser and its shell lexer for the source-default projection. Seven exact FROM stage rows intersect the matched defaulted image value-class rows at the same owning stage and line. The other 26 stage links are literal. The adapter executes no Dockerfile instructions.

| Selected | Comparable | Native rejected | Outside library dispatch | Stages | FROM stage | FROM defaulted | FROM unknown | COPY from / stage | Mount from / stage | Global ARG | Stage ARG | ENV | Heredoc |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 14 | 4 | 1 | 9 | 46 | 21 | 19 | 1 | 24 / 23 | 6 / 6 | 19 | 31 | 8 | 2 |
| 30 | 29 | 1 | 0 | 59 | 12 | 5 | 1 | 14 / 13 | 5 / 5 | 9 | 58 | 7 | 3 |
| 42 | 42 | 0 | 0 | 42 | 0 | 0 | 0 | 0 / 0 | 0 / 0 | 0 | 0 | 168 | 0 |
| 86 | 75 | 2 | 9 | 147 | 33 | 24 | 2 | 38 / 36 | 11 / 11 | 28 | 89 | 183 | 5 |

All comparable per-file counts agreed for the columns above. The BuildKit parser accepted 84 files across the full selection. The existing level reading stays at L2 excellent. The source-local stage graph does not supply language-program L3 evidence for cross-file import resolution.

The comparison grades a multiset keyed by record kind, owning stage ordinal, fact key or edge kind,
value or target, and source line. Product stage endpoints come from the resolved symbol keys. The scoped
semantic references include their public `To`, `Raw` and `Strategy` fields; scoped unknowns include their
`Raw` field and reason. The native parser establishes target spellings. Existing tags calls are outside the comparison. The native
projection uses BuildKit's typed AST and lexer and BuildKit's pinned distribution-reference parser. It grades
all six image parts and classes, scoped ARG and ENV classes and unknown reasons, stage and external-base
links, and heredoc names, flags and lines. It compares source-default evidence, which an actual build may override.

| Selected | Exactly matched files | Matched rows | Missing | Extra | Native rejected | Outside library dispatch |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 14 | 4 | 523 | 0 | 0 | 1 | 9 |
| 30 | 29 | 627 | 0 | 0 | 1 | 0 |
| 42 | 42 | 666 | 0 | 0 | 0 | 0 |
| 86 | 75 | 1,816 | 0 | 0 | 2 | 9 |

The nine dispatch exclusions are eight `Dockerfile.<suffix>` basenames and one `<stem>.Dockerfile`
upper-case extension. Filename matching was frozen. Revisit it at the next Dockerfile language regrade,
which owns matching and the oracle population. The two native instruction rejections contribute no comparable truth.

The comparator enumerates regular-file operands from the pinned Git trees, verifies every input against
its pinned blob, and gives both tools copies of those verified bytes in each measured layout.
The fixed disposition ledger binds all 11 exceptions by path digest. A newly rejected or newly routed file
fails before its evidence can change the comparable denominator. The matrix reports this as
`record_agreement_files` coverage of 75/86 with 11 uncompared files, two native rejections and nine
outside dispatch. The `complete_files` measure remains reserved for dependency admission.

Rows include 1,554 facts, 172 references and 90 explicit unknowns. Product and native exact results stayed
stable in independently relocated checkouts. The exact fixture exercises the same projection. Mutations of a
stage identity, value, line or public reference spelling fail despite unchanged family counts. Mutations
of working bytes or any frozen exclusion disposition also fail. Mutating product evidence leaves the
native bytes intact, and changing the input's image tag changes the native fact.

### RUN evidence replay (2027-01-02)

Both the CLI before the image-line repair (`f26851a25`) and the repaired
reader (`7e5f5d171`) matched the original 1,690 records. The original
comparison also reported 126 extra records on the 42 docker-python files.
These came from RUN evidence added after the original reading.

The extended [oracle](../../../../calibration/oracles/deps-docker/lx20/exact_run.go)
uses BuildKit v0.33.1 for RUN boundaries and explicit SHELL instructions.
Within those boundaries a separate source check recognizes only the two
reviewed single-command `wget -O` forms for the archive and its signature.
The 60 downloads in 36 files each have a line, no pipe to a shell and a
checksum command in the same RUN. That last class means a check is present.
It gives no assurance about the result or the individual artifact. The
other six files use PowerShell. Each has one `shell-instruction` unknown.
The oracle executes no command from a Dockerfile.

All 126 additional records matched by kind, stage, key, value and line in
both checkout locations. Only those five record families changed in the
comparison. Removing the checksum command, moving it to another RUN or
adding a pipe invalidates the affected line in the source control.
The separate [image-name check](lx-12-unresolved.md#dockerfile-image-name-lines-2027-01-02)
covers tag calls outside this projection.

## Source-only limits

Known stage names and eligible numeric indexes resolve within the file. Unbound COPY and mount operands might be an external image, a named context or a stage outside the supported ordering. Unknown reasons also cover expansion, invalid references, ambiguous stage aliases, custom frontends, deferred ONBUILD, parsing failures and missing build arguments. ARG and ENV report scope and classes with no default or runtime value. Credential-shaped ARG inputs are excluded from image substitution. Default expansion is bounded before
materializing the result. An over-limit substitution discloses `expansion-limit`. An unknown ENV shadows
a same-name ARG, including when inherited through a stage. Heredoc evidence identifies the inline file and body position with no body bytes.

## Build context

The [DEP-M3 reading](../dependency-edges/dep-m3.md) replayed under the race detector, with byte-equal candidate and oracle receipts before and after moving the scanner. The three complete file counts are 0/14, 0/30 and 0/42. Native parsed 84 and returned partial evidence for each. Native gaps included external image configuration in 83 files, unspecified context in 17, computed image or platform in 16 and explicit frontends in 14. B1 and B2 have zero denominators. B3 passed across runs and checkout paths. B4 completeness is 0/86, with 629 unknown records out of 3,299. B5 leaves the dependency reader detect-only.

The oracle's fixture control changes the product evidence without changing oracle truth, then changes source and observes the native target change. It runs under `-race` with `DEP_DOCKER_NATIVE_FIXTURE=1`. The 2 MiB, 4,096 ignore-pattern and 4,096 context-visit caps remain covered by `TestDockerfileCaps`.

## Reproduce

Prepare the pinned corpus and DEP-M3 adapter with the commands in its reading. Use the established checkout layout and external Go temporary directories. From the project root:

```sh
GOTOOLCHAIN=go1.27.4 go -C calibration/oracles/deps-docker test -race -mod=readonly ./lx20
GOTOOLCHAIN=go1.27.4 go -C calibration/oracles/deps-docker build -mod=readonly -trimpath -o ../../../workspace/artifacts/lx20-native-facts ./lx20
go build -trimpath -o workspace/artifacts/lx20-fathom-lang ./cmd/fathom-lang
python3 -B calibration/oracles/deps-docker/lx20/compare_exact.py COLLECTED_CORPUS_PARENT \
  workspace/artifacts/lx20-native-facts workspace/artifacts/lx20-fathom-lang
DOCKER_NATIVE_EXACT="$PWD/workspace/artifacts/lx20-native-facts" \
DOCKER_LANG_BIN="$PWD/workspace/artifacts/lx20-fathom-lang" \
  python3 -B calibration/oracles/deps-docker/lx20/test_compare_exact.py
go test -race -count=1 -run 'TestDockerfile' ./pkg/lang ./pkg/lang/deps ./internal/fusion
```

The comparison input is the parent directory of the prepared `corpus/first` tree. Path-level mismatch receipts belong in untracked scratch. The stored-edge parity test compares pre-wrapper and registered-wrapper output byte for byte, including Dockerfile image, Compose and workflow edges. The built-in dialect JSON golden is unchanged.

## Router lifecycle

The registered close-bearing types are the tags extractor, the tags-and-document extractor, Rego, optional CUE and the Dockerfile wrapper. The two tags-bearing incumbent types keep their concrete cleanup paths. Rego and CUE implement parameterless no-op cleanup. The wrapper implements `Close() error` and the shared case deduplicates its basename and extension registration. A race test primes the wrapped engine's parser lease, closes the router once and checks the wrapper call count and restored pool size.
