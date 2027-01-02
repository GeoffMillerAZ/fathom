# LX-10 F6 reference-line reading

LX-10 verdict: PASS

The [frozen pairing preregistration](lx-10-refline-protocol.md) at
`39524f9a8227762934b9461474caf4c9829b2cfa` governs native comparison.
F6 supplies the amended source proof. L2 and L4 continue to measure their
own populations.

## Compatibility and source evidence

**Proof (a).** The original baseline binary was built at
`e775864e4158bba3996a2aba1f0c21ab4db08c3a`. All 18 approved public Git
pins retained their ordered regular-file selection digests. The extension
filter selected 12,040 paths and public dispatch excluded 19. All 12,021
eligible reads completed. Every file retained its ordered references and
all other output fields when the added array was masked and the legacy
scalar restored for enriched references. No dispatch, reference count or
masked output differed. A separate 18-pin replay against the LX-20 base
reader reproduced the same counts and zero differences. Both runs emitted
identical candidate JSONL.

**Proof (b).** The independent Python checker parses the original source
and checks every site of each frozen F5 edge against the F6 public
locations. The held F5 JSONL supplies the ordered site census and original
anchors. The source supplies the classification independently of the new
lines and of the native artifacts. For named sites the original full
identifier, operator or written string member is a token on the exact
reported line. The C# lexer supplements grammar tokens in conditional
branches. TypeScript non-null spellings are joined to identifiers through
the original expression. For an unnamed invocation the opening parenthesis
of the outer argument list supplies its physical line. A missing member
node or an actual parser error crossing source boundaries justifies a
no-line site. The checker requires every remaining occurrence to be
reported and rejects a positive line for a malformed occurrence.

| Dialect | Eligible files | Frozen references | Frozen sites | Named | Unnamed | No line | Reported sites |
|---|---:|---:|---:|---:|---:|---:|---:|
| C | 1,392 | 37,636 | 58,168 | 58,166 | 2 | 0 | 58,168 |
| C++ | 679 | 25,585 | 49,108 | 49,102 | 0 | 6 | 49,102 |
| C# | 1,745 | 53,468 | 78,429 | 78,429 | 0 | 0 | 78,429 |
| Go | 773 | 36,367 | 57,238 | 57,238 | 0 | 0 | 57,238 |
| Java | 3,531 | 200,702 | 297,445 | 297,445 | 0 | 0 | 297,445 |
| JavaScript | 1,186 | 55,581 | 73,846 | 73,844 | 2 | 0 | 73,846 |
| Python | 1,258 | 14,200 | 17,080 | 17,080 | 0 | 0 | 17,080 |
| Rust | 427 | 30,936 | 49,320 | 49,320 | 0 | 0 | 49,320 |
| TypeScript | 1,030 | 56,221 | 77,242 | 77,241 | 0 | 1 | 77,241 |
| **Total** | **12,021** | **510,696** | **757,876** | **757,865** | **4** | **7** | **757,869** |

| Dialect and subject | Source anchor in F5 → reported line in F6 | Structural evidence |
|---|---|---|
| C, curl | `lib/vtls/openssl.c:864,883` → 864,883 | Returned callables. The original function calls have separate named edges. |
| JavaScript, OpenLayers | `config/jsdoc/api/template/static/scripts/prettify/prettify.js:2` → 28, `src/ol/render/canvas.js:220` → 330 | Anonymous immediately invoked function expressions. A name in the body belongs to a different source occurrence. |
| C++, fmt and spdlog | `include/fmt/ranges.h:799`, `include/spdlog/fmt/bundled/ranges.h:781` → none | Missing member identifiers after the pointer-to-member operator. The edges retain `v.`. |
| C++, fmt | `test/gtest/gmock/gmock.h:1202` → none | Recovered qualified callee spans a class declaration. The trailing `Exists` belongs to a later expression. |
| C++, json | `tests/thirdparty/doctest/doctest.h:2147,2573,3795` → none | One recovered receiver crosses preprocessor directives, one recovered qualified name crosses declarations, and one recovered receiver crosses statements and declarations. |
| TypeScript, RxJS | `spec/observables/using-spec.ts:8` → none | A recovered nested call crosses statement boundaries and incorporates a later invocation. |

