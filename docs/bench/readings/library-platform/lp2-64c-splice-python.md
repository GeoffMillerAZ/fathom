# FAIL: LP2-64c, splice Python files against recorded merges

LP2-64c verdict: FAIL

1 of 120 merged files differs from the committed file, and the bar allows none. The verb ships as experimental.

The other parts of the bar are met: 5 projects, 618 files, 418 git conflicts and 18 of those conflicts merged.
Every merged file compiles under Python 3.13.17.

## Method

`calibration/oracles/lang-library/lp2-64c/record.py` walks the merges of the pinned heads in `pins.json`, newest first.
It keeps Python files that both sides changed from one merge base, at most 8 per merge.
`git merge-file` sorts them. A project gives at most 40 clean files and 100 conflicts, from at most 3000 merges.
Vendored files are left out, and so is a file with a version that Python cannot compile. psf/black gave no file.
`cases.json` lists each merge and path. `record.py` adds the blob ids, and the test pins the digest of the result.

`oracle.py` compares the merged file with the committed one by `ast` dump and by the comments `tokenize` lists.
It compares per function, per class header, per class member and per run of other statements.
Only the order of functions and classes is ignored: each run of other statements keeps its place among them.
It compiles each merged file and never imports one.

Replay with `record.py WORK_DIR replay` under Python 3.13. Then run `TestSpliceEqualsRecordedPythonMerges`
with `FATHOM_LP2_64C_ORACLE` set to WORK_DIR. The test fails, because the bar is not met.
Without the variable one hand written merge runs.

## Projects

| Project | git clean | git conflict |
|---|---|---|
| pallets/flask | 40 | 96 |
| celery/celery | 40 | 100 |
| scrapy/scrapy | 40 | 100 |
| django/django | 40 | 22 |
| pypa/pip | 40 | 100 |

## Readings

Two earlier readings used a weaker oracle and a narrower `bound-twice`, so their numbers are replaced.
The oracle sorted the runs of other statements with the functions and classes, so a statement moved across one passed.
`bound-twice` did not read chained, tuple, loop, `with` or walrus targets, or a `def` under `if` or `try`.
A review found both. The reading below has both repairs.

One rule came from the first reading. Ours renamed a method and theirs removed it, and the renamed copy was kept.
It is now refused as `removed-and-changed`, with a test.
Without the rule the current code merges 121 files, 19 of them git conflicts, and 2 differ.
So this list is not a holdout for that rule.

## The file that differs

| Project | Merge | File | Cause | What people committed |
|---|---|---|---|---|
| pypa/pip | 956b2522bd93 | tests/functional/test_install_pylock_reqs.py | an edit neither side made | a new test of theirs with the parameter that ours added to other tests |

## Results

| | git clean | git conflict |
|---|---|---|
| Files | 200 | 418 |
| Merged | 102 | 18 |
| Refused `changed-twice` | 22 | 164 |
| Refused `gap-changed` | 28 | 142 |
| Refused `bound-twice` | 46 | 63 |
| Refused `removed-and-changed` | 0 | 17 |
| Refused `added-twice` | 0 | 10 |
| Refused `order-changed` | 0 | 3 |
| Refused `signature-changed` | 2 | 1 |

`bound-twice` refuses 46 of the 200 files that git merges cleanly. It is the rule of the plan row.

## Files git merges and splice refuses

