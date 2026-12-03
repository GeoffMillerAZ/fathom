PASS: rule S (unique declaration, the exact core) G1 0 disagreements over 2,798 graded bound sites (guava 1,766, gson 1,032; floor 1,000 on two subjects with at least 300 each), class T 3 of 2,801 bound (0.11%, cap 1%); G2 2,801 of 12,152 import sites bound (0.2305, floor 0.20); retrofit not measured (its build cannot run here; rule S binds none of its sites); development pool only, holdout owed (apache/commons-io, FasterXML/jackson-core).

LX-65 (issue 403) grades the Java reader's binding by unique declaration against scip-java, a
build-aware tool, and ships it only if the grade is clean. Before this row the reader bound an
import only when the root rule (D3) admitted both the importing and the declaring file, and D3
admits no module of the three pinned subjects, so the reader stated 0 Java file edges on them
(`lx-15-java-census.md`).

## 1. The count before build

| Subject (pin) | Import sites (reader, recount) | Committed reading | Rule S bound, non-self | Self | Share |
|---|---:|---:|---:|---:|---:|
| guava `c5b5a383` (scope `guava`) | 6,522 | 6,522 | 1,766 | 18 | 0.2708 |
| retrofit `3ab0f1a2` | 2,952 | 2,952 | 0 | 0 | 0.0000 |
| gson `fcd41690` | 2,678 | 2,678 | 1,035 | 0 | 0.3865 |
| Total | 12,152 | 12,152 | 2,801 | 18 | 0.2305 |

G2's floor is 20 percent of all three subjects' sites, whatever their truth status. Rule S binds
2,801 (2,819 with the self sites, which neither gate counts). Decision at the floor: build.

## 2. Truth (T1 to T6)

- **Tool.** scip-java 0.12.3 (`com.sourcegraph:scip-java_2.13`), through coursier 2.1.9 run from
  its Maven Central jars (the launcher's download host is refused in this environment), JDK
  21.0.13.1 (`21.0.13.1+2-1-24.04.1-Ubuntu`). Versions are recorded under `scipJava` in
  `calibration/oracles/deps-java/pins.json`. Caches, clones, indexes and truth files are in a
  scratch directory outside the repository and are not committed.
- **Two clones per subject (T2b).** Each build runs in one clone; the reader and both rules run
  in a second clean clone at the pin, asserted by HEAD and pinned file count (611, 306, 264).
- **guava.** `run.sh $JDK <clone>/guava <out> clean verify -DskipTests -Dmaven.javadoc.skip=true
  -Dmaven.source.skip=true -Dmaven.repo.local=<scratch>/m2 -t <scratch>/toolchains.xml` with the
  README's two wrapper symlinks in the build clone only. The build's `toolchains-maven-plugin`
  requires a `temurin` JDK 26 (compiler) and 21 (tests) and downloads them from a host this
  environment refuses; the scratch `toolchains.xml` declares the pinned JDK 21.0.13.1 for both, so
  javac 21 compiles. No file of the subject changes. 611 documents.
- **gson.** `run.sh $JDK <clone> <out> clean verify -DskipTests -Pdisable-error-prone
  -Dmaven.javadoc.skip=true -Dmaven.source.skip=true -fae ...` with
  `JDK_JAVAC_OPTIONS=-Xlint:-options`: scip-java's option injector drops the profile's
  `-Xlint:all,-options`, and gson's `failOnWarning` then fails javac 21 on its own
  obsolete-release warning. Every module compiles its main and test sources; the build then
  fails at `test-shrinker`'s R8 step (`com.android.tools:r8:9.4.14` is on a refused host), after
  compilation, so scip-java writes no index. The index is converted from the same compilation's
  SemanticDB files: `scip-java index-semanticdb --cwd <clone> --output gson.scip
  target/semanticdb-targetroot` (295 SemanticDB files, 294 documents). No file of the subject
  changes.
- **retrofit: not measured.** With the README's three build-configuration edits (and its Azul
  vendor line dropped: no Azul JDK here), `run.sh $JDK <clone> <out> compileJava compileTestJava
  --continue` fails configuring the root project: `Could not GET
  'https://dl.google.com/dl/android/maven2/com/android/tools/build/gradle/8.10.0/gradle-8.10.0.pom'.
  Received status code 403` (the Android Gradle plugin is on a host this environment refuses).
  No truth. Rule S binds none of retrofit's sites (its tracked Kotlin sources stop the tree), so
  nothing would ship ungraded there; rule W's 627 bound sites are no truth, cause `not-measured`.
