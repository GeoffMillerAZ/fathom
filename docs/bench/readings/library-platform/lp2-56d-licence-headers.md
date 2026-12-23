# LP2-56d: SPDX headers against `reuse`

Result: pass. No file differs.

## Method

- Oracle: `reuse` 6.3.0, `lint --json`, keeping only sources equal to the file itself. `REUSE.toml`, `.reuse/dep5` and `*.license` files were removed from each checkout first.
- Record: `calibration/oracles/lang-library/lp2-56d/reuse_oracle.py NAME=DIR...`. It holds written values, so it is not committed.
- Grade: `FATHOM_LP2_56D_CORPUS=<record> go test ./pkg/lang/view -run '^TestLicenceHeadersAgreeWithReuse$' -v`
- Compared per file: the set of canonical expressions, with every custom value as one member `custom`.
- Native text files are the checked-out files that `git grep -I` does not call binary.
- SPDX License List 3.29.0.

## Population

| Project | Commit | Native files | Text | Unknown | With header | Without |
|---|---|---|---|---|---|---|
| curl/curl (curl-8_17_0) | 400fffa90f30c7a2dc762fa33009d24851bd2016 | 4145 | 4145 | 0 | 2218 | 1927 |
| zephyrproject-rtos/zephyr (v4.3.0) | 3568e1b6d5cdd51a6b964a2a1d6d29200fea2056 | 53487 | 52029 | 0 | 40468 | 11665 |
| torvalds/linux (v6.18, sparse) | 7d0a66e4bb9081d75c82ec4957c50034cb0ea449 | 10816 | 10816 | 0 | 10206 | 610 |

Total: 52892 files with a header, 14202 without, 58 distinct expressions, 3573 compound uses.

The Linux checkout is `include`, `arch/arm64`, `drivers/gpio`, `drivers/net/ethernet/intel`, `tools/include` and the root files.

## Limits

- A native value is raw text when `reuse` cannot parse it. The grade trims it with the reader's own rule before comparing. 16 of 52902 native values hold a character outside the expression grammar. The trimming of comment closers and string delimiters is therefore not judged independently for those.
- The grade used the library with raised tree limits. The CLI keeps the default limits, so a large tree reads partly unknown there.
- The record was made on a case-insensitive filesystem, where a few Linux paths that differ only in case share one file.
- Files that `reuse` does not list are not compared.
- A UTF-16 file reads unknown as binary.