| Project | Merge | File | Reason |
|---|---|---|---|
| pallets/flask | 6a2f545bfd8e | tests/conftest.py | gap-changed |
| pallets/flask | 3a9d54f3da1d | src/flask/helpers.py | bound-twice |
| pallets/flask | daca74d93a0e | src/flask/app.py | changed-twice |
| pallets/flask | 5880befcd224 | src/flask/sansio/app.py | bound-twice |
| pallets/flask | 330123258e8c | src/flask/sansio/app.py | bound-twice |
| pallets/flask | e9741288637e | src/flask/sansio/app.py | bound-twice |
| pallets/flask | 22c48a738b5f | src/flask/app.py | changed-twice |
| pallets/flask | 22c48a738b5f | src/flask/helpers.py | bound-twice |
| pallets/flask | 4e6384da325f | src/flask/helpers.py | bound-twice |
| pallets/flask | 4e6384da325f | src/flask/sansio/app.py | bound-twice |
| pallets/flask | 4f42c642036e | src/flask/sessions.py | bound-twice |
| pallets/flask | 4df377cfbfc1 | src/flask/helpers.py | changed-twice |
| pallets/flask | 97c830190ff8 | src/flask/sessions.py | bound-twice |
| pallets/flask | 604de4b1dc07 | src/flask/app.py | bound-twice |
| pallets/flask | a18ae3d75271 | src/flask/blueprints.py | bound-twice |
| pallets/flask | 910179f9b099 | src/flask/app.py | bound-twice |
| pallets/flask | 7464e17c5e61 | src/flask/app.py | bound-twice |
| pallets/flask | 066a35dd322f | src/flask/app.py | bound-twice |
| pallets/flask | 48fe96588c53 | src/flask/json/__init__.py | gap-changed |
| pallets/flask | 1626aff602e3 | tests/test_cli.py | signature-changed |
| pallets/flask | 7a2d5fb6df1f | src/flask/app.py | bound-twice |
| pallets/flask | fb89745408cc | src/flask/scaffold.py | bound-twice |
| pallets/flask | 9e2e1de2fcf1 | src/flask/ctx.py | bound-twice |
| pallets/flask | 9e2e1de2fcf1 | src/flask/typing.py | gap-changed |
| pallets/flask | e37e87140e29 | tests/test_basic.py | gap-changed |
| pallets/flask | 0fb5c2f034fc | src/flask/ctx.py | bound-twice |
| pallets/flask | 6b0c8cdac1fb | src/flask/cli.py | changed-twice |
| pallets/flask | f4a2c35691e6 | src/flask/scaffold.py | bound-twice |
| pallets/flask | 4240ace59710 | src/flask/__init__.py | gap-changed |
| pallets/flask | 15a49e72977d | src/flask/helpers.py | bound-twice |
| celery/celery | eeb236ab4cd9 | celery/__init__.py | gap-changed |
| celery/celery | eeb236ab4cd9 | celery/beat.py | bound-twice |
| celery/celery | b94ba29f292b | celery/__init__.py | gap-changed |
| celery/celery | b94ba29f292b | celery/worker/consumer/consumer.py | gap-changed |
| celery/celery | 3af6a635cf90 | celery/result.py | bound-twice |
| celery/celery | 3872f500c398 | celery/app/base.py | bound-twice |
| celery/celery | 3872f500c398 | celery/app/defaults.py | bound-twice |
| celery/celery | 3872f500c398 | celery/app/task.py | bound-twice |
| celery/celery | 3872f500c398 | celery/apps/worker.py | bound-twice |
| celery/celery | c18f7d0933d8 | celery/worker/control.py | changed-twice |
| celery/celery | 149053a84e34 | celery/app/base.py | bound-twice |
| celery/celery | 2a7e7c6805ad | celery/app/base.py | bound-twice |
| celery/celery | de2941195d42 | celery/worker/request.py | bound-twice |
| celery/celery | 604469b785bc | setup.py | gap-changed |
| celery/celery | 5b38776a9fd5 | celery/app/base.py | bound-twice |
| celery/celery | 84061be26181 | celery/schedules.py | bound-twice |
| celery/celery | 3aa804edd819 | celery/app/base.py | bound-twice |
| celery/celery | 282b2b14f4a1 | celery/app/amqp.py | bound-twice |
| celery/celery | 282b2b14f4a1 | celery/canvas.py | changed-twice |
| celery/celery | abca403c9486 | celery/app/task.py | bound-twice |
| celery/celery | 3478039ee7ac | celery/app/task.py | bound-twice |
| celery/celery | 49d356d61a67 | celery/app/task.py | bound-twice |
| celery/celery | a9dce3269076 | celery/backends/mongodb.py | changed-twice |
| celery/celery | 648d8ee7486d | celery/backends/__init__.py | gap-changed |
| celery/celery | a0c5e81165ef | celery/result.py | bound-twice |
| scrapy/scrapy | 55c61646da76 | scrapy/settings/default_settings.py | bound-twice |
| scrapy/scrapy | 4cb0144b3971 | docs/conf.py | gap-changed |
| scrapy/scrapy | 4cb0144b3971 | scrapy/downloadermiddlewares/httpcompression.py | changed-twice |
| scrapy/scrapy | 7842180b2f65 | tests/test_feedexport.py | changed-twice |
| scrapy/scrapy | 0390176ecdca | scrapy/utils/test.py | gap-changed |
| scrapy/scrapy | 0390176ecdca | tests/test_core_downloader.py | changed-twice |
| scrapy/scrapy | 845b1ffd4468 | setup.py | gap-changed |
| scrapy/scrapy | 1268b2330419 | scrapy/http/response/__init__.py | bound-twice |
| scrapy/scrapy | b950ed77b6d7 | scrapy/downloadermiddlewares/redirect.py | changed-twice |
| scrapy/scrapy | 85d7458651ab | setup.py | gap-changed |
| scrapy/scrapy | d97d32c48edd | scrapy/downloadermiddlewares/httpcompression.py | gap-changed |
| scrapy/scrapy | b6587575a1d2 | scrapy/downloadermiddlewares/redirect.py | changed-twice |
| scrapy/scrapy | b6587575a1d2 | scrapy/http/response/__init__.py | bound-twice |
| scrapy/scrapy | 6bd45bb6d92e | scrapy/crawler.py | changed-twice |
| scrapy/scrapy | 6bd45bb6d92e | scrapy/downloadermiddlewares/redirect.py | changed-twice |
| scrapy/scrapy | 6bd45bb6d92e | scrapy/utils/iterators.py | bound-twice |
| django/django | 1ed9b9e2e2b6 | django/db/migrations/graph.py | changed-twice |
| django/django | 4e32e4734847 | django/db/backends/schema.py | changed-twice |
| django/django | cdf6eba18166 | tests/migrations/test_operations.py | signature-changed |
| django/django | 3c547a423f53 | django/db/migrations/autodetector.py | changed-twice |
| django/django | 3c547a423f53 | tests/migrations/test_autodetector.py | gap-changed |
| django/django | cb2c3ce15443 | django/utils/translation/trans_real.py | bound-twice |
| django/django | cb2c3ce15443 | django/views/static.py | gap-changed |
| django/django | 4f151da1e5e9 | tests/admin_widgets/tests.py | gap-changed |
| django/django | ee48f4af99a8 | django/template/base.py | bound-twice |
| django/django | ee48f4af99a8 | django/utils/autoreload.py | bound-twice |
| django/django | 5569b0b92f05 | django/conf/global_settings.py | gap-changed |
| django/django | 5569b0b92f05 | django/core/management/commands/loaddata.py | bound-twice |
| django/django | 5569b0b92f05 | django/db/backends/__init__.py | gap-changed |
| django/django | b6a957f0ba8a | django/conf/global_settings.py | gap-changed |
| django/django | b6a957f0ba8a | django/db/models/base.py | changed-twice |
| pypa/pip | 1e5775735c79 | tests/unit/test_wheel.py | gap-changed |
| pypa/pip | 54258341cd49 | src/pip/_internal/configuration.py | changed-twice |
| pypa/pip | c116a5dac593 | src/pip/_internal/index/package_finder.py | bound-twice |
| pypa/pip | c116a5dac593 | src/pip/_internal/req/req_install.py | gap-changed |
| pypa/pip | c116a5dac593 | src/pip/_internal/resolution/resolvelib/factory.py | changed-twice |
| pypa/pip | c116a5dac593 | tests/unit/test_req.py | gap-changed |
| pypa/pip | ec43c48b2f2d | src/pip/_internal/cli/req_command.py | gap-changed |
| pypa/pip | 0faa7ccfda8f | src/pip/_internal/req/constructors.py | gap-changed |
| pypa/pip | 92c0cce89e91 | src/pip/_internal/cli/req_command.py | gap-changed |
| pypa/pip | f03bf4d28495 | src/pip/_internal/configuration.py | changed-twice |
| pypa/pip | 41ce840487b4 | src/pip/_internal/commands/configuration.py | gap-changed |
| pypa/pip | 96f3c97989c0 | src/pip/_internal/configuration.py | changed-twice |

## Maintained

This doc covers: `pkg/lang/change` (`change.SpliceFile`) on Python files.