- **Truth for one site (T3).** `TestJavaScipTruth` reads each import with the reader's own
  `javaImports`, takes the occurrences on the statement's lines, and picks the shortest name
  prefix scip-java reads as a top-level type (a `Name#` descriptor under package descriptors):
  the top-level type of a single-type or nested import, the owning type's top-level type of a
  static import. Truth is the document holding that symbol's definition occurrence when it is a
  tracked file of the clean clone, else `not-a-tree-file` (no definition document, or a
  generated one). A symbol defined in two documents is `ambiguous`; no document or no occurrence
  is no truth (T5).

| Subject | Truth rows | sha256 | Tree file | Not a tree file | No truth |
|---|---:|---|---:|---:|---:|
| guava | 6,522 | `cb2996c2b0858447ad5effed78fd15a30eb0f392c885cc5a5053dbb680137cbe` | 2,526 | 3,996 | 0 |
| gson | 2,678 | `45cdf8238895c857547633f088638f30c524e51431ae42ed92976aa665a98f37` | 1,082 | 1,596 | 0 |

Indexes (not committed): guava 28,998,308 bytes, sha256 `aaa508d0…518ee3c`; gson 19,030,237
bytes, sha256 `74820539…c6fef34`.

Commands: `FATHOM_LX15_CORPUS=<clean clones> FATHOM_LX65_SCIP=<indexes>
FATHOM_LX65_TRUTH=<truth dir> go test ./pkg/lang/deps -run TestJavaScipTruth -v`, then
`FATHOM_LX15_CORPUS=<clean clones> FATHOM_LX65_TRUTH=<truth dir> go test ./pkg/lang/deps -run
TestJavaScipGrade -v`.

## 3. The two variants

**Rule S** (the exact core): the reader's `resolveImport` with the importer's and the declarer's
root conditions removed and the two exact cuts added. Step 1 graded a test-only copy; step 2
(section 6) made it the reader, and `TestJavaScipGrade` now grades the reader's own file edges
with the same bound, agree, disagree, class T and no-truth numbers. Its self count reads 0 for
rule S, because it counts a self site only where the bound file equals the importer and the
reader states no self edge; the rule S self column in section 4 (guava 18) comes from step 1's
test-only copy at `eb5d54f9`. It binds nothing when any of these holds:

| Check | Source | Stops |
|---|---|---|
| Tree read limit (200,000 entries, 256 MiB of Java) | `java_tree.go` `build` | every import |
| Tree gap: an unlistable directory, an unreadable file, any symlink, a malformed Unicode escape, a parse gap before or without a package line, or a tracked `.kt`, `.kts`, `.groovy`, `.gvy`, `.gy`, `.gsh`, `.scala`, `.sc`, `.aj`, `.clj` or `.cljc` source (`.gvy`, `.gy`, `.gsh`, `.sc` and `.cljc` added in round 2) | `java_tree.go` `build` | every import |
| The importing file holds `\u` (JLS 3.3) | `java.go` `readJavaDependencies` | its imports |
| The importing file is not UTF-8 or does not parse to a query result | `java.go` `readJavaDependencies` | its imports |
| A segment is not an admitted identifier | `resolveImport` | that import |
| A prefix of the name is a package with a file whose parse failed | `resolveImport` | that import |
| Two prefixes are declared types, or two files declare the one type | `resolveImport` | that import |
| No tracked Java file declares a prefix | `resolveImport` | that import |
| Cut 1: the declarer's nearest build file is a Maven module whose roots D3 reads, and the declarer is outside them | new | that import |
| Cut 2: any prefix of the name is in the checked-in JDK package inventory | new | that import |

A package wildcard binds nothing (its name is a package); a type-member wildcard and a static
import bind the type's file and keep the unknown they carry today (E7, L3). The tree index skips
`module-info.java` and never follows a link.

**Rule W** (LX-15 round 2, `uniqueDeclaration` in `java_unique_test.go`): no tree gap, escape,
identifier, gap-package or JDK check; no type-member wildcard. Graded and reported, not shipped.

