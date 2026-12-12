LX-3a verdict: PASS

LX-3a ships `check` decided by the file alone. It passes on four things: the rerun reproduces the frozen corpus, seed and 24,839 case identities; the dispatched verifier compares the delivered `check` binary with the raw door on every applicable original and mutant and on the withheld cohorts; the path, tree-context, native-reply, count and provenance controls each fail when their behavior is removed; and the T11 and T16 bars are unchanged. It does not require a dialect to be proven.

Native grades were measured on this host for every dialect with a native tool except Dockerfile: CloudFormation, C#, Docker Compose, GitHub Actions, Go, Helm, Java, JavaScript, Kubernetes, Kustomize, Python, Terraform and TypeScript, each at the pin the 2026-12-02 run record names. The only copied grades are Dockerfile's, frozen by the ruling. Every measured grade equals the 2026-12-02 grade case for case, so every cell of the table is unchanged. Go, Python and JavaScript meet the bars on measured grades. TypeScript, Dockerfile, CMake and Templ stay `ceiling` with their withholding.

LX-3 verdict: PARTIAL. The row stays open for the dialects that need tree context, the BuildKit adapter, emission for TypeScript and Dockerfile, the E3 section of LX-43a and SARIF. C, C++ and Rust have unmeasured native syntax debt.

## Scope and method

The seeded replay enrolls the golden and four fixed-rank paths from the first eligible pin for each dialect, then up to 256 total pinned paths ranked across the eligible declared subjects. Helm adds three authored templates that remain unrendered. Git applies the pinned sparse directory rules before rank selection. The 2026-12-02 run used Git 2.56.0 and this host ran 2.54.0, and the case identities match one for one, so the selection did not depend on the version. Each of four edit classes uses up to two distinct sites in the original. The classes are closing-delimiter deletion, mid-token truncation, stray-token insertion and operator duplication. All trials preserve source identities and SHA-256 digests. JavaScript mode follows the written extension and nearest pinned package.json, with Node syntax detection if the package leaves its type unspecified.

The scope correction removes out-of-scope Kustomize paths and replaces out-of-scope CloudFormation paths with the next eligible ranks.

The native parser's acceptance attests syntax or its local decode boundary. Compose, Kubernetes, Helm and the workflow parser reject some document shapes that are valid YAML. Those rejections stay in the native denominator. Missing dispatch, parser observations or native grades are uncovered. A TypeScript mutant triggered the pinned compiler's await/using declaration assertion and is ungraded. Compose results are also ungraded, including unavailable local inputs, a panic and an unclassified SSH diagnostic. No syntax proof depends on executing source, rendering workloads or applying resources.

T16 requires at least 200 accepted originals and 500 rejected mutants, zero false alarms, at least 90% detection and coverage of the entire enlisted syntax scope for proven. Below either population minimum the reading states sample below minimum. A false-alarm rate above 1% makes the cell ceiling and withholds every syntax error for that dialect.

## Run record

The measured replay ran on 2026-12-11 on the LX-3a tree after its rebase onto main (code head `28594ede9`, base `ed488fdbe`). The raw door is the calibration adapter linked against that tree's reader with the withholding hook overridden by `build_raw_door.py`, so the observations move with the tree. The native tools of the ten dialects measured anew are the pinned releases, installed under a scratch directory with their published checksums verified, and run by absolute path. The dependency wheels of cfn-lint and the two dependency packages of the Roslyn adapter are recorded by version and digest, not checked against a published pin. Go's oracle is compiled into the raw door by the host's Go 1.27.4, Python runs on the host's CPython 3.13.17, and Terraform on the host's OpenTofu 1.13.0. Each version was confirmed by its version command. Node and dotnet are given by `--js-node` and `--dotnet`.

- Corpus, seed and identities: the 24,839 case identities (dialect, origin, source path, path, mutation) match the earlier receipt one for one and in order. Every input digest matches.
- Raw observations: identical on every case to the tagged replay of the same tree. Against the 2026-12-02 receipt, `incomplete` differs on 97 mutants (96 Kubernetes, 1 CloudFormation) that fail YAML decoding. The reader marks them incomplete and the earlier receipt did not. No cell reads `incomplete`.
- Native grades: measured here for thirteen dialects, listed below. Each measured outcome (accepted, rejected or ungraded) equals the 2026-12-02 outcome on every applicable case. Go, Python and Terraform were measured before as well and still agree.
- Provenance: the full receipt marks each copied case `native_source:"frozen"`, and the verifier derives the two lists below from those marks and requires each line exactly once.

