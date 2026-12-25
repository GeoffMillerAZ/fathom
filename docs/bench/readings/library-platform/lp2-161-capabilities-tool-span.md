LP2-161 verdict: PASS

# LP2-161: span and docspan cells of the tool dialects and Rego

Read on 2026-12-24. Test: `TestCapabilitiesToolSpanCells`. No new corpus was fetched. The cells rest on
committed readings.

| Cell | State | Reading | Count |
|---|---|---|---|
| GitHub Actions span | proven | `docs/bench/readings/library-platform/lp2-87-yaml-ends.md` | 4,476 of 4,476 symbols |
| Compose span | proven | `docs/bench/readings/library-platform/lp2-87-yaml-ends.md` | 489 of 489 symbols |
| Rego span | proven | `docs/bench/readings/lang/rego.json` | 2,290 of 2,290 ranges |

The docspan cell reads not-applicable for Dockerfile, Compose, Kubernetes, Kustomize, GitHub Actions,
GitLab CI, CloudFormation and Ansible. No native tool binds a documentation comment to an entry there.

Helm docspan stays unmeasured, by the ruling of 2026-12-24, because helm-docs binds a comment to a values
key. This differs from the row text, which lists Helm. Terraform, Taskfile, just and protobuf keep their
earlier docspan cells.

The parity gate accepts not-applicable only for docspan, only for the eight dialects above and only with
that reason. `TestParityDocspanWithoutBinder` shows that other facts still fail.

Not proven: span for Kubernetes, Helm and the other YAML dialects stays unmeasured. Rego range agreement is
not definition recall. Rego byte fingerprints have no grade of their own.