Five named libuv sites at `src/unix/darwin-proctitle.c:43,46,56–58` have
written function-pointer declarator names. The pinned source and its
directly included header establish the typedefs. The C syntax grammar
represents those declarations as nested calls, which remain frozen legacy
edges. Their written names are present on the reported lines. The sites
are included in the named total.

The reader uses the written operand for a standalone C statement parsed
as `T(*name)(args)` when the inner argument is a single dereferenced
identifier. A declaration and a call can share that parse. This fallback
uses the file's syntax and cannot resolve a genuine standalone call of
the same shape when its meaning depends on typedef or function bindings.
In an expression context such as a return, the outer invocation supplies
the line. The split libuv control places the written name on line 43 and
the argument opener on line 44. Both the reader and the independent
typedef-based source check select line 43. Its 22 legacy references
remain identical after masking locations.

The Go controls were red on all three F5 cases and green with F6. They
pin multiline returned-call and anonymous invocation lines, an unchanged
malformed edge key with zero scalar and no array, and nearby named sites.
The source controls also reject the old opener locations, an omitted
named or unnamed site, and a nonzero anchor on the malformed edge. The
cold-review split declarator and lexical-owner controls failed before the
fix and passed afterward. The split returned-callable control with a
pointer argument selects the outer opener in its return expression.

## Native occurrence agreement

The comparison uses the original public SCIP, Clang and Roslyn artifacts.
The native scope and selection filters are inherited from the first
handback. SCIP retains its single-line non-definition method occurrences
with the written name followed by `(`. The compiler scope retains
resolved, constructor, callable-object and dependent identifier sites.
Native coordinates and exact names are checked against the original
source. No native or compiler-only edge enters the denominator by itself.

The comparison resolves each native occurrence's lexical owner from the
innermost identifiable original definition span, retaining the declaration
identity. It counts a native site as an ambiguous lexical owner when it
falls on the innermost span's first or last line and another definition
span covers the line or a file module owner exists. The published spans
lack declaration columns, so a native column cannot decide which owner
contains that site. The existing ambiguous-owner exclusion also covers
overlapping spans with no unique innermost owner and duplicate owner keys.
Native sites excluded at shared boundaries earn no match. Public
occurrences on otherwise comparable edges still count as misses when
they have no matching native site. Multiple public edges with the same
file, owner and written leaf also stay excluded when pairing would
coalesce distinct targets. Within an identifiable emitted edge the
comparison consumes native occurrences by physical line and column as a
multiset. Every residual occurrence on a comparable edge stays in its
denominator. The classified receipts include the source form for extra
public sites, the native construct for missing sites, and the reason for
each. C# public lines inactive in every compiled configuration are misses
when their edge already has native evidence.

Native files below are the frozen native-scope files before owner and
edge exclusions. Comparable files have at least one comparable edge.
Exact files have equality across all comparable edges in that file.
Precision divides matched occurrences by public sites on comparable
edges. Recall divides them by native sites on those edges. The preregistration requires
99% precision, 95% recall and at least 100 comparable files for agreement
above partial. Percentages are truncated to three decimals. The integers determine the verdict.

