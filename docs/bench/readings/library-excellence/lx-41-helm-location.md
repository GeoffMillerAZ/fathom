# Helm chart membership by location

LX-41 Helm location verdict: PASS

T18-R4 grades location under a regular `Chart.yaml` for charts accepted by
the pinned loader. A nested chart owns its files. A chart refused by Helm
still has a location unit and contributes nothing to the grade. The chart
directory is the key, with `.` for a chart at the repository root.

| Subject | Charts accepted | Nested charts | Member paths |
|---|---:|---:|---:|
| prometheus-community | 46 | 2 | 1253 |
| argoproj | 6 | 0 | 332 |
| open-telemetry | 8 | 2 | 909 |
| jenkinsci | 1 | 0 | 98 |
| vmware-tanzu | 1 | 0 | 46 |
| bitnami | 115 | 1 | 4052 |
| Total | 177 | 5 | 6690 |

| Measure | Agree | Total |
|---|---:|---:|
| Accepted directories whose complete member lists agree | 177 | 177 |

The baseline at `bc75f5405` emitted no chart units. Every reported
directory, ID and sorted member list now agrees. No regular files under
chart roots were skipped. Counting each path once includes files excluded
by `.helmignore`. Go and script membership are independent of this view.

## Replay

Use local repositories with the commit objects from the
[six LP2-165 pins](../../../../calibration/oracles/lang-library/lp2-165/subjects.json),
stored under their subject IDs. Set both environment variables to absolute
paths. The test projects regular blobs from each pinned Git tree into a
fresh directory, with no checkout filters, links or working tree edits.

```sh
cd calibration/oracles/helm
GOWORK=off GOPROXY=off FATHOM_LX41_HELM_SUBJECTS="$REPOS" FATHOM_LX41_CLI="$CLI" \
  go test -race -count=1 -v -run '^Test(LocationComparator|RollupLocations)$' .
```

The oracle uses Helm v4.3.0's `pkg/chart/loader.LoadDir` for acceptance
and the existing `ownChart` for the independent location rule. A separate
control changes the same chart's API version from v2 to v99. The version
dispatcher refuses v99 as unsupported. Calling only the v2 loader missed
that refusal. Both locations keep their two files. This control is outside
the table. The comparator rejects missing and duplicate charts and a
file swap between units.

## Limits

The CLI reads location from the listing. It makes no eligibility claim
and fetches no dependencies. At the walk limit, only the observed markers
are assigned. A skipped marker stops assignment to an ancestor. Every
chart and its reverse answer stay incomplete with `chart-loads-not-read`.
LX-31 still requires file-load and render evidence. The LX-24 link ceiling
and the LX-R28 trigger are unchanged.
