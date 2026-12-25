# LP2-170: order names in closure

`fathom-lang closure -kinds order` against actionlint v1.7.12 and Docker Compose v5.8.1
`config --format json --no-interpolate`. The script is
`calibration/oracles/lang-library/lp2-170/oracle.py`.

Subjects: every `.github/workflows` file and every Compose file (`compose*` and `docker-compose*`)
of five projects. Each project was read as a copy holding its tracked `.yml`, `.yaml` and `.env`
files only, since no other file holds an order edge.

| Repository | Commit | Kind | Files | Read complete | Edges equal to arcs | Native edges with no arc | Arcs with no native edge |
|---|---|---|---:|---:|---:|---:|---:|
| astral-sh/ruff | c43b2afd786a | workflow | 30 | 27 | 124 | 23 | 0 |
| astral-sh/uv | 26bb5c78b06c | workflow | 59 | 53 | 125 | 19 | 0 |
| python/cpython | a2f5d8aa74ff | workflow | 23 | 22 | 37 | 0 | 0 |
| getsentry/self-hosted | 54937926b17a | workflow | 7 | 7 | 1 | 0 | 0 |
| getsentry/self-hosted | 54937926b17a | Compose | 2 | 1 | 13 | 201 | 0 |
| docker/awesome-compose | 2fee7d3e736c | workflow | 1 | 1 | 0 | 0 | 0 |
| docker/awesome-compose | 2fee7d3e736c | Compose | 39 | 39 | 26 | 0 | 0 |

Bar: at least 200 native edges equal to the arcs. Met with 326.

No file that reads complete lacks a native edge or has an extra arc. All 243 native edges with no
arc are in files that read incomplete:

- self-hosted's `docker-compose.yml` writes `depends_on` through merge keys. It stops as
  `merged-configuration`. Its 201 edges are not read.
- ruff and uv have 42 edges in workflows that stop as `no-target`.

Two more workflows, one of uv and one of cpython, read incomplete because they could not be read.

Bar: 70 seeded dangling names each read incomplete. Met with 70 of 70. Each holder is a declared symbol with an
`order-unresolved` stop on the rewritten line. The native tool reported each of the 70. Fixed rule: of the equal edges in
repository, path and name order, every k-th of each kind, half Compose where there are enough (26
Compose edges from awesome-compose and 13 from self-hosted gave 35). One name is rewritten on the
arc's line, and the forward closure of the holder is asked.

Not measured: names merged by a `-f` flag from another folder or from a file that shares no service, and the dependencies Compose adds from `links`,
`volumes_from` and `service:` modes, which the closure reads as a stop and not as an arc. In a
reverse walk, a holder that already depends on the seed adds no stop, since it is in the answer.
