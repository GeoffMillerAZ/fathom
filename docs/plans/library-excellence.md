# Library excellence — capability evidence and core parity

Status: accepted for build on 2026-12-01. All rows entered open.
Design and fixed bars: [library excellence](../design/library-excellence.md).
Decision: ADR-118. Plan grammar v2. Ratings are value / effort / risk on the accepted 1–5 scale.

An open symbol contract names a planned product entry point. A reading contract
requires the named verdict in the published reading. Each row also has to meet the
bar in the design. Lane work on LX-13 and LX-20 starts alongside wave A and updates
the matrix at integration. Verify with `fathom verify --service fathom --plan docs/plans/library-excellence.md`
before claiming a row.

## Wave A — capability set

- [x] LX-1 Generate the fact matrix from named tests and readings. Expose it through DialectInfo and the capabilities verb. Regeneration matches and every ring 1 pair has a state. 5 / 2 / 1 [LX-1] {id: LX-1, symbol: cmdCapabilities, package: cmd/fathom-lang}
- [x] LX-2 Wire the parity and release checks with exact debt mapped to plan rows. Prove rejection of injected unlisted unmeasured pairs, missing states for new capabilities, and debt on facts shipped previously. Main passes with recorded initial debt. 5 / 2 / 1 [LX-2] {id: LX-2, oracle: lexical, path: docs/bench/readings/library-excellence/lx-2-parity-gate.md, pattern: "^LX-2 verdict: PASS$", needs: LX-1}
- [ ] LX-3 Check syntax and publish the ring 1 mutation reading. Apply the zero false alarm and 90% native rejection detection bars by dialect. Publish the proof in `lx-3-check.md`. 5 / 2 / 2 [LX-3] {id: LX-3, symbol: cmdCheck, package: cmd/fathom-lang, needs: LX-2}
- [ ] LX-4 Read a bounded tree and expose annotate and find. Prove determinism, skip disclosure, agreement with at and product reachability of both verbs, then publish throughput. Publish the proof in `lx-4-tree-views.md`. 5 / 2 / 2 [LX-4] {id: LX-4, symbol: cmdAnnotate, package: cmd/fathom-lang, needs: LX-2}
- [ ] LX-5 Expose delta with explicit uncertainty. Prove both directions of changed-line coverage for every complete file in the registered Go history reading. Cover ambiguous shared Keys with reordered, edited and indistinguishable overloads. Publish the proof in `lx-5-delta.md`. 5 / 3 / 2 [LX-5] {id: LX-5, symbol: cmdDelta, package: cmd/fathom-lang, needs: LX-2}
- [ ] LX-6 Bind doc spans and expose skeleton outlines and window plans. Require zero wrong bindings on the named fixtures and prove the window size and containment properties. Exercise skeleton output and the window verb. Publish the proof in `lx-6-docspan-window.md`. 4 / 2 / 2 [LX-6] {id: LX-6, symbol: cmdWindow, package: cmd/fathom-lang, needs: LX-2}

