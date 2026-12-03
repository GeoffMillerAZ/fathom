MISS: K5 reads 0 of 12,152 development import sites decided (floor 0.20 per subject), because D3 reads every module unknown on all three subjects (36 of 36 build files); K1 to K4 inconclusive or ungraded; round 2 (section 7): the unique-declaration rule, measured and not shipped, agrees with JavaParser on 4,238 of 4,238 bound sites (tier B proxy, scip-java not run); development pool only, holdout reading owed.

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
| gson | 7 | 0 (one root is written `${project.basedir}/src/main/java-templates`: a property reference, not a literal) | 0 | 7 | 7 (the parent's `animal-sniffer`, `japicmp`, `spotless`) | 0 |

All modules read unknown under D3 on every development subject.
The rule is not switched.

## 4. The reader on the development pool

`FATHOM_LX15_CORPUS=<checkouts> go test ./pkg/lang/deps -run TestJavaDevelopmentPool -v` reads every
pinned file with `TrustUnmeasured("java")`. Import detection agrees with JavaParser in totals
(6,522, 2,952 and 2,678 import declarations); site-by-site agreement of detection was not checked.
Round 1 counts; round 2's counts are in section 7.

| Subject | Files | Import sites | File edges | Unknown edges | Complete files | `unsupported-construct` | `parse-error` |
|---|---:|---:|---:|---:|---:|---:|---:|
| guava | 611 | 6,522 | 0 | 6,522 | 0 | 7,613 | 5 |
| retrofit | 306 | 2,952 | 0 | 2,952 | 0 | 3,451 | 0 |
| gson | 264 | 2,678 | 0 | 2,678 | 0 | 3,091 | 0 |
| Total | 1,181 | 12,152 | 0 | 12,152 | 0 | 14,155 | 5 |

Every file is outside an admitted root (section 3), so each carries one file-level
`unsupported-construct` and each of its import sites is an unknown edge with `unsupported-construct`;
the remainder are stoppers (same-package tokens, undeclared qualified-name heads, and from
round 4b a type or field selected through an imported type or a qualified class creation:
section 10). The five guava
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
| K2 externals (E4), zero wrong | 300 external sites | 0 external claims (round 2 retires the claim: section 7) | inconclusive |
| K3 runtime (E5), zero unconfirmed | 200 runtime sites | 0 runtime claims (not expressible for Java) | inconclusive |
| K4 stoppers, recall 1.0 | 300 boundary files | every one of 1,181 files carries an unknown; the stopper rules themselves are ungraded without scip-java | ungraded |
| K5 site floor, E2+E3+E5 decide at least 0.20 per subject | 3 subjects | 0.000 on guava, retrofit and gson | **MISS** |
| K6, K7 | later bundles | not built | n/a |

Fixture evidence (`go test -race ./pkg/lang/deps -run TestJava`): exact single, nested and static
bindings; ambiguous keys (`unresolved-alias`); declarations outside admitted roots; absence proof
voided by Kotlin source or a parse failure; tree-package and JDK wildcards; static and type-member
wildcards (edge plus unknown); same-package and inline qualified-name stoppers, including a local of
another scope; POM chains (tracked parent, mismatched or untracked parent, profile, non-core plugin,
compiler root parameters, property roots); symlinks never followed (round 3: a symlink stops the tree, section 8); member selection through an
imported type and qualified creations (round 4b, section 10). The admitted identifier grammar is a
subset of the pinned JDK's (`FATHOM_JAVA_RUNTIME_CONTROL=1 go test ./pkg/lang/deps -run
TestJavaIdentifierSubsetOfNative`, 1,373 of 4,000 sampled names admitted, all native identifiers);
the inventory matches the pinned JDK (`FATHOM_JAVA_RUNTIME_CONTROL=1 go test
./pkg/lang/deps/internal/javaruntime`).

## 6. What would decide the rest

- Roots (D3): a reading of inherited plugin configuration that proves a non-core plugin adds no
  compile source root, a parent outside the read scope, and a Gradle model. Each is a build-tool
  question; the native `maven` and `gradle` oracles are its truth.
- Runtime targets for Java on the wire, so E5 can state what the inventory already proves.

## 7. Round 2 addendum (2026-12-02)

Added after an independent review of round 1. The root rule (D3) is unchanged, so K5 still reads
0 of 12,152 and the first line stands.

**Soundness (part A).** Each with a failing fixture first (`go test -race ./pkg/lang/deps -run
TestJava`):

| Item | Change | Test |
|---|---|---|
| A variable hid a type-position head | A head in a type position (`scoped_type_identifier`, `scoped_identifier`) is cleared only by a type; a variable clears an expression head only (JLS 6.5.4.1) | `TestJavaVariableDoesNotHideTypeHead` |
| Unicode escapes | Any `\u` makes the file unknown and binds none of its imports; the index decodes escapes as the compiler does (JLS 3.3), with an unpaired surrogate or escaped control character read as U+FFFD | `TestJavaUnicodeEscapeFileUnknown`, `TestJavaUnescape`, `TestJavaIndexGaps` |
| Index gaps | A parse gap stops every file of its package and every import into it; a parse gap before or without a package line, an unreadable file, a malformed escape or an unlistable directory stops the whole tree | `TestJavaIndexGaps`, `TestJavaUnreadableDirectoryStopsTree` |
| Compiler file selection | `excludes`, `testExcludes`, `includes`, `testIncludes` in the compiler plugin make the module unknown | `TestJavaRoots` |

**One false label (part B).** An import no tracked Java file declares reads `missing-config`
(decidable by config file, lockfile or toolchain), never `external-unpinned`: generators and other
JVM languages supply types from tree sources. A tracked `.kt`, `.kts`, `.groovy`, `.scala`, `.aj`
or `.clj` file stops the whole tree, since Java code can use its types by simple name. No
`runtime` edge is added (`TestJavaTreeAbsentIsNotExternal`, `TestJavaIndexGaps`).

The pool after round 2 (`TestJavaDevelopmentPool`):

| Subject | Files | Unknown edges | Complete | `unsupported-construct` | `parse-error` | `missing-config` | `external-unpinned` |
|---|---:|---:|---:|---:|---:|---:|---:|
| guava | 611 | 6,522 | 0 | 7,672 | 5 | 0 | 0 |
| retrofit | 306 | 2,952 | 0 | 3,759 | 0 | 0 | 0 |
| gson | 264 | 2,678 | 0 | 3,107 | 0 | 0 | 0 |
| Total | 1,181 | 12,152 | 0 | 14,538 | 5 | 0 | 0 |

Every file is still unrooted, so `missing-config` is reachable only from a rooted file (fixtures).

**Candidate rule, measured, not shipped (part C).** "Unique declaration": an import binds to a
tree file when exactly one tracked Java file anywhere in the tree declares its fully qualified
top-level type (the type part: a static single-member import drops the member; a package
wildcard never binds). `FATHOM_LX15_CORPUS=<checkouts> FATHOM_LX15_DUMPS=<dumps> go test
./pkg/lang/deps -run TestJavaUniqueDeclarationBench -v`, graded against the JavaParser 3.28.2
`to_path` dump re-run on JDK 21.0.13.1 (core jar sha256 as pinned). scip-java was not run in this
session, so the tier A grade is owed.

| Subject | Sites | Bound | Agree | Disagree | No truth | JavaParser binds, rule does not | Precision (n) |
|---|---:|---:|---:|---:|---:|---:|---:|
| guava | 6,522 | 2,526 | 2,526 | 0 | 0 | 0 | 1.0000 (2,526) |
| retrofit | 2,952 | 627 | 627 | 0 | 0 | 0 | 1.0000 (627) |
| gson | 2,678 | 1,085 | 1,085 | 0 | 0 | 0 | 1.0000 (1,085) |
| Pooled | 12,152 | 4,238 | 4,238 | 0 | 0 | 0 | 1.0000 (4,238) |

The minimum of 1,000 graded sites is met. The grade is a proxy: JavaParser derives its roots from
package lines and resolves by declaration, so it is not independent of the rule, and neither
sees a build's roots, generated sources or classpath shadowing.

Upper bound, labelled as such: if every site the rule binds were certain and the root rule
admitted every file, 47 of 1,181 files would read complete (guava 20, retrofit 0, gson 27); with
every JDK import also read as runtime, 114 (62, 0, 52). The rest are blocked by stoppers (826
files: same-package tokens, undeclared heads, escapes, parse errors), other imports (893) and index gaps (358:
retrofit's Kotlin sources stop its whole tree; five guava files of `com.google.common.base` the
pinned tree-sitter grammar does not parse stop that package's 52 files).

## 8. Round 3 addendum (2026-12-02)

Added after an independent review of round 2. The root rule (D3) is unchanged, so K5 still reads
0 of 12,152 and the first line stands.

| Item | Change | Test |
|---|---|---|
| A symlink hid a declaration | The walk still never follows a link, but any symlink it meets (to a file or a directory, anywhere in the view) stops the whole tree, as an unlistable directory does: the compiler follows the link, so it may hold any declaration, including a same-package type that would otherwise read as no dependency. No narrowing by suffix or root | `TestJavaSymlinkHidesDeclaration` (a file symlink and a directory symlink under an admitted Maven root, each to a file outside the view root; a link-free control), `TestJavaSymlinkAndDialect` |

The development pool was not re-run in this round (the checkouts are not in this session). Every
file already read incomplete, so the complete count (0) cannot change; the per-code counts in
section 7 change only if a pinned subject tracks a symlink.

## 9. Round 4 addendum (2026-12-02)

Added after an independent review of round 3. Both items are cuts that stop a file, not new
bindings. The root rule (D3) is unchanged, so K5 still reads 0 of 12,152 and the first line stands.

| Item | Change | Test |
|---|---|---|
| Package annotations were skipped | Only the package name inside `package_declaration` is skipped. Its annotations go through the same-package token rule and the head rule, so `@Marker` (a same-package type) and `@ex.lib.Ann` (an undeclared head) stop `package-info.java` | `TestJavaPackageAnnotationsAreRead` (both inputs; an unannotated control reads complete) |
| Inherited member types arrived with no token | Cut until L3: a file is unknown `unsupported-construct` (decidable by toolchain) when any token in an `extends` or `implements` clause, or in the type of an anonymous class creation, equals the simple name of any single-type import (a superset of "an import bound to a tree file": an import that binds none already leaves the file unknown). A qualified anonymous creation (`outer.new T() {...}`) always stops, since it names a member of an expression's type. A static single-member import that binds a tree type adds the same unknown beside its edge, as E7 does for the static wildcard | `TestJavaInheritedMemberTypesStop` (class `extends`, `implements`, interface `extends`, anonymous body `new Base() { Inner i; }`, qualified anonymous body, `import static ex.lib.Base.Inner;`, and a control that extends a JDK type with a JDK anonymous body and reads complete); `TestJavaExactBindings` now expects the static single-member unknown |

The development pool was not re-run in this round (the checkouts are not in this session). Every
file already read incomplete, so the complete count (0) cannot change. The round 2 upper bound
(section 7: 47 files, 114 with JDK runtime) predates these cuts and can only fall; it was not
re-measured in this round. Section 10 re-measures it.

## 10. Round 4b addendum (2026-12-03), the narrowing commit

Added under ruling F50 after the fourth review. One cut, no new binding, no new code: every way a
type name can reach a declaration is now an edge or an unknown. A head that is a single-type import
stops the file at its line when it heads a qualified type (`Base.Inner`, also behind a generic
qualifier, `GSub<String>.Member`) or a field access (`Base.FIELD`), since the member may be
inherited from a file no token names. A method call on an imported type (`Util.helper()`) keeps its
pass. Any class creation whose source before its type is not exactly `new` (a qualified creation,
`s.new Member()`, with or without a body) stops the file. The root rule (D3) is unchanged, so K5
still reads 0 of 12,152 and the first line stands.

| Input | Test | Before | After |
|---|---|---|---|
| `import ex.lib.Base; class A { Base.Inner i; }`, `Inner` declared in `Root.java`, a supertype of `Base` | `TestJavaInheritedMemberTypesStop/member_through_imported_type` | complete, one edge to `Base.java` | `unsupported-construct` at line 3 |
| `import ex.lib.GSub; class A { GSub<String>.Member m; }`, `Member` declared in `GRoot.java` | `TestJavaInheritedMemberTypesStop/member_through_generic_qualifier` | complete, one edge to `GSub.java` | `unsupported-construct` at line 3 |
| `return s.new Member();` with `s` a `GSub<String>` | `TestJavaInheritedMemberTypesStop/qualified_creation` | complete, one edge to `GSub.java` | `unsupported-construct` at line 4 |

`TestJavaDeclaredVariablesAreNotPackages` (`Util.helper()` and variable heads) still reads complete.

The development pool, re-run on the pinned checkouts (`TestJavaDevelopmentPool`), before (the
round 4 head, measured now) and after this commit:

| Subject | Files | Unknown edges | Complete | `unsupported-construct` before | after | `parse-error` |
|---|---:|---:|---:|---:|---:|---:|
| guava | 611 | 6,522 | 0 | 7,697 | 7,706 | 5 |
| retrofit | 306 | 2,952 | 0 | 3,836 | 3,838 | 0 |
| gson | 264 | 2,678 | 0 | 3,158 | 3,177 | 0 |
| Total | 1,181 | 12,152 | 0 | 14,691 | 14,721 | 5 |

The candidate rule (section 7), re-run with JavaParser 3.28.2 dumps regenerated in this session
(core jar sha256 as pinned, JDK 21.0.13.1): bound and graded sites are unchanged, 4,238 of 4,238
agree (guava 2,526, retrofit 627, gson 1,085). The upper bound, labelled as such, after rounds 3, 4
and 4b: 41 of 1,181 files would read complete if every bound site were certain and the root rule
admitted every file (guava 20, retrofit 0, gson 21; round 2 read 47); with every JDK import also
read as runtime, 80 (51, 0, 29; round 2 read 114, the round 4 head 91). Blocked: stoppers 1,007
files (round 2 826, the round 4 head 979), other imports 893, index gaps 358.
