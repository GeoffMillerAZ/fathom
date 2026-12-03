MISS: K5 reads 0 of 12,152 development import sites decided (floor 0.20 per subject), because D3 reads every module unknown on all three subjects (36 of 36 build files); K1 to K4 inconclusive or ungraded; development pool only, holdout reading owed.

LX-15 Java dependency reader. The count before build cleared the gate (plain forms decide 74.5% of
sites, lowest subject 46.9%), so the exact core is built (`pkg/lang/deps/java.go`, `java_tree.go`).
The rule that then decides is D3: no pinned module declares its roots in the closed form the reader
admits, so no import binds. The rule is not switched (ruling D3).

## 1. Count before build (C1)

Source: the existing JavaParser dump (`calibration/oracles/javaparser`, 3.28.2, tier B) run on JDK
21.0.13.1 over each pinned subject's scope (`calibration/oracles/deps-java/pins.json`), and the
checked-in JDK inventory (`pkg/lang/deps/internal/javaruntime/packages.txt`: the 177 packages
`java.se` and its transitive requirements export without qualification). No reader code. Script:
`calibration/oracles/deps-java/census.py`. The dump reproduces the recorded priors exactly (guava
6,522 imports with 2,526 to a file, retrofit 2,952 with 627).

A site is decided by E2 (single-type or nested import with a JavaParser `to_path`), E3 (static
single-member import with a `to_path`) or E5 (a name whose package is exactly on the inventory).
E4 (no tracked `.java` file in scope declares any prefix of the name) is reported beside the floor
(ruling D5), and voided on a subject with tracked Kotlin, Groovy or Scala source.

| Subject (pin) | Files | Sites | E2 | E3 | E5 | Decided | Share | E2+E3 only | E4 beside |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| guava `c5b5a383` (scope `guava`) | 611 | 6,522 | 1,427 | 1,099 | 3,039 | 5,565 | 0.853 | 0.387 | 957 |
| retrofit `3ab0f1a2` | 306 | 2,952 | 610 | 17 | 758 | 1,385 | 0.469 | 0.212 | 0 (1,567 voided) |
| gson `fcd41690` | 264 | 2,678 | 1,061 | 24 | 1,018 | 2,103 | 0.785 | 0.405 | 575 |
| Total | 1,181 | 12,152 | 3,098 | 1,140 | 4,815 | 9,053 | 0.745 | 0.349 | 1,532 |

No subject writes a package wildcard of a tree package or a static wildcard import, so no site
falls to E6(a) or E7. Every remaining site is E4-shaped (a name no scope file declares).

**Gate.** Every development subject clears 0.20, with E5 and without it. Decision: build the exact
core.

## 2. Absence blockers (C4)

| Subject | Tracked `.kt`/`.kts` | `.groovy` | `.scala` | `.java` parse failures (JavaParser) | Tracked `.jar` |
|---|---:|---:|---:|---:|---:|
| guava (scope) | 0 | 0 | 0 | 0 | 0 |
| retrofit | 16 (8 `retrofit-converters/kotlinx-serialization`, 2 each `retrofit-mock/src`, `retrofit-response-type-keeper/src`, `retrofit/kotlin-test`, 1 each `retrofit/src`, `samples/src`) | 0 | 0 | 0 | 1 |
| gson | 0 | 0 | 0 | 0 | 0 |

Retrofit's Kotlin sources void every E4 claim there.

## 3. Roots per module (C5)

Grep over the pinned build files (not reader code). D3 admits a module only when its roots are
literals or the default and every build file on its parent chain is tracked, carries no profile,
and uses core plugins only.