| Dialect | Native files | Comparable files | Exact comparable files | Matched sites | Public sites | Native sites | Precision | Recall | F6(c) |
|---|---|---|---|---|---|---|---|---|---|
| C | 5 | 3 | 2 | 42 | 43 | 42 | 97.674% | 100.000% | Partial |
| C++ | 31 | 27 | 17 | 4,009 | 4,066 | 4,016 | 98.598% | 99.825% | Partial |
| C# | 1,216 | 1,031 | 1,014 | 64,421 | 64,440 | 64,421 | 99.970% | 100.000% | Meets bars |
| Go | 763 | 702 | 697 | 17,766 | 17,777 | 17,766 | 99.938% | 100.000% | Meets bars |
| Java | 910 | 682 | 681 | 30,818 | 30,819 | 30,818 | 99.996% | 100.000% | Meets bars |
| JavaScript | 373 | 299 | 296 | 12,506 | 12,516 | 12,507 | 99.920% | 99.992% | Meets bars |
| Python | 1,258 | 721 | 663 | 4,888 | 4,968 | 4,930 | 98.389% | 99.148% | Partial |
| Rust | 397 | 270 | 243 | 5,227 | 5,326 | 5,227 | 98.141% | 100.000% | Partial |
| TypeScript | 856 | 629 | 615 | 20,567 | 20,585 | 20,573 | 99.912% | 99.970% | Meets bars |

### Scope and exclusions

Native-only and syntax-only columns count occurrences. Owner exclusions
include public sites with uncertain native owner. Columns marked N/P
give native/public counts. Public site columns count reported lines.
Outside-scope files and their public
occurrences are separated from the in-scope exclusions. A file without
an eligible native site or with no comparable edge supplies no agreement
evidence. The shared-boundary rule added 3,430 native owner exclusions
across C++ (271), C# (726), Java (379), JavaScript (142), Python (1,234)
and TypeScript (678).

| Dialect | Public files / sites outside native scope | Native files with no comparable edge | Native-only sites | Syntax-only sites | Owner exclusions N/P | Callee collisions N/P | Unavailable spelling or alias N/P |
|---|---|---|---|---|---|---|---|
| C | 1,387 / 58,106 | 2 | 0 | 18 | 14 / 1 | 0 / 0 | 0 / 0 |
| C++ | 648 / 41,385 | 4 | 183 | 202 | 2,934 / 3,020 | 397 / 418 | 0 / 11 |
| C# | 529 / 7 | 185 | 17 | 184 | 6,870 / 6,713 | 7,073 / 7,085 | 2 / 0 |
| Go | 10 / 491 | 61 | 31 | 37,155 | 0 / 0 | 988 / 1,054 | 21 / 761 |
| Java | 2,621 / 254,846 | 228 | 173 | 4,254 | 6,901 / 7,526 | 0 / 0 | 0 / 0 |
| JavaScript | 813 / 57,768 | 74 | 0 | 2,288 | 147 / 138 | 1,112 / 1,135 | 156 / 1 |
| Python | 0 / 0 | 537 | 1,841 | 9,776 | 1,464 / 1,994 | 282 / 342 | 47 / 0 |
| Rust | 30 / 166 | 127 | 166 | 42,467 | 221 / 1,304 | 46 / 56 | 486 / 1 |
| TypeScript | 174 / 7,695 | 227 | 11 | 43,615 | 1,842 / 3,681 | 1,411 / 1,664 | 20 / 1 |

The seven unreported recoveries were also accounted for individually.
Six C++ sites were outside the selected Clang files. One TypeScript site
was in the selected SCIP files and has no comparable written-callee key
under the frozen pairing rule. Both classes are counted separately from
reported sites. No no-line edge had a comparable native occurrence in
this replay. A focused pairing control proves that when such an edge is
comparable its native occurrence remains in the recall denominator and
is recorded as a miss.

Additional native-scope exclusions across the pins include 225 SCIP
documents outside the public file scope with 13,175 occurrences, 261,774
SCIP definitions, 946,776 non-method descriptors, 11,096 callable-value or
other non-simple forms, 117 generic or comparison forms, 7 macro or
non-null forms, and 1,204 repeated coordinates. The compiler artifacts
excluded 3,161 declarations, 94 casts and 44 unresolved sites. Roslyn
active-line receipts include 528 compiled eligible public files without a
qualifying native site; these were outside the original site-bearing
comparison scope. Local per-subject receipts retain the split by reason
and construct. Clang's single-translation-unit receipts do not estimate
native build coverage beyond their selected sources and reached headers.