## 4. The grade

| Subject | Variant | Sites | Bound (non-self) | Self | Agree | Disagree | Class T | No truth | scip-java names a tree file, rule does not bind |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| guava | S | 6,522 | 1,766 | 18 | 1,766 | 0 | 0 | 0 | 742 |
| guava | W | 6,522 | 2,508 | 18 | 2,508 | 0 | 0 | 0 | 0 |
| retrofit | S | 2,952 | 0 | 0 | 0 | 0 | 0 | 0 | not measured |
| retrofit | W | 2,952 | 627 | 0 | 0 | 0 | 0 | 627 (`not-measured`) | not measured |
| gson | S | 2,678 | 1,035 | 0 | 1,032 | 0 | 3 | 0 | 50 |
| gson | W | 2,678 | 1,085 | 0 | 1,082 | 0 | 3 | 0 | 0 |
| Pooled | S | 12,152 | 2,801 | 18 | 2,798 | 0 | 3 | 0 | 792 |
| Pooled | W | 12,152 | 4,220 | 18 | 3,590 | 0 | 3 | 627 | 0 |

Why rule S does not bind where rule W does (pooled, 1,419 sites): guava's gap package
`com.google.common.base` 701 (R3: five files the pinned grammar does not parse), an importer
holding `\u` 103 (guava 41, gson 50, retrofit 12), retrofit's tree gap 615. Neither cut removed a
site rule W binds on these subjects.

**Gates for rule S.**

| Gate | Bar | Reading | Verdict |
|---|---|---|---|
| G1 soundness | 0 disagreements; at least 1,000 graded, two subjects at least 300 each, no-truth at most 10% of a subject's bound | 0 disagreements; 2,798 graded (guava 1,766, gson 1,032), no truth 0 on both | PASS |
| Class T cap | at most 1% of pooled bound | 3 of 2,801 (0.11%) | PASS |
| G2 gain | at least 20% of 12,152 sites | 2,801 (23.05%) | PASS |

Retrofit does not count toward the minimums (rule S binds nothing there, R2) and its
disagreements, had rule S bound any, would count against G1: there are none to count.

**Disagreements, W1 to W4.** None in either variant, so no site is classed W1 (a declarer the
build does not compile), W2 (another JVM language or a generated source declaring the type), W3
(an unparsed declarer) or W4 (a module boundary). On these subjects the risks stay unobserved,
not disproven, and the reader does state edges W1 and W4 can make wrong. In a Gradle
multi-project with only Java sources, where `app` does not depend on `lib` and takes
`org.lib.Thing` from a jar, rule S states the edge from `app`'s file to `lib`'s declarer (W4). A
declarer under the test resources or examples of a Maven module whose roots D3 does not read
(for instance one next to its own `<packaging>pom</packaging>` POM) binds too (W1). W1 outside
rooted modules and W4 in Gradle, Bazel and sbt trees were not tested: retrofit, the one Gradle
subject, was not measured, and cut 1 never fired on the pool. Where the importer is rooted and
the declarer lies in no admitted root, the edge carries an `unsupported-construct` unknown at
the import line and the file stays incomplete (round 2, section 6 B1).

**Class T (ruled before the reading).** gson's build file `gson/pom.xml` names both directories of
the `templating-maven-plugin` execution `filtering-java-templates`:
`<sourceDirectory>${project.basedir}/src/main/java-templates</sourceDirectory>` and
`<outputDirectory>${project.build.directory}/generated-sources/java-templates</outputDirectory>`
(the grading test asserts both strings in the clean clone). scip-java's definition document is
the generated copy `gson/target/generated-sources/java-templates/com/google/gson/internal/GsonBuildConfig.java`;
the rule binds the tracked template. The three sites, in both variants:

- `gson/src/main/java/com/google/gson/Gson.java:24` imports the type `GsonBuildConfig`
- `gson/src/main/java/com/google/gson/internal/reflect/ReflectionHelper.java:20` imports the type `GsonBuildConfig`
- `gson/src/test/java/com/google/gson/integration/OSGiManifestIT.java:23` imports the type `GsonBuildConfig`

Such an edge names the file a change must touch (the template); the compiler reads its
generated copy (R4).

**No truth among rule S's bound sites.** None: every bound site on guava and gson has a truth
row with a tree file or `not-a-tree-file`, and rule S binds nothing on retrofit.

