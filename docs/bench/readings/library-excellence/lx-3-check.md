LX-3a verdict: PASS

LX-3a ships `check` decided by the file alone. It passes on four things: the rerun reproduces the frozen corpus, seed and 24,839 case identities; the dispatched verifier compares the delivered `check` binary with the raw door on every applicable original and mutant and on the withheld cohorts; the path, tree-context, native-reply, count and provenance controls each fail when their behavior is removed; and the T11 and T16 bars are unchanged. It does not require a dialect to be proven.

Native grades were measured on this host for Go, Python and Terraform only. The grades of the other ten dialects with a native tool (CloudFormation, C#, Docker Compose, GitHub Actions, Helm, Java, JavaScript, Kubernetes, Kustomize and TypeScript) are copied by identity and input digest from the 2026-12-02 receipt, and the Dockerfile grades are frozen by the ruling. Go and Python meet the bars on measured grades. JavaScript meets them on copied grades, because this host has Node 26.12.0, not the pinned 26.10.0. Whether copied grades satisfy F160-R4 awaits the architect.

LX-3 verdict: PARTIAL. The row stays open for the dialects that need tree context, the BuildKit adapter, emission for TypeScript and Dockerfile, the E3 section of LX-43a and SARIF. C, C++ and Rust have unmeasured native syntax debt.

## Scope and method

The seeded replay enrolls the golden and four fixed-rank paths from the first eligible pin for each dialect, then up to 256 total pinned paths ranked across the eligible declared subjects. Helm adds three authored templates that remain unrendered. Git 2.56.0 applies the pinned sparse directory rules before rank selection. Each of four edit classes uses up to two distinct sites in the original. The classes are closing-delimiter deletion, mid-token truncation, stray-token insertion and operator duplication. All trials preserve source identities and SHA-256 digests. JavaScript mode follows the written extension and nearest pinned package.json, with Node syntax detection if the package leaves its type unspecified.

The scope correction removes out-of-scope Kustomize paths and replaces out-of-scope CloudFormation paths with the next eligible ranks.

The native parser's acceptance attests syntax or its local decode boundary. Compose, Kubernetes, Helm and the workflow parser reject some document shapes that are valid YAML. Those rejections stay in the native denominator. Missing dispatch, parser observations or native grades are uncovered. A TypeScript mutant triggered the pinned compiler's await/using declaration assertion and is ungraded. Compose results are also ungraded, including unavailable local inputs, a panic and an unclassified SSH diagnostic. No syntax proof depends on executing source, rendering workloads or applying resources.

T16 requires at least 200 accepted originals and 500 rejected mutants, zero false alarms, at least 90% detection and coverage of the entire enlisted syntax scope for proven. Below either population minimum the reading states sample below minimum. A false-alarm rate above 1% makes the cell ceiling and withholds every syntax error for that dialect.

## Run record

The replay ran on 2026-12-10 on the LX-3a tree (base `c94a48172`). The raw door is the calibration adapter linked against that tree's reader with the withholding hook overridden by `build_raw_door.py`, so the observations move with the tree. The reader files the run exercises are unchanged by the later verifier and documentation commits.

- Corpus, seed and identities: the 24,839 case identities (dialect, origin, source path, path, mutation) match the earlier receipt one for one and in order. Every input digest matches.
- Raw observations: dialect, observed, count and skipped are identical on every case. `incomplete` differs on 97 mutants (96 Kubernetes, 1 CloudFormation) that fail YAML decoding. The reader at this base marks them incomplete and the earlier receipt did not. No cell reads `incomplete`.
- Native grades: re-measured here for Go (2,309 cases), Python (2,199) and Terraform (1,261, OpenTofu 1.13.0). All match the earlier grades.
- Provenance: the full receipt marks each copied case `native_source:"frozen"`, and the verifier derives the two lists below from those marks and requires each line exactly once.

Native grades measured on this host: go, python, terraform.
Native grades copied from the earlier receipt, not measured on this host: cloudformation, csharp, docker-compose, dockerfile, github-actions, helm, java, javascript, kubernetes, kustomize, typescript.

- Frozen source: the copy source is the earlier per-case receipt merged with the Dockerfile grades, SHA-256 `1c9d809bfed1ee835188c4e382109f126b765db63f7708022e0f1790770bd5d0`. The replay refuses a file with another digest. It reproduces every earlier compact grade string. The pinned tools for the other dialects are not installed on the host that ran this replay: Java, C#, JavaScript, TypeScript, Docker Compose, Kubernetes, Helm, Kustomize, CloudFormation and GitHub Actions, with C, C++ and Rust holding no native grades. Their grades, and the Dockerfile grades the ruling freezes, are copied by identity and input digest from the earlier receipt through `--frozen-dockerfile` and `--frozen-dialect`. A missing or changed identity stops the replay. JavaScript is among the copied grades because the host has Node 26.12.0, not the pinned 26.10.0.
- Determinism: a first run with no native tools and this run agree on every identity, input digest and raw observation. An independent second replay of the same tree reproduced the per-case receipt byte for byte before the provenance marks existed (`59c44d4abb30b792f3271319a5c55828d1bed24da7c65bad31f6567247780a87`, compact `7f07c5f4d139e9013c09211cce60b68b403f3ff47690a97f6ab9fcc4e08f8fae`). The marks were then added to the recorded receipt, and fresh replays of the Kustomize and Dockerfile cohorts matched the marked shards byte for byte. The published digests below are those of the marked receipt. A full replay with marks has not been repeated.
- Cells: every row of the table below equals the earlier table. The proven set is Go, Python and JavaScript.
- Verifier: `verify_projection.py` ran with the raw door, the delivered `check` and the base `extract` (`c94a48172`). It replayed all 24,333 applicable cases through the raw door and the dispatched `check`, and compared `extract` and `extract -rows` bytes on 2,765 originals, 300 of them from the withheld cohorts. Its published-table and receipt-digest checks passed. Positions, kinds, expected tokens and caps match.
- Tree-context withholding: the delivered `check` reads 926 of those 24,333 cases as unobserved with `needs-tree-context`: 766 CloudFormation, 133 Kubernetes and 27 Helm. Their table cells still count the raw reader's diagnostics on those files. The delivered check does not report them. A control that rewrites the unobserved state in the dispatched output fails the verifier.

## Per-dialect result

<!-- lx3-syntax-table:begin -->
Replay population: 24839 cases, 24333 applicable, 506 with no edit site, 2804 accepted originals, 7 rejected originals, 14187 rejected mutants.

| Dialect | Accepted originals | False alarms | Raw detected / rejected mutants | Uncovered | State |
|---|---:|---:|---:|---:|---|
| c | 0 | 0 | 0 / 0 | 25 | unmeasured |
| cloudformation | 256 | 0 | 847 / 912 | 121 | partial |
| cpp | 0 | 0 | 0 / 0 | 25 | unmeasured |
| csharp | 256 | 0 | 1334 / 1478 | 33 | partial |
| docker-compose | 121 | 0 | 409 / 647 | 6 | partial |
| dockerfile | 43 | 42 | 22 / 24 | 0 | ceiling |
| github-actions | 188 | 0 | 487 / 978 | 144 | partial |
| go | 257 | 0 | 1630 / 1630 | 0 | proven |
| helm | 178 | 0 | 500 / 757 | 27 | partial |
| java | 257 | 2 | 1313 / 1354 | 18 | partial |
| javascript | 256 | 0 | 1362 / 1370 | 0 | proven |
| kubernetes | 254 | 0 | 775 / 951 | 142 | partial |
| kustomize | 59 | 0 | 158 / 164 | 0 | partial |
| python | 257 | 0 | 1499 / 1518 | 0 | proven |
| rust | 0 | 0 | 0 / 0 | 25 | unmeasured |
| terraform | 165 | 0 | 984 / 984 | 0 | partial |
| typescript | 257 | 7 | 1408 / 1420 | 1 | ceiling |
<!-- lx3-syntax-table:end -->

Native parsers (the pinned versions of the earlier receipt. Only Go, Python and Terraform ran here, and the others are copied as listed above):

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

These fix the cold review of that head. The measured cells, the copied-grade statements and the receipts above are unchanged here and move with the native-run delivery.

1. `check`: a second reading that ends in a deadline, a busy reader or an abandoned parser is an operational outcome. The file keeps its first observation, read as incomplete, and is never reported as `needs-tree-context`. A proven dirty first observation still fails `-strict`. The supervisor recycles the child when either reading is abandoned.
2. `check`: a parent interrupt handler covers the read and ends before the output is written, so an interrupt exits 1 and keeps the completed rows.
3. `verify_projection.py`: the reading is read as bytes with no newline translation, so a CRLF row fails the table check. The generator's byte comparison already refused it, and a control now pins that.
4. `replay.py`: the frozen grade key is the full case identity with dialect. A duplicate full key is an error.
5. `replay.py`: node and dotnet are the binaries given by `--js-node` and `--dotnet` (absolute paths), never found on `PATH`. A graded dialect whose tool flag is missing is an error.
6. The replay README states that an invalid batch reply leaves its chunk ungraded and the replay continues.

## Replay receipt

[Replay procedure](../../../../calibration/oracles/lang-library/lx3-check/README.md).

Per-case receipt SHA-256 `599a74fe0167efe35f6cc061761ad9c77adc951c8c9a863285242ba82e5843a0`. Each row binds the Git revision, path, source or mutation hash, raw door dialect, observation state and native acceptance verdict. The withheld rows count raw diagnostics before capability gating.

Count receipt SHA-256 `4830023e6a0034849a81110b3fa7d121e894df4b04ff7008c6652ded575c84fb`. The committed grade projection omits source and diagnostic text. The generator reduces its per-case grades into the same counts the verifier independently recomputes from the full receipt. Both render the table between the marker lines above from those counts, and the committed text must equal it byte for byte. No count is read from this reading.


## File-only check and verifier controls

The check decides from the file alone. It reaches a file through the door `extract` uses (`resolvePath`) and has no path lookup of its own, so a regular file used as a directory, a symlink followed by a parent step and an unsearchable directory name the same file or the same error in both verbs. A file whose reading changes when its ancestors hold the door's marker files, or that the door notes with empty siblings, reads unobserved. A test pins the dialects its probe files read as tree dependent (Ansible, CloudFormation, CUE, Docker Compose, Helm and Kubernetes), one pins the directory names that make a YAML file tree dependent (`templates`, `tasks`, `handlers`, `defaults`, `vars`, `meta`, `roles`, `group_vars`, `host_vars`, `inventory`, with every CUE file) beside the door's own list, and another pins the door's marker fields. The check applies no outside-root logic.

The verifier binds enrollment to the published aggregate before it calls a parser. It rejects a dropped original, a dropped trial and a substituted occurrence. Native batch replies have one boolean or explicit ungraded null per case. A reply the replay cannot decode leaves its cases ungraded with a reason. The Dockerfile grades are the frozen published ones.

The dispatched verifier places each input alone in its directory and compares the delivered `check` rows with the raw door. The raw door says which inputs the tree decides, by reading each file alone and again with every marker its ancestors can hold. The verifier requires the unobserved row, with the dialect of the file alone and no count or position, for exactly those inputs, and the ordinary projection for the rest. An observed row for a tree file, an unobserved row for an ordinary file and any other changed field each fail. The pinned raw adapter provides exact positions, diagnostic kinds and expected tokens. A fabricated same-count diagnostic or shifted position fails. A separate Go fixture has 128 errors and exposes the first 50 positions. The verifier rejects a changed population or per-cell count and regenerates the whole published table from the receipt for a byte comparison.