### Mismatched occurrences within comparable edges

| Dialect | Construct | Reason | Sites |
|---|---|---|---|
| C | explicit invocation | public only on line | 1 |
| C++ | dependent | native only on line | 7 |
| C++ | explicit invocation | public only on line | 45 |
| C++ | generic name or comparison | public only on line | 10 |
| C++ | public spelling shared by different line constructs | public only on line | 2 |
| C# | explicit invocation | public line inactive in all configurations | 16 |
| C# | generic name or comparison | public line inactive in all configurations | 1 |
| C# | named construction | public line inactive in all configurations | 1 |
| C# | named construction | public only on line | 1 |
| Go | bare name expression | public only on line | 7 |
| Go | explicit invocation | public only on line | 4 |
| Java | explicit invocation | public only on line | 1 |
| JavaScript | SCIP simple method call | native only on line | 1 |
| JavaScript | explicit invocation | public only on line | 10 |
| Python | SCIP simple method call | native only on line | 42 |
| Python | explicit invocation | public only on line | 80 |
| Rust | SCIP simple method call | excess public multiplicity | 5 |
| Rust | bare name expression | public only on line | 10 |
| Rust | explicit invocation | public only on line | 77 |
| Rust | public spelling shared by different line constructs | public only on line | 7 |
| TypeScript | SCIP simple method call | native only on line | 6 |
| TypeScript | explicit invocation | public only on line | 1 |
| TypeScript | generic name or comparison | public only on line | 17 |

### Native scope receipts

The original recipes and version pins were reused. SCIP adapters are
scip-go 0.2.7, scip-typescript 0.4.0, scip-python 0.6.6, scip-java 0.12.3
with Temurin 21.0.12.1+1, and rust-analyzer 03fcb77246 on Rust 1.98.1
with all Cargo features. The Clang inputs use Apple Clang 21.0.0
(`clang-2100.3.34.2`). The Roslyn calls come from Roslyn 5.9.0 with
.NET 10.0.401, using MSBuildWorkspace on the original project scopes.

C and C++ retain the original translation units and flags. curl uses
`lib/strcase.c` with its CMake configuration. libuv uses `src/unix/async.c`
with `-Iinclude -Isrc -Isrc/unix`. fmt uses `src/format.cc` with
`-Iinclude -std=c++20`. spdlog uses `src/spdlog.cpp` with
`-Iinclude -std=c++17 -DSPDLOG_COMPILED_LIB`. json uses
`tests/src/fuzzer-parse_json.cpp` with `-Isingle_include -std=c++17`.
Guava retains the `guava/` SCIP document prefix. Retrofit retains the
original build-only Error Prone changes. FastAPI's recipe names a
requirements file absent on the pin, so the preserved run uses the pin's
declared direct project dependencies and pytest. No broader build or
rewritten oracle was substituted.

The receipts below bind the exact original native files. Each raw
comparison log retains its per-site mismatch coordinates.