**The 18-site guava difference (T3).** `docs/bench/readings/lang/java.json` records scip-java
naming a guava file for 2,508 import sites while rule W bound 2,526 against JavaParser. The 18 are
self sites, an import of a member type or constant declared in the importing file; the SCIP
import truth (`internal/langbench/scip.go`) leaves a reference to its own document out. Rule W
binds 2,508 non-self sites here and all 2,508 agree. The 18, each bound to its own file in both
variants:

- `src/com/google/common/graph/Graphs.java:24` `…Graphs.TransitiveClosureSelfLoopStrategy.ADD_SELF_LOOPS_ALWAYS` (static)
- `src/com/google/common/util/concurrent/AggregateFuture.java:19`, `:20` `…AggregateFuture.ReleaseResourcesReason.ALL_INPUT_FUTURES_PROCESSED`, `OUTPUT_FUTURE_DONE` (static)
- `src/com/google/common/util/concurrent/ClosingFuture.java:27` to `:32` `…ClosingFuture.Status.CLOSED`, `CLOSING`, `OPEN`, `SUBSUMED`, `WILL_CLOSE`, `WILL_CREATE_VALUE_AND_CLOSER` (static)
- `src/com/google/common/util/concurrent/ClosingFuture.java:49`, `:50` `…ClosingFuture.Combiner.AsyncCombiningCallable`, `CombiningCallable` (single-type)
- `src/com/google/common/util/concurrent/ExecutionSequencer.java:19` to `:21` `…ExecutionSequencer.RunningState.NOT_RUN`, `STARTED`, `WILL_NOT_RUN` (static)
- `src/com/google/common/util/concurrent/SequentialExecutor.java:18` to `:21` `…SequentialExecutor.WorkerRunningState.IDLE`, `QUEUED`, `QUEUING`, `RUNNING` (static)

## 5. Not measured

- retrofit under scip-java (section 2): every retrofit number above is the rules' own count.
- The holdout (apache/commons-io, FasterXML/jackson-core): owed, not fetched.
- Rule W's 627 retrofit bindings are ungraded; rule W is not shipped.
- W1 outside rooted modules, and W4 in Gradle, Bazel and sbt trees (section 4): no subject
  exercised them, and cut 1 never fired on the pool.

## 6. Step 2: the change (B1 to B7)

Every gate in section 4 passed, so the binding ships.

- **B1.** `resolveImport` (`pkg/lang/deps/java.go`) no longer asks whether the importing or the
  declaring file is in an admitted root, and adds the two cuts (`javaRuntimePrefix`,
  `outsideReadRoots` in `java_tree.go`). A bound import is a file edge with the existing shape
  (`Resolution: file`); no reason, code or resolution value was added. In a file no admitted
  root holds, D3's file-level unknown stays, and an import that binds nothing keeps D3's
  unknown edge (`unsupported-construct`, decidable by config file or toolchain) exactly as
  before, with one exception: a self site (the declarer is the importing file) binds, states
  no edge, and so loses D3's unknown edge too. A bound static or wildcard import keeps the
  E7/L3 unknown a rooted file states, a self one included. Round 2: where the importing file
  is rooted and the declarer lies in no admitted root, the edge stays and an
  `unsupported-construct` unknown (decidable by config file and toolchain) at the import line
  keeps the file incomplete, as main read it; an unrooted importer gets nothing more, so the
  pool's edges, unknowns and both gates do not move.
- **B1b.** `TestJavaRoots` now expects a binding in every case (the declarer is inside its
  module's read roots, or its module's roots are not read) and completeness exactly where D3
  admits the file. The "declared outside roots" case of `TestJavaUnknowns` still binds nothing,
  now by the first cut; its expectation is unchanged and its comment cites issue 403. No other
  existing test changed.
