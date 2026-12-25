# LP2-166 in-file name links

Grader: `calibration/oracles/lang-library/lp2-166/oracle.py`. Native tools: actionlint 1.7.7 and Docker Compose 2.39.4.

## Corpus

| Project | Commit |
|---|---|
| astral-sh/uv | 26bb5c78b06c26b55bf29f766eeb5ab703ad0f1d |
| astral-sh/ruff | c43b2afd786a3169a2dae50238f41932bfa81474 |
| docker/awesome-compose | 2fee7d3e736cd8a6576bdbc8ac8b85508b5f5959 |

Every workflow and every file named `compose*` or `docker-compose*` was read. Nothing was sampled. Each declared name the native tool reports as used was renamed once.

## Result

| Measure | Bar | Read |
|---|---|---|
| Native references | 300 | 1233 (1140 actionlint, 93 Compose) |
| Seeded renames | 200 | 374 (305 workflow, 69 Compose) |
| Renames not all reading missing | 0 | 0 |
| Missing links on unchanged trees | 0 | 0 |

## Limits of the comparison

- actionlint places a bad `needs` entry at its job. Those compare by job and name, not by line.
- actionlint misplaces errors inside folded or multi-line expressions. 70 references compare by count and name only. Each extra row of ours must sit on a line that writes the old name.
- Compose stops at its first error. Its references come from `config --format json` on the unchanged file, and a rename compares the services that lose the name.
- actionlint reads no action manifest, so composite actions are proven by hand-written tests only.
- `jobs.J` in reusable workflow outputs is not joined.