[HLP-15](library-roadmap.md#lp-8-consumer-helpers) owns the dependency row export. Its rating
is 4 / 2 / 2 and the contract is in design §6.5.

- [ ] LX-7 Execute cookbook recipes for every new verb, including a readability report from the matrix and row export. 4 / 1 / 1 [LX-7] {id: LX-7, oracle: lexical, path: docs/bench/readings/library-excellence/lx-7-cookbook.md, pattern: "^LX-7 verdict: PASS$", needs: "LX-3,LX-4,LX-5,LX-6,library-roadmap.md#HLP-15"}

### Early tool joiner

- [x] T1-R4 Wire the bounded links command and pure joiner. Prove stable output, disclosed limits and unknowns, the provisional schema and one local include control. [T1-R4] {id: T1-R4, symbol: Links, package: pkg/lang/view, reachable_from: cmdLinks, min_tier: verified, needs: LX-2}

## Wave B — ring 1 language parity

Each row starts with a census. The outcome per pair is proven, partial with a
measured share, or a ceiling with a reason. LX-12 can also record non-applicability for an individual dialect with a reason. LX-14 through LX-16 wait for their architect specification.

- [x] LX-10 Read call-site lines for existing Go and tree-sitter reference edges. Preserve counts and output outside locations, prove source anchors and disclose malformed targets with no location. Measure scoped native occurrence agreement. Prove existing ring 1 tool reference lines or record the limit and keep new routes with their own rows. Require strict verification of every plan. 4 / 3 / 2 [LX-10] {id: LX-10, oracle: lexical, path: docs/bench/readings/library-excellence/lx-10-refline.md, pattern: "^LX-10 verdict: PASS$", needs: LX-2}
- [x] LX-11 Read spans for C, C++, C# and TypeScript with 100% oracle range agreement or classified residue and a reason. 4 / 2 / 2 [LX-11] {id: LX-11, oracle: lexical, path: docs/bench/readings/library-excellence/lx-11-span.md, pattern: "^LX-11 verdict: PASS$", needs: LX-2}
- [ ] LX-12 Census unbound references across ring 1. Record proven coverage, a reason for non-applicability, or a ceiling for each dialect. Build for demonstrated ring 1 view needs. 3 / 3 / 2 [LX-12] {id: LX-12, oracle: lexical, path: docs/bench/readings/library-excellence/lx-12-unresolved.md, pattern: "^LX-12 verdict: (PASS|NOT-APPLICABLE|CEILING)$", needs: LX-2}
- [ ] LX-13 Admit the Go dependency reader against GO-D1 to GO-D9. Grade both pools using GOD-M1 and publish B1 to B5. 5 / 3 / 3 [LX-13] {id: LX-13, oracle: lexical, path: docs/bench/readings/library-excellence/lx-13-go-deps.md, pattern: "^LX-13 verdict: PASS$"}
- [ ] LX-14 Admit Rust dependency facts against LX-RUST and ADR-114 B1 to B5. Prove the instrument before the held reading. 4 / 3 / 2 [LX-14] {id: LX-14, oracle: lexical, path: docs/bench/readings/library-excellence/lx-14-rust-deps.md, pattern: "^LX-14 verdict: (PASS|CEILING)$", needs: LX-2}
- [ ] LX-15 Census Java dependency facts, then record the admitted scope or a documented ceiling under LX-JAVA. 4 / 4 / 3 [LX-15] {id: LX-15, oracle: lexical, path: docs/bench/readings/library-excellence/lx-15-java-deps.md, pattern: "^LX-15 verdict: (PASS|CEILING)$", needs: LX-2}
- [ ] LX-16 Census the share of C, C++ and C# dependencies decidable from the repository view and record the architect's ruling. 3 / 4 / 3 [LX-16] {id: LX-16, oracle: lexical, path: docs/bench/readings/library-excellence/lx-16-deps-census.md, pattern: "^LX-16 verdict: CENSUS COMPLETE$", needs: LX-2}
- [x] LX-17 Correct the handwritten Go entry. Remove its numeric level or prove a check rejects handwritten levels that disagree with the generated table. 3 / 1 / 1 [LX-17] {id: LX-17, oracle: lexical, path: docs/bench/readings/library-excellence/lx-17-go-level.md, pattern: "^LX-17 verdict: PASS$", needs: LX-2}

## Wave C — ring 1 tool parity

Each lane updates its matrix cells in the same change as its facts. LX-21 and
LX-24 wait for their architect specification.

- [x] LX-20 Read Dockerfile stage links, image pins, scoped variables, heredocs and build-context inputs. Grade against the pinned BuildKit parser and report the L3 result. 4 / 2 / 2 [LX-20] {id: LX-20, oracle: lexical, path: docs/bench/readings/library-excellence/lx-20-dockerfile.md, pattern: "^LX-20 verdict: PASS$"}
  The reading matched 1,690 projected records on 75 comparable pinned inputs. It classifies nine dispatch exclusions and two native rejections. L3 is unmet.
- [ ] LX-21 Read Kubernetes identities, image parts, source disclosures and in-tree links. Grade declarations and lines against LX-K8S's pinned native oracles and classify the span residue. 5 / 3 / 2 [LX-21] {id: LX-21, oracle: lexical, path: docs/bench/readings/library-excellence/lx-21-kubernetes.md, pattern: "^LX-21 verdict: PASS$", needs: LX-2}
- [ ] LX-22 Read Compose services, images, Dockerfile links, dependencies, include and extends. Grade single-file fixtures and disclose merge and interpolation unknowns. 3 / 2 / 2 [LX-22] {id: LX-22, oracle: lexical, path: docs/bench/readings/library-excellence/lx-22-compose.md, pattern: "^LX-22 verdict: PASS$", needs: LX-2}
- [ ] LX-23 Read Kustomize resource, patch, transformer and replacement facts. Grade the graph against the pinned oracle and disclose remote and generated inputs. 3 / 2 / 2 [LX-23] {id: LX-23, oracle: lexical, path: docs/bench/readings/library-excellence/lx-23-kustomize.md, pattern: "^LX-23 verdict: PASS$", needs: LX-2}
  The source declaration census agrees on 57 native-decodable files. Effective joiner evidence remains open.
- [ ] LX-24 Census the Helm source facts and rendering ceiling. Read chart dependencies, values read sites and include and define links under the architect specification. 4 / 3 / 3 [LX-24] {id: LX-24, oracle: lexical, path: docs/bench/readings/library-excellence/lx-24-helm.md, pattern: "^LX-24 verdict: (PASS|CEILING)$", needs: LX-2}
- [ ] LX-25 Apply the registered HZ-3, HZ-4 and HZ-6 bars to Terraform and OpenTofu facts, local module graph, moved, removed and import blocks. 5 / 3 / 2 [LX-25] {id: LX-25, oracle: lexical, path: docs/bench/readings/library-excellence/lx-25-terraform.md, pattern: "^LX-25 verdict: PASS$", needs: LX-2}
- [ ] LX-26 Read GitHub Actions reusable-workflow contracts, permissions and uses pins. Grade against the pinned parser and disclose remote callees. 4 / 2 / 2 [LX-26] {id: LX-26, oracle: lexical, path: docs/bench/readings/library-excellence/lx-26-actions.md, pattern: "^LX-26 verdict: PASS$", needs: LX-2}
- [ ] LX-27 Expose one typed inventory with every entry tracing to a fact and source line. Preserve the declared constraints with their own class. Publish the proof in `lx-27-inventory.md`. 5 / 2 / 2 [LX-27] {id: LX-27, symbol: cmdInventory, package: cmd/fathom-lang, needs: LX-2}


### Additional ring 1 parity work

- [ ] LX-28 Grade symbol ranges against oracle node ranges for Docker Compose, Kubernetes, Helm, Kustomize, CloudFormation and GitHub Actions. Require 100% agreement or classify the residue. 4 / 2 / 2 [LX-28] {id: LX-28, oracle: lexical, path: docs/bench/readings/library-excellence/lx-28-tool-spans.md, pattern: "^LX-28 verdict: PASS$", needs: LX-2}
- [ ] LX-29 Bind declaration comment blocks for ring 1 tools under LX-6's doc-span bar. Run after wave C. 3 / 2 / 1 [LX-29] {id: LX-29, oracle: lexical, path: docs/bench/readings/library-excellence/lx-29-tool-docspans.md, pattern: "^LX-29 verdict: PASS$", needs: "LX-6,LX-20,LX-21,LX-22,LX-23,LX-24,LX-25,LX-26,LX-27"}
- [ ] LX-30 Join CloudFormation nested stacks and applications with explicit unknowns. Read template locations as inputs with a pin class. 3 / 2 / 2 [LX-30] {id: LX-30, oracle: lexical, path: docs/bench/readings/library-excellence/lx-30-cloudformation.md, pattern: "^LX-30 verdict: PASS$", needs: LX-2}
- [ ] LX-31 Census and design dependency edges for ring 1 tools other than Dockerfile under ADR-114. Use proven links with their unknowns. Await a ruling after census and design before claiming closure. 4 / 3 / 2 [LX-31] {id: LX-31, oracle: lexical, path: docs/bench/readings/library-excellence/lx-31-tool-deps.md, pattern: "^LX-31 verdict: (PASS|CEILING)$", needs: LX-2}
- [ ] LX-32 Census and design Kubernetes resource-door reads with value classes. Await a ruling after census and design before claiming closure. 4 / 3 / 2 [LX-32] {id: LX-32, oracle: lexical, path: docs/bench/readings/library-excellence/lx-32-kubernetes-resources.md, pattern: "^LX-32 verdict: (PASS|CEILING)$", needs: LX-2}