- **B2.** `pkg/lang/deps/java_unique_decl_test.go`, written first and failing before B1: a
  unique declarer, a nested import and a static single-member import bind (the static one keeps
  its unknown); two declarers and a package wildcard bind nothing; one fixture per stopper (an
  importer holding `\u`, a tracked Kotlin source, a symlink, a parse gap in the declarer's
  package, a parse gap with no package line, an identifier outside the admitted subset, two
  declared prefixes, a declarer outside its Maven module's read roots, a JDK prefix), each with
  a control that binds; a declarer inside read roots binds; a type declared in the importing
  file states no self edge, as the reader already did for a rooted file. Round 2 adds
  `TestJavaUniqueDeclarationRootedImporterOutsideRoots` (a rooted importer binding to a
  declarer in a `vendor/` directory with no build file, or under `src/test/resources` next to a
  `pom`-packaging POM, keeps the edge and reads incomplete; a declarer inside the module's
  roots still reads complete) and `TestJavaUniqueDeclarationOtherJVMSuffixesStop` (one case
  each for a tracked `.cljc`, `.gvy`, `.gy`, `.gsh` and `.sc` source).
- **B3.** `TestJavaDevelopmentDeterminism`: the reader's JSON over the three subjects is
  byte-identical on two runs and from a second checkout path (guava 2,637,952 bytes, sha256
  `3e34005e…792d257f`; retrofit 1,489,145, `b42e0eae…aabbbca8a`; gson 1,074,767,
  `888d9353…ff45a082`).
- **B4.** Trust is unchanged: Java stays an implemented, unmeasured dialect. Without
  `TrustUnmeasured("java")` a caller gets the same file edges, plus an `unmeasured-reader`
  unknown on every Java file, and no file reads complete. With it, the file is `Trusted` and
  reads complete only when it carries no unknown, which no file of the three subjects does
  (D3 reads every module unknown).
- **B5.** `TestJavaDevelopmentPool` after the change, beside step 1's rule S bound sites minus
  self sites:

| Subject | Files | File edges (reader) | Rule S bound, non-self (step 1) | Unknown edges | Complete | `unsupported-construct` before | after | `parse-error` |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| guava | 611 | 1,766 | 1,766 | 4,738 | 0 | 7,706 | 6,474 | 5 |
| retrofit | 306 | 0 | 0 | 2,952 | 0 | 3,838 | 3,838 | 0 |
| gson | 264 | 1,035 | 1,035 | 1,643 | 0 | 3,177 | 2,151 | 0 |
| Total | 1,181 | 2,801 | 2,801 | 9,333 | 0 | 14,721 | 12,463 | 5 |

  Equal on every subject. Guava's 18 self sites carry no edge: 1,766 file edges plus 4,738
  unknown edges is 6,504 of its 6,522 sites. The `unsupported-construct` count falls by 2,258,
  and guava's 18 self sites make the arithmetic: every bound site, self or not, loses D3's
  unknown, and every bound static or wildcard site, self or not, gains the E7/L3 unknown. Two
  single-type self imports (`ClosingFuture.java:49`, `:50`) lose D3's unknown edge and get
  nothing in its place; the 16 static self imports swap it for the E7 unknown. Guava: 1,784
  bound (1,766 plus 18 self) minus 552 static or wildcard (536 plus 16 self) is 1,232, and
  7,706 minus 1,232 is 6,474. Gson: 1,035 minus 9 is 1,026, and 3,177 minus 1,026 is 2,151.
  The reader merges only identical unknowns, and distinct imports never are.
- **Round 2, item 5.** The five added suffixes (`.cljc`, `.gvy`, `.gy`, `.gsh`, `.sc`) cost the
  pool no bound site: no subject tracks a file with one of them at its pin (`git ls-files`
  over the three clean clones prints none), and `TestJavaDevelopmentPool` reads the counts in
  the table above unchanged after round 2.
- **B6.** The Java `deps` cell of the capability matrix is regenerated through its generator
  (`pkg/lang/capabilities_gen.go`) from `lx-1-evidence.json`: the state stays `unmeasured`
  (no complete file, retrofit not measured, holdout owed); the reason, scope and evidence now
  cite this reading and `TestJavaUniqueDeclarationBinds`.
- **B7.** No stored index output changes: no package under `internal/` imports
  `pkg/lang/deps` (`grep -rln '"github.com/geoffmilleraz/fathom/pkg/lang/deps"' internal/`
  prints nothing), so no extraction epoch moves.

**LX-R35** (`docs/design/library-use-cases.md`, Java dependency resolution by unique
declaration): its trigger, a comparison with a build-aware tool on at least 1,000 imports, is
met by this reading (2,798 graded against scip-java, 0 disagreements).