Native grades measured on this host: cloudformation, csharp, docker-compose, github-actions, go, helm, java, javascript, kubernetes, kustomize, python, terraform, typescript.
Native grades copied from the earlier receipt, not measured on this host: dockerfile.

- Frozen source: the Dockerfile grades are copied by identity and input digest from the earlier per-case receipt merged with the Dockerfile grades, SHA-256 `1c9d809bfed1ee835188c4e382109f126b765db63f7708022e0f1790770bd5d0`, through `--frozen-dockerfile`. The replay refuses a file with another digest. No `--frozen-dialect` was given.
- Tagged replay: after the rebase, the replay with the earlier options (the ten dialects copied with `--frozen-dialect`, Dockerfile frozen) and a freshly built raw door reproduced the earlier per-case receipt `599a74fe0167efe35f6cc061761ad9c77adc951c8c9a863285242ba82e5843a0` byte for byte. The rebase changed no file the replay reads.
- Determinism: a second measured replay of the same tree, with its own freshly built raw door (the same binary digest), reproduced the per-case receipt and every per-dialect shard byte for byte.
- Cells: every row of the table below equals the earlier table. The proven set is Go, Python and JavaScript. No `check` cell changed state.
- Verifier: `verify_projection.py` ran on the measured receipt with the raw door, a `check` built from this tree and the base `extract` built at `ed488fdbe`. It replayed all 24,333 applicable cases through the raw door and the dispatched `check`, and compared `extract` and `extract -rows` bytes on 2,765 originals, 300 of them from the withheld cohorts (257 TypeScript, 43 Dockerfile). Its published-table, shard, provenance and receipt-digest checks passed. Positions, kinds, expected tokens and caps match. A candidate wrapper that rewrites the `needs-tree-context` reason fails it on Helm, and a copy of the receipt with one measured Java grade flipped fails its digest check.
- Tree-context withholding: the delivered `check` reads 926 of those 24,333 cases as unobserved with `needs-tree-context`: 766 CloudFormation, 133 Kubernetes and 27 Helm. Their table cells still count the raw reader's diagnostics on those files. The delivered check does not report them.

### The ten dialects measured in this delivery

Each was copied in the earlier delivery and is measured here. The count is the applicable cases, and every one of them matches the 2026-12-02 outcome.

