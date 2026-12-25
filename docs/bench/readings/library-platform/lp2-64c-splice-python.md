LP2-64c verdict: PASS

# LP2-64c, splice Python files against recorded merges

540 files from 6 pinned projects, 300 of them git conflicts. `splice` merges 160 files, 37 of them git conflicts.
No merged file holds a lost, doubled or foreign unit. Every merged file compiles under Python 3.13.17.
4 merged files differ from the committed file, each with an allowed cause. The verb stays experimental.

## The bar

Ruled 2026-12-24, as for LP2-64b. In place of no difference from the committed file, the merged files hold
zero lost changes, zero doubled changes and zero units that neither side holds.
Every differing file is listed with its cause, and only two causes may appear: a change in another file, or an edit people
made that neither side made.

| | Bar | Measured |
|---|---|---|
| Projects | at least 5 | 6 |
| Files | at least 200 | 540 |
| Files `git merge-file` leaves in conflict | at least 60 | 300 |
| Conflicts `splice` merges | at least 10 | 37 |
| Merged files that do not compile | 0 | 0 |
| Lost, doubled or foreign units | 0 | 0 |
| Differing files with another cause | 0 | 0 |

## Method

`calibration/oracles/lang-library/lp2-64c/record.py` walks the merges of the pinned heads in `pins.json`, newest first.
It keeps Python files that both sides changed from one merge base, at most 8 per merge.
`git merge-file` sorts them. A project gives at most 40 clean files and 100 conflicts, from at most 3000 merges.
Vendored files are left out, and so is a file with a version that Python cannot compile.
The whole corpus is the sample. No case was removed after the run.

`oracle.py` reads files with `ast` and `tokenize`, apart from the code of `splice`. It checks each merged file in two ways.

- Lost, doubled and foreign: base, ours, theirs and merged are read as units. A unit is a function, a class header,
  a method, one imported name, one assigned name, any other statement, or a comment outside the functions.
  The merged file must hold each unit as the side that changed it does, or else as the base does.
- Differing: the merged file is compared with the committed one by `ast` dump and comments, per function,
  class header, class member and run of other statements. Only the order of functions and classes is ignored.
  A differing file must be in `differences.json` with its cause. An unlisted or stale entry fails.

Replay with `python3.13 -I record.py WORK_DIR replay`. Then run `TestSpliceEqualsRecordedPythonMerges`
with `FATHOM_LP2_64C_ORACLE` set to WORK_DIR. Without the variable one hand written merge runs.
The last recording took 12 minutes and the test 3 minutes, with at most 3 processes.

## Projects

The seven projects were pinned before the run. pypa/virtualenv gave no file.

| Project | git clean | git conflict |
|---|---|---|
| mesonbuild/meson | 40 | 9 |
| getmoto/moto | 40 | 91 |
| astropy/astropy | 40 | 1 |
| spyder-ide/spyder | 40 | 100 |
| pallets/jinja | 40 | 83 |
| jupyter-server/jupyter_server | 40 | 16 |

## Differing files

All four are git conflicts.

| Project | Merge | File | Cause | What people committed |
|---|---|---|---|---|
| jupyter-server/jupyter_server | 8296f249046d | IPython/html/widgets/tests/test_interaction.py | other-file: IPython/html/widgets/widget_button.py | a line that uses the class name the other side gave there |
| getmoto/moto | 5804441d3812 | moto/iot/exceptions.py | extra-edit | a class one side added is left out |
| getmoto/moto | c20d3650211b | tests/test_awslambda/test_lambda.py | extra-edit | a line one side added is left out |
| getmoto/moto | 009a97db85b7 | moto/dynamodb2/exceptions.py | extra-edit | a `pass` one side added is left out |

## Refused

| Reason | git clean | git conflict |
|---|---|---|
| changed-twice | 26 | 96 |
| gap-changed | 27 | 112 |
| bound-twice | 62 | 37 |
| removed-and-changed | 1 | 14 |
| added-twice | 0 | 2 |
| order-changed | 0 | 2 |
| removed-and-used | 1 | 0 |

## Earlier runs

The first reading, on flask, celery, scrapy, django and pip, missed: 618 files, 418 git conflicts and 18 of them merged,
with 1 of 120 merged files differing from the committed one while the bar then allowed none.
It used the older bar and had no lost, doubled or foreign check.

This round took three lists of new projects. A list is no holdout after a repair that it caused.

- mypy, scikit-learn, twisted, salt, conda, wagtail and mitmproxy: 883 files, 603 conflicts, 35 merged.
  No lost, doubled or foreign unit. 5 files differed. One was a defect: `splice` sorted the added imports of one side
  and so changed that side's order. Each side now keeps its order, and two sides that order the same lines differently
  are refused.
- pydantic, prefect, superset, kombu, readthedocs, certbot and transformers: 675 files, 444 conflicts, 17 merged.
  No lost, doubled or foreign unit. 5 files differed. One came from `splice`: two sides added imports of one module
  at one place, and it put ours first. Lines of one module are now ordered by name.
- The third list is the reading above. `splice` and the checks did not change after its run.

## Limits

- People choose the order of two imports added at one place. `splice` picks one, and a later corpus can differ there
  by a cause the bar does not allow.
- The causes were assigned by hand from the diffs.
- The check for lost units does not look at order. The check for differences does.

## Maintained

This doc covers: `pkg/lang/change` (`change.SpliceFile`) on Python files.