| Dialect | Input slug | Native files | Comparable files | Matched / public / native sites | Native input SHA-256 |
|---|---|---|---|---|---|
| C | curl-curl | 1 | 1 | 3 / 3 / 3 | `607b0df7ee84b2a347a5b4f3be2491e6e6a94ce6314905fad4b33f6a3139fea4` |
| C | libuv-libuv | 4 | 2 | 39 / 40 / 39 | `5b99be189edf24c1201ef99471ed87bcf010898786bef0a325a4910f0e0a9915` |
| C++ | fmtlib-fmt | 3 | 3 | 845 / 853 / 845 | `d0f141aae19829abaa022be2ea01a84fa2ee7a8d24682363b962f0043ea84ccb` |
| C++ | gabime-spdlog | 26 | 22 | 1,250 / 1,267 / 1,250 | `690d30e00fcebf25623913948728d24b2103be8779c3f7a4124d5920e495e603` |
| C++ | nlohmann-json | 2 | 2 | 1,914 / 1,946 / 1,921 | `8cad25eca31f1b3d19b692fc5cad2766f704f00d396ab91a65a77e144b153672` |
| C# | App-vNext-Polly | 631 | 469 | 24,863 / 24,880 / 24,863 | `86749b6552af7217e7eb52d672075f42208d7cbb5f73fbea8ee4e463d5eabb77` |
| C# | JamesNK-Newtonsoft.Json | 585 | 562 | 39,558 / 39,560 / 39,558 | `8b6a9222dc4478f30149586c8c1c2663e4a52613e55b71be6f9c7b7d573e8ba7` |
| Go | cli-cli | 728 | 669 | 15,796 / 15,807 / 15,796 | `c2d85a0baa0a4b8e028ba6508ffe591d26b7964be90575322c9d2c74d36243f7` |
| Go | spf13-cobra | 35 | 33 | 1,970 / 1,970 / 1,970 | `e37bc7de3bd4700020c22bf60fbf1be16a342bf7f83eefdf4423c34b5429c7b1` |
| Java | google-guava | 611 | 455 | 18,871 / 18,872 / 18,871 | `2a6a05cf9010d6d4fd82f5b98d4ff0c9db6a7671a56c0f4579e99a45a824f670` |
| Java | square-retrofit | 299 | 227 | 11,947 / 11,947 / 11,947 | `83d6e2534fedd16659e14ca81103d3ef0585d81e736f7380300c24b934970863` |
| JavaScript | openlayers-openlayers | 373 | 299 | 12,506 / 12,516 / 12,507 | `66ddbef2d71c9250ba905e4c11bc3ff4549848cf9152d931ad32c145bd276b65` |
| Python | fastapi-fastapi | 1,175 | 663 | 3,834 / 3,863 / 3,867 | `718e3f2e5e2593b5bca4f23bf2424271678deca1df8dc227a48c5dd72a2c0e84` |
| Python | pallets-flask | 83 | 58 | 1,054 / 1,105 / 1,063 | `ccd14f5cc27f3e0a56d580a584145b66b6a8ad7482e8176387024b9c5911141e` |
| Rust | BurntSushi-ripgrep | 98 | 72 | 2,422 / 2,447 / 2,422 | `a7358687873bdb81a2919133fa65bda9675632c00131b8efc5d34f884f75369d` |
| Rust | clap-rs-clap | 299 | 198 | 2,805 / 2,879 / 2,805 | `06dda0029c4023fa38744ab674e64d6b9eebc1b2d34b2aab8b8b70a4ebbe4807` |
| TypeScript | ReactiveX-rxjs | 586 | 453 | 16,633 / 16,642 / 16,639 | `a19dd163aa0cfd6502b6fe413892fe00fd9430ae0bea367158f564f2795564bf` |
| TypeScript | gcanti-fp-ts | 270 | 176 | 3,934 / 3,943 / 3,934 | `f8b98afb83d11c05b4a0ff8173948d28c22e7841bd3416879bae64dbf3b161b3` |

## Tool routes and matrix handback

| Dialect | Standalone fixture route | Public reference lines |
|---|---|---:|
| Dockerfile | LX-20 document route, multistage Dockerfile | 7 / 7 after the LX-12 image-name replay |
| Docker Compose | Document, extends and include | 7 / 7 |
| Kustomize | Document, full kustomization | 23 / 23 |
| Terraform | Document, basic module | 5 / 5 |
| CloudFormation | Document, basic template | 13 / 13 |
| GitHub Actions | Document, workflow | 6 / 6 |
| Kubernetes | Document, selected manifest | 0. Reference-route evidence belongs to LX-21. |
| Helm | Chart metadata and two templates with chart sibling | Originally 0. [LX-24](lx-24-helm.md) adds 7 / 7 written template calls. |

