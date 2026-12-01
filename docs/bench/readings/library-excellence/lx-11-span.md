# LX-11 symbol span reading

LX-11 verdict: PASS

The original range metric improved for C++ and C#. Paired witnesses account for
every remaining miss. All four span capabilities remain partial. The plan row is
open for foreman verification.

## Pinned census and replay

The four baseline readings at 60d77debf5c746be8a2bcd129bcf76a54712b751
reproduced each subject's original range counts. The same oracle output graded
the changes. The committed [C++](../lang/cpp.json) and [C#](../lang/csharp.json)
readings adopt the new range counts. The [C](../lang/c.json) and
[TypeScript](../lang/typescript.json) range counts reproduced. All four
level grades held.
ScoreL1 pairs nearest definitions one-to-one by file and bare name within two
start lines. A pair with an oracle end is eligible and scores agreement when
Fathom has a positive end within one line.

| Dialect | Committed and reproduced | With LX-11 |
|---|---:|---:|
| C | 5242/5251 | 5242/5251 |
| C++ | 5930/5950 | 5933/5950 |
| C# | 21707/22499 | 22497/22499 |
| TypeScript | 3678/3710 | 3678/3710 |

| Public subject | Commit | Files / bytes | Baseline | Replay | Range truth |
|---|---|---:|---:|---:|---|
| curl/curl | 01346829096c61b372692f6dc43ffa778c6caccd | 1023 / 9227533 | 3457/3458 | 3457/3458 | Clang AST A |
| libuv/libuv | 840404ce8ba7cc0204be52389a6cfff9f2c90fb6 | 369 / 3308176 | 1785/1793 | 1785/1793 | Clang AST A |
| fmtlib/fmt | 1be298e1bd68957e4cd352e1f676f00e07dcfb57 | 60 / 1032410 | 3312/3324 | 3312/3324 | ctags B 3228/3240 and Clang AST A 84/84 |
| gabime/spdlog | 79524ddd08a4ec981b7fea76afd08ee05f83755d | 116 / 489588 | 1190/1190 | 1190/1190 | ctags B 1150/1150 and Clang AST A 40/40 |
| nlohmann/json | 55f93686c01528224f448c19128836e7df245f72 | 46 / 953214 | 1428/1436 | 1431/1436 | ctags B and zero Clang AST pairs |
| App-vNext/Polly | 9ad5ae9b4ff9beb4321b0762249ce173b984f817 | 801 / 4479791 | 7344/8136 | 8134/8136 | Roslyn syntax B |
| JamesNK/Newtonsoft.Json | 4e13299d4b0ec96bd4df9954ef646bd2d1b5bf2a | 944 / 7091764 | 14363/14363 | 14363/14363 | Roslyn syntax B |
| ReactiveX/rxjs | 72bc92191ab959e27a969dc4476e14d95416573f | 586 / 3061205 | 902/902 | 902/902 | scip-typescript A |
| gcanti/fp-ts | 669cd3ed7cb5726024331a7a1cf35125669feb30 | 271 / 2436144 | 2776/2808 | 2776/2808 | scip-typescript A |

C uses the AST companion's ranges from 357 curl translation units, six with
missing generated sources, and 246 libuv units with no failures. Macros have
no AST range. scip-clang supplies the C definition family without enclosing
ranges. Its active-line and SCIP-document exclusions remain in that family.
C++ uses ctags for L1 and adds Clang AST range pairs from 31 fmt, 34 spdlog and
78 json units, with no dump failures. The current AST driver adds two agreeing
fmt functions under an extern "C" linkage node, which would move the denominator
to 3326. Running the driver from the committed C++ reading's f2b852ab restored
the 3324-pair population. C# uses Roslyn's syntax dump and first-seen definition
key across preprocessor passes. Its semantic dump and scip-dotnet serve other
families. TypeScript scores explicit SCIP enclosing ranges. Of its 4008 matched
definitions, 298 lack an eligible range. Neither TypeScript index has a TSX document.

The original explicit file restrictions were kept.

- fmt uses `include/**,src/**,test/*.cc,test/*.h,test/fuzzing/**`.
- spdlog uses `include/spdlog/*.h,include/spdlog/cfg/**,include/spdlog/details/**,include/spdlog/sinks/**,src/**,tests/*.cpp,tests/*.h,example/**`. Its vendored fmt is outside scope.
- json uses `include/**`. rxjs uses `src/**,spec/**,spec-dtslint/**`.
- The other subjects use root discovery, its language ownership and normal exclusions. The runs created zero untracked or generated paths in measured checkouts. Oracle builds and dependency installs used separate copies.

## Eligible kinds

These counts use oracle-side canonical kinds and include the misses.

| Subject / source | Eligible kinds |
|---|---|
| curl AST | enum 23, function 3015, struct 299, type alias 121 |
| libuv AST | enum 10, function 1592, struct 74, type alias 110, union 7 |
| fmt ctags | class 99, enum 31, function 2343, macro 251, namespace 63, struct 452, union 1 |
| fmt AST | enum 6, function 78 |
| spdlog ctags | class 99, enum 7, function 757, macro 97, namespace 155, struct 35 |
| spdlog AST | function 40 |
| json ctags | class 31, enum 8, function 754, macro 488, namespace 30, struct 124, union 1 |
| Polly Roslyn | class 847, enum 15, enum member 65, field 733, interface 41, method 5073, namespace 790, property 519, struct 51, type alias 2 |
| Newtonsoft.Json Roslyn | class 1568, enum 101, enum member 468, field 1231, interface 49, method 7330, namespace 944, property 2623, struct 28, type alias 21 |
| rxjs SCIP | class 50, enum 2, function 534, interface 85, method 194, type alias 37 |
| fp-ts SCIP | class 2, function 1961, interface 702, method 7, type alias 136 |

## Repaired spans and residue

The ordered extractor symbol hash with only EndLine zeroed is identical before
and after for each subject. The measured-file lists, eligible-pair multisets,
and counts outside the range metric agree. The only output changes are 790
CSharpNamespace ends in Polly and three CppMacro ends in json.

The C# grammar's file-scoped namespace node ends at its header. Roslyn spans
its members, so the reader now extends the reported end through the final member
or using or extern directive. The C++ parser stops three continued macro
definitions at a comment. The old ctags end deltas were −5, −24 and −65. The
reader now follows physical line splices through the directive. The parser's own boundaries still drive call ownership, containment and packages.

The residual end deltas are Fathom minus the oracle. Each residual pair has a
start delta of zero and matching canonical kinds.

| Subject | Residual pairs and end deltas | Boundary observed in the pinned source and oracle |
|---|---|---|
| curl | 1 function, −9 | Alternative preprocessor branches split an if/else chain. The AST follows the build's active branch to the function's outer brace. The written parser stops at an inner brace. |
| libuv | 7 structs, +14, +41, +83, +94, +109, +134, +466 | Bare field-list macros expand into declarations in the build. The AST places each end at the written struct close. The unexpanded parser runs into a later declaration. |
| libuv | 1 function, +191 | Two conditional if headers open the same block. The build selects one. The written parser runs into subsequent definitions. |
| fmt | 5 classes and 3 structs. Class deltas −90, −42, −25, −7, +102. Struct deltas −21, −14, +1769. | Template record bodies contain macro spellings. Ctags ends at each record's closing brace. Six parser ends fall within the record and two end in later declarations. |
| fmt | 4 functions, −3, −2, +23, +82 | Two bodies end early around try/catch macro spellings. One macro-decorated member consumes its class end. One test-framework macro invocation paired as a function extends past its written body into subsequent declarations. |
| json | 1 class, −522, and 4 functions, −5 twice and −3 twice | The iterator class ends at a nested member. Four functions end inside bodies containing try/catch macro spellings. Ctags ends at the declared outer braces. |
| Polly | 2 expression-bodied methods, −2 each | A shared header precedes a conditional expression. Roslyn records the no-symbol branch first. The reader's existing syntax recovery reads the first written branch, which ends two lines earlier. |
| fp-ts | 32 interfaces, −2 to −18 | All 32 interfaces have adjacent separatorless generic call signatures. SCIP's range reaches the closing brace. A synthetic reproduction with generic return types yielded two grammar faults. Adding semicolons yielded a clean parse. |

## Commands and receipts

The [compiler recipe](../../../../calibration/oracles/scip-clang/README.md)
used its subject flags with CMake 4.5.1 and Apple Clang 21.0.0
(clang-2100.3.34.2). The spdlog database retained 34 subject entries out of
141. scip-clang 0.4.0 matched its release SHA-256
`ff042fbc8a029f09f4b69fc7692e290e21c52923593207ee52d4e7439473ec64`.
C++ used Universal Ctags 6.2.1. The [Roslyn recipe](../../../../calibration/oracles/roslyn/README.md)
used .NET SDK 10.0.401 and Roslyn 5.9.0. scip-dotnet 0.2.14 was staged and
version-checked. It contributes no range truth. The
[TypeScript recipe](../../../../calibration/oracles/scip-typescript/README.md)
used scip-typescript 0.4.0, Node 26.10.0 and npm 11.19.1 with lockfiles and
scripts off.

S is a measured clone, O a separate oracle clone, DB its documented compilation
database, and A an ignored artifact directory. NAME is the pinned subject name
and ONLY is the restriction above. GLOBS and SCOPE_ARGS follow the TypeScript
oracle recipe and measured restrictions respectively.

```sh
clang-ast-defs -subject "$O" -compdb "$DB" -tier A -jobs 2 >"$A/preproc.ranges.json"
preproc -subject "$O" -compdb "$DB" -tier A >"$A/preproc.json"
(cd "$O" && scip-clang --compdb-path "$DB" --index-output-path "$A/index.scip")

git show f2b852ab:calibration/oracles/clang-ast-defs/main.go >"$A/clang-ast-fmt.go"
go build -o "$A/clang-ast-fmt" "$A/clang-ast-fmt.go"
"$A/clang-ast-fmt" -subject "$O" -compdb "$DB" -jobs 2 >"$A/preproc.ranges.json"

printf '{"tool":"clang-preprocessor","tier":"A"}\n' >"$A/preproc.json" # C++ range-only replay

dotnet "$ROSLYN/RoslynDump.dll" "$O" >"$A/roslyn.raw.json"
jq 'del(.calls)' "$A/roslyn.raw.json" >"$A/roslyn.json"

(cd "$O" && npm ci --ignore-scripts --legacy-peer-deps --no-audit --no-fund)
bash calibration/oracles/scip-typescript/run.sh "$TOOLS" "$O" "$A/index.scip" "${GLOBS[@]}"

indexbench lang-oracle -dialect c -subject "$S" -subject-name "$NAME" -scip "$A/index.scip" -scip-tier A -scip-defs -tool-oracle "$A/preproc.json" -unmatched "$A/unmatched.json" -out "$A/reading.json"
indexbench lang-oracle -dialect cpp -subject "$S" -subject-name "$NAME" -only "$ONLY" -tool-oracle "$A/preproc.json" -unmatched "$A/unmatched.json" -out "$A/reading.json"
indexbench lang-oracle -dialect csharp -subject "$S" -subject-name "$NAME" -tool-oracle "$A/roslyn.json" -unmatched "$A/unmatched.json" -out "$A/reading.json"
indexbench lang-oracle -dialect typescript -subject "$S" -subject-name "$NAME" "${SCOPE_ARGS[@]}" -scip "$A/index.scip" -scip-defs -unmatched "$A/unmatched.json" -out "$A/reading.json"
```

For C++ the replay used a tier-A preprocessor envelope alongside the AST dump
and the harness's ctags runner. C++, C# and TypeScript used only the relevant
range families for the comparison to the historical reading. The harness
provided measured-file lists through `-unmatched`. The scratch Go overlay
logged each accepted pair at the existing ScoreL1 scoring site, with both
kinds, starts, ends and the end delta. Both replay commands and the unmodified
truth and witness files are retained locally under `workspace/lx11/`.
The truth bytes were shared by both runs. On the synthetic macro, ctags moved
the end from line 5 to line 6 when a continued body line was inserted.

Tracked-set manifests used the language breadth §13.3.1 recipe before and
after the final replay. Each digest matches. Scope is the root except
for json, whose manifest covers include. The lists include tracked files
outside measurement, such as other languages, docs and excluded subtrees.
The nine manifests contain zero symlinks and gitlinks.

| Subject | Tracked files / bytes | Tracked-set SHA-256 |
|---|---:|---|
| curl | 4472 / 18270890 | `e818a7a206c012ca23c26f9ffa4d61e137fe2750800759b7d74c142139995b5d` |
| libuv | 483 / 4703632 | `077be05ed3492e79b2e70333c12460c29cdc342197fbe0e29aa3133805c66e78` |
| fmt | 142 / 3093051 | `5805a5fe1abf223ee7dffc409d74f6e44e909c06353b4b442744597b039b675f` |
| spdlog | 177 / 1210549 | `61cee59630f5a71436abafddc625992b2288c5693ecf81f2189ab3dd3775a61d` |
| json | 46 / 953214 | `513df038dab46c88f3eae96cc5c3f3ea65273b487478018d1aa22484d76514ff` |
| Polly | 1032 / 9375387 | `dd1c9dc73835b390225b22da79175d98b97d5af76a56133fe4f05582ed362e04` |
| Newtonsoft.Json | 1169 / 16532362 | `5ff1beac87b7a578a17b3eb22de895e8592589abbd6f9bd866bc1e1cc8b4913e` |
| rxjs | 1308 / 13661631 | `416e6e854c92cb53d1f6b65f51dc90e96ee427403c296ed1366c3fc4226421f1` |
| fp-ts | 431 / 4499544 | `017969c26316b57cb482af3234d950f8fc69c375b9fb80a5d6197816e9c6f262` |

| Range truth artifact | SHA-256 |
|---|---|
| `curl.preproc.ranges.json` | `9fa8ffe0c5fcba249c2c455790c6d15dcbbf6b80178a4bcff27313a5138b5e5e` |
| `libuv.preproc.ranges.json` | `c065b4ae6e484478bf37bb085dc5dc27164323f2bc0b45c4d3ad095a518cd8fc` |
| `fmt.historical.ranges.json` | `4ededebc52041156ea04926f19442e3252935daccb43bbf491c0b0cbe58339d2` |
| `spdlog.preproc.ranges.json` | `41bc1acedfe698f740befb8c81c9e0fdf46cf34b710d3c110ebcc6d90bd5d46d` |
| `json.preproc.ranges.json` | `b6c64476f126dbeb2319f742f6cab13a8ebb5d0c4ae77eddac67fd4bc35e2fd0` |
| `Polly.roslyn.json` | `8ab3fc3e00532d70b059d53f73917ce98a805e1099131063fbf83b68a6f93ea8` |
| `Newtonsoft.Json.roslyn.json` | `06f2bad278b6ed671cf819131968d075e36ea63eec94544ddd34370c723549d3` |
| `rxjs.pinned.scip` | `81efcdae2896f2481c5f0d6b6573a3960db30ff2c35aee9402b99ac5bc9527d7` |
| `fp-ts.pinned.scip` | `c3e47cdfd5b79ca8ee0caea4aa4e9c73e5b847f0d290361231ee49f8dec953b2` |
| `fmt.ctags.truth.jsonl` | `f39fe39d85fe5659073f6714bb6de95cf0362ff796f98b0f2b9a47dbbb805019` |
| `spdlog.ctags.truth.jsonl` | `49835798269929ede58ffc92e65ed41d67e899324d4619a941c61951f230bcc7` |
| `json.ctags.truth.jsonl` | `0330d69c05f7cb78ba4d714674b603c82b86a200efeae06c287cc248b4b8f136` |

Sorted residual records include the oracle, file, name, canonical kinds,
starts, ends and end delta. The receipts below hash their tab-separated fields
with one newline per record.

| Subject | Residual witness SHA-256 |
|---|---|
| curl | `2c4518aaf1630343d22a34ec8e36f712028d34a4016f65f8d127676226757d62` |
| libuv | `ed99c6df5f2973a1c9c5cc861f386b0240e7fdb65f9568c8588f6b8e46c469e0` |
| fmt | `fcebbcedb969b6d34cca098132dcc6b5a6e004c918261a512a19eed57bdd30ea` |
| json | `506aabfc35b9b7df8703ecef7c893ef2497c540ed8d6a23e5d310fe930ef859d` |
| Polly | `631d2397ce81d3fa9a5a7c380529cedc45785c575af3d36d05a7e1f6810ff1fe` |
| fp-ts | `ec2a2e0ebe0def1d7289492a1619095f3f0e8dd63b5effba8949ee2b46bf9107` |

The replay script SHA-256 is
`fae8843b6ae041f7fded830739c9015e5ce57f1d2111ea7edc8c91f91f82b6da`.
Focused race runs passed for the four dialects' goldens, the public reader
span regressions, the public CLI golden and the existing range scorer.
The two added regression tests failed on their original short spans before
the extractor edits.

Final endpoint controls cover C# recovery with inactive members and
parenthesized literal branches, and C++ raw strings, spliced comment delimiters
and whitespace before a spliced newline. All controls failed before the final
fixes and passed with the race detector. Replaying the pinned subjects again
matched the ordered masked symbol output, all range witnesses and the four
authorized golden values.