| Subject | Modules | Declared literal root | Default root only | Parent-inherited | Plugin or script customized | Unread |
|---|---:|---:|---:|---:|---:|---:|
| guava (scope `guava`) | 1 | 0 | 0 | 1 (parent `../pom.xml` outside the scope) | 1 (`build-helper-maven-plugin`, `animal-sniffer`, `maven-bundle-plugin`) | 0 |
| retrofit | 28 Gradle scripts | 0 | 0 | 0 | 28 (Gradle build scripts) | 0 |
| gson | 7 | 1 (`${project.basedir}/src/main/java-templates`, a property) | 0 | 7 | 7 (the parent's `animal-sniffer`, `japicmp`, `spotless`) | 0 |

More than half of the modules (all of them) read unknown under D3 on every development subject.
The rule is not switched.

## 4. The reader on the development pool

`FATHOM_LX15_CORPUS=<checkouts> go test ./pkg/lang/deps -run TestJavaDevelopmentPool -v` reads every
pinned file with `TrustUnmeasured("java")`. Import detection agrees with JavaParser site for site
(6,522, 2,952 and 2,678 import declarations).

| Subject | Files | Import sites | File edges | Unknown edges | Complete files | `unsupported-construct` | `parse-error` |
|---|---:|---:|---:|---:|---:|---:|---:|
| guava | 611 | 6,522 | 0 | 6,522 | 0 | 7,613 | 5 |
| retrofit | 306 | 2,952 | 0 | 2,952 | 0 | 3,451 | 0 |
| gson | 264 | 2,678 | 0 | 2,678 | 0 | 3,091 | 0 |
| Total | 1,181 | 12,152 | 0 | 12,152 | 0 | 14,155 | 5 |

Every file is outside an admitted root (section 3), so each carries one file-level
`unsupported-construct` and each of its import sites is an unknown edge with `unsupported-construct`;
the remainder are stoppers (same-package tokens, undeclared qualified-name heads). The five guava
`parse-error` unknowns are files where the pinned tree-sitter Java grammar reports an ERROR or
MISSING node that JavaParser parses. No other existing code occurs on the pool: `unresolved-alias`
and `external-unpinned` are reachable only from a rooted file.

The JDK classification (E5) is computed from the pinned inventory, but the wire contract admits
`runtime` targets for Go only (`result.go`, `schema/dependency-edges/schema.cue`), so a JDK import
is an unknown `unsupported-construct` (decidable by toolchain) in this lane.

## 5. Bars

| Bar | Minimum | Reading | Verdict |
|---|---|---|---|
| K1 bindings (E2, E3), zero wrong against scip-java | 1,000 bound sites | 0 bound sites | inconclusive (no claim to grade; scip-java not run) |
| K2 externals (E4), zero wrong | 300 external sites | 0 external claims | inconclusive |
| K3 runtime (E5), zero unconfirmed | 200 runtime sites | 0 runtime claims (not expressible for Java) | inconclusive |
| K4 stoppers, recall 1.0 | 300 boundary files | every one of 1,181 files carries an unknown; the stopper rules themselves are ungraded without scip-java | ungraded |
| K5 site floor, E2+E3+E5 decide at least 0.20 per subject | 3 subjects | 0.000 on guava, retrofit and gson | **MISS** |
| K6, K7 | later bundles | not built | n/a |

Fixture evidence (`go test -race ./pkg/lang/deps -run TestJava`): exact single, nested and static
bindings; ambiguous keys (`unresolved-alias`); declarations outside admitted roots; absence proof
voided by Kotlin source or a parse failure; tree-package and JDK wildcards; static and type-member
wildcards (edge plus unknown); same-package and inline qualified-name stoppers, including a local of
another scope; POM chains (tracked parent, mismatched or untracked parent, profile, non-core plugin,
compiler root parameters, property roots); symlinks skipped. The admitted identifier grammar is a
subset of the pinned JDK's (`FATHOM_JAVA_RUNTIME_CONTROL=1 go test ./pkg/lang/deps -run
TestJavaIdentifierSubsetOfNative`, 1,373 of 4,000 sampled names admitted, all native identifiers);
the inventory matches the pinned JDK (`FATHOM_JAVA_RUNTIME_CONTROL=1 go test
./pkg/lang/deps/internal/javaruntime`).

## 6. What would decide the rest

- Roots (D3): a reading of inherited plugin configuration that proves a non-core plugin adds no
  compile source root, a parent outside the read scope, and a Gradle model. Each is a build-tool
  question; the native `maven` and `gradle` oracles are its truth.
- Runtime targets for Java on the wire, so E5 can state what the inventory already proves.