`TestLX10Ring1ToolReferenceCensus` asserts each returned reference line
against the fixture and checks that the product reports no occurrence
sidecar. It also compares the product and standalone router nodes for
Compose, Kustomize, Terraform, CloudFormation, GitHub Actions, Kubernetes
and Helm. Dockerfile uses the LX-20 document route and its separate
product storage parity proof. The original reading located four
semantic references and left three tag calls at zero. The
[LX-12 replay](lx-12-unresolved.md#dockerfile-image-name-lines-2027-01-02)
located the three image names too. The Dockerfile cell keeps the LX-20
partial measurement. LX-21 and LX-24 retain their F5
reference-line debt ownership.

C#, Go, Java, JavaScript and TypeScript meet both agreement bars and
the comparable file minimum. C and C++ have thin selected native scopes
and miss the precision bar. Rust and Python meet the comparable file
minimum and miss precision. Python moved to partial after the
shared-boundary correction. The exact, comparable and selected native
file counts above supply the T5 handback.


The matrix uses exact record agreement among the files with comparable
emitted edges. Native files outside that paired scope are listed above.

| Dialect | Selected comparable files | Exact files | Native parser rejects | Outside dispatch |
|---|---:|---:|---:|---:|
| C | 3 | 2 | 0 | 0 |
| C++ | 27 | 17 | 0 | 0 |
| Python | 721 | 663 | 0 | 0 |
| Rust | 270 | 243 | 0 | 0 |

## Reproduction

Use the exact staged source and the external Go temporary directories
from the lane environment. Build the candidate with
`go build -o "$A/fathom-lang" ./cmd/fathom-lang`, where `A` is a directory
under the assigned checkout's ignored workspace. Set `BASELINE` to the
approved public artifact directory with `fathom-lang-before`, `subjects/`
and `oracles/`. Set `FROZEN_F5` to the public JSONL directory from the
held F5 tree, `ec91852c35fd2ca583c4c809799c593cc67aee1d`.

```sh
python3 calibration/oracles/lx-refline/replay.py "$A" "$BASELINE"
python -B calibration/oracles/lx-refline/test_presence.py
node --test calibration/oracles/lx-refline/compare.test.cjs
python -B calibration/oracles/lx-refline/presence.py go "$BASELINE/subjects/spf13-cobra" "$A/public/go-spf13-cobra.jsonl" "$FROZEN_F5/go-spf13-cobra.jsonl" >"$A/cobra-presence.jsonl"
node calibration/oracles/lx-refline/compare.cjs scip "$BASELINE/subjects/spf13-cobra" "$A/public/go-spf13-cobra.jsonl" "$BASELINE/oracles/spf13-cobra.scip" "$SCIP_DECODER" '' "$A/cobra-presence.jsonl"
```

`SCIP_DECODER` is the original scip-typescript 0.4.0
`dist/src/scip.js`. Use `clang` and `roslyn` with the original
`*.calls.json` artifacts. Pass `guava/` as the document prefix for Guava.
The source instrument used Python 3.13, tree-sitter 0.25.2, Pygments
2.19.2 and grammar packages tree-sitter-c 0.24.2, tree-sitter-cpp 0.23.4,
tree-sitter-c-sharp 0.24.0, tree-sitter-go 0.25.0, tree-sitter-java 0.23.5,
tree-sitter-javascript 0.25.0, tree-sitter-python 0.25.0,
tree-sitter-rust 0.24.2 and tree-sitter-typescript 0.23.2.

The cold-review replay used staged tree
`d6df92160f2c8979f456214a77e82f3e55ff7bd0` on `aba18e02f` before this
reading update. The candidate binary and public JSONL are under
`workspace/artifacts/lx10-cold/`. Its `receipts/` directory holds both
compatibility runs, the named race checks, artifact hashes,
`presence-*.log`, `native-*.log` and `native-summary.json`. The per-pin
logs retain the full recovered keys, source coordinates and classified
native residues.
