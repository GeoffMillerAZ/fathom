LX-32b verdict: CEILING (14 candidates in 143 JSON files, alongside 527 YAML files)

Kubernetes resources have YAML-only scope under T25 and T29. The six
pinned LX-21 scopes supplied 143 tracked JSON files. A bounded standard
JSON decoder walked their first roots and found 14 with both exact
`apiVersion` and `kind` keys, 120 without the pair and nine that stopped
on syntax before the pair was read. The 14 candidates had string headers
and no List root, duplicate key, escaped root key or header value, or
trailing token. The nine CloudFormation goldens and 21 authored
JSON controls from the earlier wire comparison are outside this census.

The candidate count falls below both the 50-candidate floor and the
20-file native identity and span minimum, even if every candidate were
admitted. No JSON reader or new cohort ships. Native identity and span
agreement remain ungraded. The existing 527-file YAML population is
reported separately in the [Kubernetes reading](lx-21-kubernetes.md).

LX-R31 records the revisit trigger. A consumer supplies Kubernetes
manifests as JSON, or a previously independent pinned public cohort
supplies at least 50 such manifests. The checked JSON design note and
the r4 escaped slash, escaped key letter and competing root controls
remain the starting point.
