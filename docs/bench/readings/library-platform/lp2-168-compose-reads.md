# LP2-168: Compose file reads against Docker Compose

Oracle: Docker Compose v5.8.1, `config --format json --no-env-resolution --no-consistency --profile '*'`.
Script: `calibration/oracles/lang-library/lp2-168/grade.py`. Read on 2026-12-25.

## Projects

Whole projects at these commits, with no sampling.

| Project | Commit |
|---|---|
| docker/awesome-compose | 2fee7d3e736cd8a6576bdbc8ac8b85508b5f5959 |
| deviantony/docker-elk | ef7a24a3c3edab4306f5f7b591e208dc8902476b |
| vimagick/dockerfiles | c1004a23c31bd7dcfbbc9f49c8321a8d25503bee |
| wazuh/wazuh-docker | 03cfd2de779e890be7fd2a2aef887c72901d24c8 |
| Haxxnet/Compose-Examples | 73a65a318a1cb02a3aa4bfc3ecc33006604192d7 |
| docker/compose | 051fa5e1c71ba3e3e97d99b890c2620ef40b4f0c |
| BretFisher/udemy-docker-mastery | 6a2f4e912634afeb174a0d4d8b68ccd7825a3529 |
| TheHive-Project/Docker-Templates | 718f93e53d015bf25b43eb68aef3edcc670b38e4 |

BretFisher/udemy-docker-mastery and TheHive-Project/Docker-Templates were not named anywhere in this repository before.

## Result

| Measure | Count |
|---|---|
| Compose files the oracle read | 912 |
| Compose files the oracle refused | 156 |
| Native references inside the tree | 832 |
| Native references linked | 332 |
| Native references missing | 2 |
| Native references unknown | 498 |
| Native references not listed | 0 |
| References outside the tree, each with its own unknown row | 473 of 473 |
| Unknown rows of one owner sharing a line | 0 |
| Linked or missing rows with the native target | 334 |
| Linked or missing rows with another target | 0 |
| Rows in files the oracle refused, not checked | 8 |
| Rows listed twice | 0 |
| False missing | 0 |
| Seeded renames that read missing | 50 of 50 |

The bar is met. The renames are a fixed sample (seed 168) of 54 linked required files.
A renamed bind source is not a case, because Compose creates it and the link reads unknown.

A native reference is one entry of the oracle's answer for one Compose file.
A source mounted twice is two references.
Each row serves one reference of a service or declaration, once in each Compose file the oracle reads.
A linked or missing row serves the reference with its target.
An unknown row has no target, so it is matched by name, count and reason, not by line.
An `outside-tree` row serves only a reference outside the tree.
A `target-not-in-tree` row serves only a path the checkout does not hold.
A service also takes the rows of the services it extends.
Unknown rows are mostly bind sources that the tree does not hold and interpolated paths.
References that resolve outside the tree are counted apart.

## Limits

- A file layered with `-f` from another folder is not detected.
- A long-syntax bind source with no leading dot is resolved too, because Compose reads it as a relative path.
- The links carry no operand byte ranges.