- cloudformation: measured, cfn-lint 1.52.1 template decoder under CPython 3.13.17. 2,284 cases (1,371 accepted, 913 rejected).
- csharp: measured, Roslyn 5.9.0 syntax through the replay's adapter on .NET 10.0.12 (SDK 10.0.401). 2,303 cases (824 accepted, 1,479 rejected).
- docker-compose: measured, Compose 5.1.4 config. 990 cases (336 accepted, 648 rejected, 6 ungraded: an exit the replay cannot classify as a parse rejection, as before).
- github-actions: measured, GitHub Workflow Parser 0.3.61 on Node 26.10.0. 1,692 cases (714 accepted, 978 rejected).
- helm: measured, Helm 4.3.0 chart metadata loader. 1,396 cases (612 accepted, 757 rejected, 27 ungraded: the three authored templates and their mutants, which the chart loader does not read).
- java: measured, JavaParser 3.28.2 on Temurin JDK 21.0.12.1. 2,291 cases (937 accepted, 1,354 rejected).
- javascript: measured, Node 26.10.0 `--check` in the authored mode. 2,313 cases (942 accepted, 1,371 rejected).
- kubernetes: measured, kubectl 1.36.1 local annotate decode. 2,061 cases (1,107 accepted, 954 rejected).
- kustomize: measured, Kustomize 5.8.1 cfg grep YAML decode. 463 cases (299 accepted, 164 rejected).
- typescript: measured, TypeScript 5.5.2 parseDiagnostics on Node 26.10.0. 2,311 cases (890 accepted, 1,420 rejected, 1 ungraded on the compiler's await/using assertion).

Unmeasured: none of the ten.

Each dialect's measured grades are kept as their own shard beside the aggregate receipt, and the verifier checks every shard against its partition of the aggregate. Shard SHA-256: cloudformation `67c8427fc2ff5ae376fde14e5d1be6e94259b3df0d6394dcad89c92aee70d016`, csharp `56cda59d5334d1803fc9a94dd9e84e5a2a8bc710d6c8ea4d37f2ace3b29dad21`, docker-compose `7b82855dc24589b56e47933062190d3ee33fa39173713a3b99f1d4f4dfb90cda`, github-actions `25e4b07ef89ecccab9357986ad1bdf6b15858ec30b84ae45a93b52c6d8c8b7fc`, helm `2acbffc4bf116c8897ce000225337ba576c215c15bdd6b8d3d0d7cfbce13b2bb`, java `c698514ecafd6d52068b9bb2fed94e993e2aeda3c6270cd7f4ee215566657955`, javascript `33904619c5e2278890978f3fad62dffd722b6a145bb0f324eaffe60896f7a4dc`, kubernetes `a4d776308f85d2c109afdaabcb4e18dbd75c573e465822e1ddd700ec5da20cda`, kustomize `65c8064981901c152a3f58be54d02b34ca9de38f8afbb8b1a3d5db8c836fee53`, typescript `0e263bce1b130240f05d19d6d4f5581d3bcdf963fb4fea3f1ac7eef3a0488fb7`.

### TypeScript, measured beside 2026-12-02

Measured here: 257 accepted originals, 7 false alarms, 1,408 raw detected of 1,420 rejected mutants, 1 uncovered. The 2026-12-02 grades give the same figures, case for case. Seven false alarms exceed 1% of 257, so the measured row reads `ceiling` as well. The cell stays `ceiling` with its withholding by ruling, whatever this run measured, and the reader withholds TypeScript syntax findings as before.

## Per-dialect result

<!-- lx3-syntax-table:begin -->
Replay population: 24839 cases, 24333 applicable, 506 with no edit site, 2804 accepted originals, 7 rejected originals, 14187 rejected mutants.

| Dialect | Accepted originals | False alarms | Accepted mutants with an error | Raw detected / rejected mutants | Uncovered | State |
|---|---:|---:|---:|---:|---:|---|
| c | 0 | 0 | 0 | 0 / 0 | 25 | unmeasured |
| cloudformation | 256 | 0 | 0 | 847 / 912 | 121 | partial |
| cpp | 0 | 0 | 0 | 0 / 0 | 25 | unmeasured |
| csharp | 256 | 0 | 76 | 1334 / 1478 | 33 | partial |
| docker-compose | 121 | 0 | 0 | 409 / 647 | 6 | partial |
| dockerfile | 43 | 42 | 304 | 22 / 24 | 0 | ceiling |
| github-actions | 188 | 0 | 0 | 487 / 978 | 144 | partial |
| go | 257 | 0 | 0 | 1630 / 1630 | 0 | proven |
| helm | 178 | 0 | 0 | 500 / 757 | 27 | partial |
| java | 257 | 2 | 4 | 1313 / 1354 | 18 | partial |
| javascript | 256 | 0 | 0 | 1362 / 1370 | 0 | proven |
| kubernetes | 254 | 0 | 0 | 775 / 951 | 142 | partial |
| kustomize | 59 | 0 | 0 | 158 / 164 | 0 | partial |
| python | 257 | 0 | 23 | 1499 / 1518 | 0 | partial |
| rust | 0 | 0 | 0 | 0 / 0 | 25 | unmeasured |
| terraform | 165 | 0 | 0 | 984 / 984 | 0 | partial |
| typescript | 257 | 7 | 17 | 1408 / 1420 | 1 | ceiling |
<!-- lx3-syntax-table:end -->

Native parsers (the pinned versions of the earlier receipt. Every one ran here except the BuildKit adapter, whose Dockerfile grades are copied):

- go: Go 1.27.4 go/parser
- java: JavaParser 3.28.2
- c: Unavailable
- cpp: Unavailable
- csharp: Roslyn 5.9.0 Preview syntax
- python: CPython 3.13 ast.parse
- javascript: Node 26.10.0 authored JavaScript mode
- typescript: TypeScript 5.5.2 parseDiagnostics
- rust: Unavailable
- dockerfile: BuildKit 0.33.1 parser and instruction parser
- docker-compose: Compose 5.1.4 config
- kubernetes: kubectl 1.36.1 local annotate decode
- helm: Helm 4.3.0 chart metadata loader
- kustomize: Kustomize 5.8.1 cfg grep YAML decode
- terraform: OpenTofu 1.13.0 fmt from stdin
- cloudformation: cfn-lint 1.52.1 template decoder
- github-actions: GitHub Workflow Parser 0.3.61

Docker Compose, Helm, Kustomize, Terraform and GitHub Actions report sample below minimum. Dockerfile also falls below the two population minimums and its false-alarm rate independently triggers withholding.

Java retains false alarms below the withholding bar. They are Guava type-use annotations on varargs. `guava/src/com/google/common/base/Platform.java` flags the annotated ellipsis at line 83. `guava/src/com/google/common/base/Preconditions.java` flags annotated varargs declarations and their neighboring parameter boundaries, including the declaration at lines 161–162.

TypeScript withholds syntax findings after exceeding the false-alarm bar on native-accepted originals. The affected paths in the fp-ts pin are `src/StateReaderTaskEither.ts`, `src/TraversableWithIndex.ts`, `src/IOOption.ts`, `src/Option.ts`, `src/TaskOption.ts`, `src/Tree.ts` and `src/Traversable.ts`. The grammar flags generic curried arrow signatures, overload assignments, and their nesting with intersections and unions.

Dockerfile withholds syntax findings after exceeding the false-alarm bar on native-accepted originals. The grammar flags shell-form RUN continuations with POSIX bracket tests and with PowerShell bracketed type literals. No filename admission changes. The deciding input for each ceiling is a pinned grammar that accepts the affected constructs. LX-53 is reserved for the TypeScript and Dockerfile re-pin or patch.

C and C++ need pinned Clang syntax observations with the enrolled translation-unit and include context. Rust needs a pinned independent syntax parser. CMake and Templ are ceilings because their default line scanners cannot report a syntax failure. A file whose classification reads the tree around it reports `checked:false`, `check_state:"unobserved"` and reason `needs-tree-context`, whatever its path or root. That covers CloudFormation, Kubernetes and Helm files under those directories, Ansible role files, CUE and Timoni module files and the other classes in the door's marker list. `-strict` passes over unobserved files. Chart-root values files are not among them and keep their ordinary YAML syntax check.

The strict command fails for dirty inputs only in proven dialects. Other findings are advisory. Unreadable file arguments keep the standard input error status. The JSONC control observes an unfinished ARM block comment at its opening position without including its text.

The compatibility replay covers native-accepted originals in the ordinary wire cohort and every native-accepted original from the withheld dialects. The dispatched verifier compares the candidate check result on every applicable original and mutant. It rejects a candidate wrapper that removes the Python diagnostics.

### F165 delta: code changes after `673f1a46d`

Items 1 to 6 fix the cold review of that head. Item 7 is the F166-R4 pin. The native measurement changed no code.

1. `check`: a second reading that ends in a deadline, a busy reader or an abandoned parser is an operational outcome. The file keeps its first observation, read as incomplete, and is never reported as `needs-tree-context`. A proven dirty first observation still fails `-strict`. The supervisor recycles the child when either reading is abandoned.
2. `check`: a parent interrupt handler covers the read and ends before the output is written, so an interrupt exits 1 and keeps the completed rows.
3. `verify_projection.py`: the reading is read as bytes with no newline translation, so a CRLF row fails the table check. The generator's byte comparison already refused it, and a control now pins that.
4. `replay.py`: the frozen grade key is the full case identity with dialect. A duplicate full key is an error.
5. `replay.py`: node and dotnet are the binaries given by `--js-node` and `--dotnet` (absolute paths), never found on `PATH`. A graded dialect whose tool flag is missing, or names a directory rather than an executable file, is an error.
6. The replay README states that an invalid batch reply leaves its chunk ungraded and the replay continues.
7. A test derives the dialects whose `check` cell reads `ceiling` from the capability table and pins the set (CMake, Dockerfile, Templ and TypeScript), so a change of that set fails the gate until a ruling names it.

## Replay receipt

[Replay procedure](../../../../calibration/oracles/lang-library/lx3-check/README.md).

Per-case receipt SHA-256 `be2352749729c0db723fb0b4fbab8a87b4a10828c799e37e0c999468d55317ac`. Each row binds the Git revision, path, source or mutation hash, raw door dialect, observation state and native acceptance verdict. The withheld rows count raw diagnostics before capability gating.

Count receipt SHA-256 `bbc48ed525e3901796241976157f7f173ac220c661709cd6af229c6fdfcd09ed`. The committed grade projection omits source and diagnostic text. The generator reduces its per-case grades into the same counts the verifier independently recomputes from the full receipt. Both render the table between the marker lines above from those counts, and the committed text must equal it byte for byte. No count is read from this reading.


## File-only check and verifier controls

The check decides from the file alone. It reaches a file through the door `extract` uses (`resolvePath`) and has no path lookup of its own, so a regular file used as a directory, a symlink followed by a parent step and an unsearchable directory name the same file or the same error in both verbs. A file whose reading changes when its ancestors hold the door's marker files, or that the door notes with empty siblings, reads unobserved. A test pins the dialects its probe files read as tree dependent (Ansible, CloudFormation, CUE, Docker Compose, Helm and Kubernetes), one pins the directory names that make a YAML file tree dependent (`templates`, `tasks`, `handlers`, `defaults`, `vars`, `meta`, `roles`, `group_vars`, `host_vars`, `inventory`, with every CUE file) beside the door's own list, and another pins the door's marker fields. The check applies no outside-root logic.

The verifier binds enrollment to the published aggregate before it calls a parser. It rejects a dropped original, a dropped trial and a substituted occurrence. Native batch replies have one boolean or explicit ungraded null per case. A reply the replay cannot decode leaves its cases ungraded with a reason. The Dockerfile grades are the frozen published ones.

The dispatched verifier places each input alone in its directory and compares the delivered `check` rows with the raw door. The raw door says which inputs the tree decides, by reading each file alone and again with every marker its ancestors can hold. The verifier requires the unobserved row, with the dialect of the file alone and no count or position, for exactly those inputs, and the ordinary projection for the rest. An observed row for a tree file, an unobserved row for an ordinary file and any other changed field each fail. The pinned raw adapter provides exact positions, diagnostic kinds and expected tokens. A fabricated same-count diagnostic or shifted position fails. A separate Go fixture has 128 errors and exposes the first 50 positions. The verifier rejects a changed population or per-cell count and regenerates the whole published table from the receipt for a byte comparison.

## 2026-12-12 LX-43e finding (F213-R4)

For Python, `check` reports a syntax error, and `-strict` exits 1, on an annotation that compares a subscripted name, such as `x: List[str] == []`, which CPython 3.13 accepts. T16 counts false alarms on accepted originals only. The LX-43e count found 23 among 424 accepted mutants.

The 23 are duplicate-operator mutants of the fastapi pin (`x: T = v` read as `x: T == v`). JavaScript reads 0 of 686 on the same count. The cells above are unchanged: Python stays `proven` under T16 as written. Whether accepted mutants join the false-alarm bar is the deferred row LX-3t.

## 2026-12-12 F226 disposition

The run record and F213 finding describe the bars and strict exit at the time of those readings. The table now applies F226 to the same committed grades and adds accepted mutants with an error. Withholding above one percent still uses accepted originals. `Proven` also requires zero accepted-mutant errors after any architect-approved committed exclusions. Go and JavaScript remain proven. Python is partial with 23 accepted-mutant errors and 1,499 of 1,518 native-rejected mutants detected. Python findings are advisory and do not fail `check -strict`. [LX-3t reading](lx-3t-accepted-mutants.md)
