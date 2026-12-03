# LX-15 Java dependency reader

Count first: the plain forms decide 74.5% of 12,152 import sites on the development pool (lowest subject 46.9%); gate passed, exact core built. Holdout reading owed.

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
