DEP-M2 leaves 102 FastAPI files incomparable since `62c07131c`. The COV Python driver differs from its reviewed Pyright digest. LX-60 owns both repairs.

LX-59 verdict: CEILING

Written Python package roots unlock **0 of 1,198** pinned closures that currently have a
`missing-config` stopper. The census uses the existing Python reader's import/embed frontier
and the three public DEP-M2 pins. The full population has 1,314 files and 116 baseline-complete
closures. Directory conventions stay outside admission.

| Subject and pin | Selected files | Closures with a missing-config stopper | Written package roots | Newly complete closures |
|---|---:|---:|---|---:|
| FastAPI `864b569cf8453654fc3bc2c64108c0f644e2918c` | 1,175 | 1,065 | None | 0 |
| Flask `22d924701a6ae2e4cd01e9a15bbaf3946094af65` | 83 | 80 | None | 0 |
| attrs `c8bb9bfaa2843e7844b5bb13bed4370b51feec4f` | 56 | 53 | `src/attr`, `src/attrs` | 0 |
| Total | 1,314 | 1,198 | | 0 |

The manifest census uses the selected written inputs. FastAPI's `packages` entry contains
project-name metadata for the slim build. Flask supplies no literal root in its pinned
manifests. The attrs wheel manifest names both paths. Pinned CPython 3.13.17 `PathFinder`
confirms their initializers.

An optimistic pass drops every root-dependent gap and file edge. It yields at most three
candidate gains for `src/attr`, none for `src/attrs`, and four for the two together. Native
bindings preserve each target and its independent stopper.

| Witness | Preserved target | Remaining stopper |
|---|---|---|
| `src/attr/converters.py` | `src/attr/_compat.py` | `missing-config` for `sys` |
| `src/attr/filters.py` | `src/attr/_make.py` | `missing-config` for `abc` |
| `tests/dataclass_transform_example.py` | `src/attr/__init__.py` | `dynamic-import` |
| `tests/test_init_subclass.py` | `src/attr/__init__.py` | `dynamic-import` |

The native check uses resolution across the stated package paths and executes no subject
module or build backend. F30 closes this row as a census. The Python absence and dynamic
import counts belong to the separate tree-completeness ruling. The closure contract and
reader admission follow their existing definitions.
