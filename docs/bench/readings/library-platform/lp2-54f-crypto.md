# LP2-54f: cryptography calls in Go and Python against go/types and scip-python

Measured 2026-12-24. The bar was met.

## Bar

Set by the plan row. Against `go/types` for Go and scip-python with CPython `ast` for Python, at least 100 native sites per language from at least three pinned subjects each, at least 10 with a key size or an algorithm argument: precision 1.000, recall 0.95, zero printed values outside the closed list and the key sizes.

## Method

The programs are in `calibration/oracles/lang-library/lp2-54f/`. `oracle.go` takes each use that `go/types` resolves to a callee of the table. It loads every module of a subject with its test packages, and only files it loaded are judged. `oracle.py` takes each name that scip-python gives a standard library symbol of `hashlib`, `hmac` or `ssl` that the table names, and CPython `ast` gives the span and the argument. `grade.py` matches a site when the path, row and byte span are equal. A matched site counts only when its class, algorithm and key size are equal too. Subjects are pinned in `subjects.json`, fetched into a temporary folder and not sampled. go1.27.4, scip-python 0.6.8, node 26.12.0 and CPython 3.13.17 on darwin/arm64.

```sh
CGO_ENABLED=0 go run ./calibration/oracles/lang-library/lp2-54f/oracle.go SUBJECT_DIR FILES > NATIVE.json
scip-python index --cwd SUBJECT_DIR --project-name NAME --project-version 1 --output INDEX.scip
python3 -I calibration/oracles/lang-library/lp2-54f/oracle.py SUBJECT_DIR INDEX.scip > NATIVE.json
fathom-lang callkeys -table crypto -root SUBJECT_DIR > ENGINE.json
python3 -I calibration/oracles/lang-library/lp2-54f/grade.py go|py ENGINE.json NATIVE.json [FILES]
```

## Result

| Subject | Language | Native | Engine | Exact | With an argument |
|---|---|---|---|---|---|
| rclone | Go | 134 | 134 | 134 | 6 |
| certificates | Go | 216 | 216 | 216 | 30 |
| caddy | Go | 40 | 40 | 40 | 0 |
| django | Python | 50 | 50 | 50 | 4 |
| twisted | Python | 96 | 96 | 96 | 9 |
| paramiko | Python | 33 | 33 | 33 | 2 |

| Language | Native | Precision | Recall | Printed outside the list |
|---|---|---|---|---|
| Go | 390 | 1.000 | 1.000 | 0 |
| Python | 179 | 1.000 | 1.000 | 0 |

Go had 36 sites with a key size argument: 35 written and 1 computed. Python had 15 sites with an algorithm argument, and all 15 are computed.

rclone's engine report has 4 sites in files the type checker did not load, and so does certificates'. They are not judged.

`salt` was the first third Python subject. scip-python did not finish indexing it within the time limit, so it was dropped before any grade and `paramiko` replaced it.

## Not proven

- No subject passes a literal algorithm name to Python. That path is proven only on the fixtures in `pkg/lang/view/testdata/crypto`, where scip-python and `ast` agree, and on the unit cases.
- No subject holds a withheld or unresolved site.
- The native record uses the same callee list as the engine. It cannot show a callee the table should name and does not.
- Methods on a value, such as `PrivateKey.Sign`, and `crypto.Hash.New` are not looked for.
- `golang.org/x/crypto`, `crypto/tls`, `crypto/x509`, `crypto/hpke` and the Python `cryptography` package are not covered. `packages` in the output lists what is.
- A module reached through `getattr` or passed on as a value gives no site.
- Files the engine did not read are in `skipped`: one rclone file over the byte limit and one django file with a syntax error.
