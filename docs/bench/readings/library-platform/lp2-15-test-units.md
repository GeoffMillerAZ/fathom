LP2-15 verdict: PASS

# LP2-15: test units

`fathom-lang roles` names the test unit of each Python and TypeScript test file. All 131 files it named a unit for are listed by the native runner of that unit. Precision is 1.000. Recall is 131 of 624 files, 0.210.

| Runner | Native files | Named | Correct | Precision | Recall |
| --- | --- | --- | --- | --- | --- |
| pytest | 139 | 93 | 93 | 1.000 | 0.669 |
| jest | 485 | 38 | 38 | 1.000 | 0.078 |

## Rules

A unit is the configuration that collects the file: `runner`, `dir` and `config`. The nearest directory with a configuration wins. No configuration is run. A file that may be a test and is not proven one has `test_unit_unknown`.

- pytest: the name matches the default `python_files`, the file is inside `testpaths`, and the text shows a test that the default names collect. Custom `python_files`, `python_classes` or `python_functions`, an `addopts` that selects or names a path, a `conftest.py` that touches collection and a duplicate import name read unknown.
- jest: a JSON configuration or one literal object. `testMatch` or `testRegex`, `roots` and the ignore patterns are followed. Computed values, `projects`, `runner` and presets other than ts-jest read unknown.

## Corpus

Chosen by hand before any native run, as public projects under MIT, BSD or Apache-2.0 that use pytest or jest. None is on the reserved list. After a code review the reader was made stricter on duplicate import names and on `addopts` paths. It was then run again on the same commits and named the same number of files in each project. The native listings were not run again.

| Project | Commit | Native files | Named and listed |
| --- | --- | --- | --- |
| pallets/flask | 49943b5a94413a530761350f04e896f76e8d620e | 27 | 26 |
| pallets/jinja | b09c8735acaa4c2672efd24a254c417c161c0ded | 22 | 22 |
| pallets/markupsafe | 4e111271b1494995708a9e878a10829b5e10c7ba | 5 | 5 |
| pallets/itsdangerous | 672971d66a2ef9f85151e53283113f33d642dabd | 5 | 3 |
| psf/requests | 76dfda3dbbe33933fa68700320ad889a3b97aa6a | 9 | 9 |
| python-attrs/attrs | bc28ba9b990378ae74de9243aba5adcad562f9f7 | 24 | 0 |
| marshmallow-code/marshmallow | 91094c2c2ce05ac4a1a3f8d4748843e6c928d3a4 | 12 | 12 |
| hynek/structlog | 3403c4e52671e1945ba2cd354f5b69589c17ef38 | 17 | 16 |
| pypa/packaging | 51b50e70b51e377dd3f3de6eb32abffb73918c67 | 18 | 0 |
| typestack/class-validator | 2e1a5c27dbd65b80e27fe96b49bd6e6641fa3603 | 15 | 15 |
| typestack/class-transformer | a2734a5d154c9b0beb9a10555a04416bc371de06 | 15 | 15 |
| jaredpalmer/formik | 91475adbf33579561e580eceea0c031f4ec2e992 | 10 | 8 |
| apollographql/apollo-client | 20ccba6ee6c26d27f8b55257bb3216690d3ce5d3 | 273 | 0 |
| nestjs/nest-cli | 1b29ff91c18752e03ab922086aa7f296b7748982 | 96 | 0 |
| graphql-compose/graphql-compose | 7c2caff68384a8df9cc644b066b349f852a37e6f | 55 | 0 |
| kulshekhar/ts-jest | 8f277f9832767ca7e6c5a57851844d04e9ab010d | 21 | 0 |

## Method

- pytest 9.2.0 on Python 3.13.16: `pytest --collect-only -q` from each unit directory. A listed file is one with at least one collected item. Every run exited 0.
- Dependencies were installed from wheels only. The projects were not built or installed. `src` and the root were put on `PYTHONPATH`, and the flask examples also got the flask sources.
- jest `--listTests` under Node 24.21.0 from the tree root and from each named unit directory, filtered to `.ts` and `.tsx`. Each project used the jest it installs (25.5.4 to 30.5.2), with install scripts off. nest-cli used a shared jest 29.7.0.
- The ts-jest configuration loads a file that its build writes. A placeholder file stood in for it, so that the native listing could run.

## Misses in recall

| Files | Runner | Reason the reader gives |
| --- | --- | --- |
| 370 | jest | no jest configuration found: none at or above the file under the names read |
| 55 | jest | `moduleFileExtensions` leaves out `.ts` or `.tsx` |
| 22 | jest | the configuration is computed or not read |
| 24 | pytest | `conftest.py` changes collection |
| 18 | pytest | `addopts` changes what is collected |
| 4 | pytest | no test that is certainly collected |

The first row is mostly apollo-client and nest-cli. jest finds their tests with no configuration under the names read, so naming jest defaults there would be a guess about the runner. The second row is graphql-compose. The reader asks for both `.ts` and `.tsx`, which is stricter than needed.

## Not proven

- 624 files from 16 projects is a small sample. The named jest files come from three configurations in two forms, a `jest.config.js` and a `package.json` key. The other forms rest on unit cases.
- The pytest side reads the file text. A module that fails to import where it runs, or a plugin installed outside the tree that filters collection, is not seen.
- Test files that neither side lists are not counted.
