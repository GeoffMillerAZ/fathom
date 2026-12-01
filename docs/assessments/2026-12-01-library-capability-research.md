# Research digest for the library excellence program (2026-12-01)

Three web surveys by research agents, condensed by the architect. Class of every external number: reported by its
source, not reproduced here. Several findings are abstract-level. Table-backed results below link to the primary source.

## R-A What coding agents measurably benefit from

| Capability | Evidence (source) | Needs |
|---|---|---|
| Syntax check on edit | SWE-agent ablation on SWE-bench Lite: edit with lint 18.0% resolved, without 15.0% ([SWE-agent, Table 3](https://arxiv.org/html/2405.15793v3)) | one file |
| File skeleton (headers, signatures, doc comments, no bodies) | Agentless: skeleton 58.33% vs whole file 53.67% localization recall, at about a seventh of the cost ([Agentless, Table 2](https://arxiv.org/html/2407.01489v2)) | one file |
| Windowed read with enclosing-symbol header | SWE-agent: 100-line window 18.0%, 30-line 14.3%, whole file 12.7% ([SWE-agent, Table 3](https://arxiv.org/html/2405.15793v3)) | one file |
| Search that returns hits with symbol context | LocAgent: removing entity search drops file accuracy@5 from 88.3 to 69.0 ([LocAgent, Table 6](https://arxiv.org/html/2503.09089v2)). SWE-agent: no search 15.7% vs 18.0% ([Table 3](https://arxiv.org/html/2405.15793v3)) | file tree |
| One-hop caller and callee neighborhood by name | RepoGraph: one-hop flattened input resolved 29.67% on SWE-bench Lite. Two-hop flattened input resolved 26.00%, below the study baseline ([RepoGraph, Table 4](https://arxiv.org/html/2410.14684v2)) | file tree |
| Ranked repository map under a token budget | Aider uses it. No ablation found | file tree |
| Syntax-aware chunks for retrieval | cAST reports gains ([cAST](https://arxiv.org/abs/2506.15655)). A workshop paper found line windows as good ([Practical Code RAG at Scale](https://arxiv.org/abs/2510.20609)). Contested | one file |
| Structural pattern search | ast-grep ships an agent skill. No measurement found | one file |
| Diff to touched symbols, related tests by name | No measurement found | one file, tree |

Cautions from the same survey:
- One study found agents rarely call semantic tools and that a language-server tool cost more tokens than grep for
  localization ([preliminary LSP study](https://arxiv.org/abs/2608.13568), abstract only). Lesson: enrich grep-shaped output, do not ask agents to learn a
  separate symbol API.
- More context is not better: flattened two-hop graphs reduced success in the RepoGraph study.
  The design uses small defaults and hard budgets.
- The benchmarks are mostly Python. Transfer to other languages is unverified.

## R-B Structural primitives other tools are built on

- Best value for least machinery: a structural diff between two versions of one file (GumTree, difftastic,
  Graphtage for data formats), per-function size and complexity (lizard, scc), and pattern or tree-query matching
  (ast-grep, tree-sitter queries). Diff matching is heuristic: report moves and renames as hints.
- Traps that need types, flow or a build to be trustworthy: breaking-change verdicts (Go apidiff needs
  type-checked packages, japicmp reads bytecode, cargo-semver-checks reads rustdoc JSON), dead-code detection
  (vulture rates its own findings 60 to 100 percent confidence, knip needs entry points), and code property graphs
  or data flow (Joern). A syntax-only library may report "signature text changed" or "no in-tree reference" as a
  candidate, never as a verdict.
- Test mapping by naming or imports is a ranked hint. The survey did not establish a transferable accuracy rate.
- Doc comments bound to symbols, deprecation markers and licence headers are syntax-only, with per-language rules.

## R-C Infrastructure and tooling: what consumers need, and what is sound offline

Readable from source alone (S), needs sibling files (SIB), needs rendering or execution and so cannot be sound
offline (X). Demand evidence is the existence of rules in hadolint, kube-linter, kube-score, tflint, actionlint and
zizmor, not usage counts.

- Dockerfile: stage graph and `COPY --from` links (S), base image split into registry, repository, tag and digest
  with a pin class (S), ARG and ENV scope with a value class (S), heredocs (S), copy sources against the build
  context (SIB). Final digests and `--build-arg` values are X. Trap: `FROM ${BASE}` is a defaulted value, not a literal.
- Compose: services, image, build context and Dockerfile link, `depends_on` graph (S), `include` and `extends`
  (SIB). The effective merged configuration and interpolation are X.
- Kubernetes manifests: object identity (S), image references (S), selector to label links, workload to object
  references, ConfigMap and Secret references, RBAC bindings (SIB). Trap: the deployed set may come from Helm or
  Kustomize, so a missing target is not proof of a dangling reference.
- Helm: chart metadata and dependencies (S), `.Values` read sites against `values.yaml`, `include` and `define`
  links (SIB). Rendered manifests are X.
- Kustomize: resource graph, patch targets, transformers, replacements (SIB). Remote bases, Helm charts and exec
  generators are X. Trap: transformers rename objects, so name matching across overlays needs them applied.
- Terraform and OpenTofu: providers, versions, variables, outputs, resources, module calls (S), local module graph
  (SIB), source and version pins (S), `moved` blocks (S), attribute references (S). `count` and `for_each`
  cardinality, remote modules and variable values are X.
- GitHub Actions and GitLab CI: `needs` graph, `uses` pin class, permissions, triggers and path filters (S),
  reusable-workflow contracts and local action inputs (SIB). Remote includes and matrices are X.
- Make, Taskfile, justfile: task graph (S), variable expansion and shell calls (X). No primary source was fetched.
- Cross-family links nobody in the sample builds end to end: Dockerfile to the workflow that builds it to the
  manifest that runs the image (joined by an image name string), Compose build context to Dockerfile, workflow path
  filters to the files that affect the job.
