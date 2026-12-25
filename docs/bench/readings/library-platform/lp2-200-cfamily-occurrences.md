LP2-200 verdict: PASS

# Authored C and C++ identifier ranges

The oracle is the `raw_identifier` tokens of `clang -cc1 -dump-raw-tokens`
(Apple clang 21.0.0), with `-x c -std=c2x` for the C group and
`-x c++ -std=c++20` for the C++ group. It needs no include path.

One adjustment is made to the oracle. The raw lexer reads no directives, so it
cuts a header name such as `<a/b.h>` into words. Tokens inside the angle
brackets of an include line or of `__has_include` are dropped.

| Group | Project | Commit |
|---|---|---|
| C | openssl/openssl | 7c7d4fdd966d4b73fb65ca769f433797120854b3 |
| C | libuv/libuv | 44a28327d156ae18ef3787ff6abae544d40c810b |
| C | nginx/nginx | a6e4d98bcac55fce38eafd4d1541dd56be755a42 |
| C++ | abseil/abseil-cpp | c8713eceb8a95713b52c067c735ef4dd8cdba460 |
| C++ | google/googletest | 784e0bed096412f1ce2e623283478ad0019411a8 |
| C++ | protocolbuffers/protobuf | b79e03025205c47871f021088bc632c70af9512c |

Every `.c`, `.h`, `.cc`, `.cpp`, `.cxx` and `.hpp` file is read. A `.h` file is
judged as the language of its group.

| Measure | C | C++ | Bar |
|---|---:|---:|---:|
| Files | 2,985 | 2,429 | at least 1,000 |
| Files read | 2,984 | 2,428 | at least 0.95 |
| Files read with exactly the Clang ranges | 2,984 | 2,428 | all |
| Name ranges in those files | 2,440,273 | 2,192,718 | |

One file of each group is a `trigraph` skip. The comparison covers every name
range of a file at once, so it covers every distinct name in it. Comment and
string match counts have no native grade. The rules were fitted on these
projects. No held-out repository was graded.

## Reproduce

Check out each project at its pin under `c/` or `cpp/` of one folder outside
this repository, then run:

    FATHOM_LP2200_CORPUS=<folder> go test ./pkg/lang/view -run TestCFamilyOccurrencesAgreeWithClang -v
