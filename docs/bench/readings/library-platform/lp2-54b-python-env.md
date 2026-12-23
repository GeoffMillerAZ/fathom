# LP2-54b: Python environment reads against scip-python and CPython ast

LP2-54b verdict: PASS

## Bar

Set by the plan row. Against scip-python's symbols for the callee and CPython `ast` for the argument, over at least three pinned subjects with at least 100 native sites, 20 of them not literal: precision 1.000, recall 0.95, zero other sites classed literal. The counts are read as totals over the subjects.

## Method

`calibration/oracles/lang-library/lp2-54b/oracle.py` takes each name that scip-python gives the standard library's `os.getenv` or `os.environ` symbol. CPython `ast` then gives the form, the span and the argument. `grade.py` in the same folder matches a site when the path, row and byte span are equal. Subjects are pinned in `subjects.json`. They were fetched into a temporary folder. scip-python 0.6.6, node 26.12.0 and CPython 3.13.17 on darwin/arm64. The index ran with an environment that held no subject dependency, because both symbols are in the standard library.

```sh
scip-python index --cwd SUBJECT_DIR --project-name NAME --project-version 1 --output INDEX.scip
python3 -I calibration/oracles/lang-library/lp2-54b/oracle.py SUBJECT_DIR INDEX.scip > NATIVE.json
fathom-lang callkeys -table env -root SUBJECT_DIR > ENGINE.json
python3 -I calibration/oracles/lang-library/lp2-54b/grade.py ENGINE.json NATIVE.json
```

## Result

| Subject | Native | Not literal | Engine | Matched | False literal |
|---|---:|---:|---:|---:|---:|
| pypa/pip | 116 | 54 | 116 | 116 | 0 |
| celery/celery | 109 | 38 | 109 | 109 | 0 |
| huggingface/huggingface_hub | 85 | 10 | 85 | 85 | 0 |
| total | 310 | 102 | 310 | 310 | 0 |

Precision 1.000. Recall 1.000. No matched literal has a wrong key.

One native literal reads `unresolved` in pip. A star import of another module follows `import os`, so the file does not prove what `os` is. Celery also has one `unresolved` site.

## Not judged

- One pip file is not UTF-8 and was not read. huggingface_hub has one path that is not a regular file.
- A file that scip-python does not index has no native site.
- The subjects have no withheld site. The unit tests cover that class, aliases, rebinding and shadowed names. The totals do not show which of those forms occur.
- Reads through other functions, such as `os.environb` or a settings library, are not looked for. A name assigned from `os` or `os.environ` is not followed.
