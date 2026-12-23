# LP2-46c: BAR MISSED, 106 of 108 producers equal the native join and the bar is all 108

Read on 2026-12-23. The build arc kinds are experimental.

## Method

The corpus is the 20 LP2-46b subjects at their pinned commits. The native inputs of each consumed Compose build come from
the LP2-46a BuildKit oracle (`calibration/oracles/lang-library/lp2-46c/record.py`, BuildKit v0.33.1). The native
consumers come from the LP2-46b record. The two are joined by brute force. The tool answers
`closure -reverse -kinds build-context,image-name` from each input file.

```
python3 -I calibration/oracles/lang-library/lp2-46c/record.py --oracle BIN --corpus DIR > record.json
FATHOM_LP246C_CORPUS=DIR go test ./pkg/depgraph/compose -run TestBuildArcsEqualJoinedNativeRecords -v
```

## Result

| Count | Value |
|---|---|
| Consumed builds in the record | 119 |
| Builds with a native input set | 108 |
| Builds with no native set: Dockerfile not in the tree | 7 |
| Builds with no native set: remote context | 4 |
| Producers whose inputs equal the native set | 106 |
| Producers the tool reports as unknown | 2 |

The corpus test passes on the 106. It pins the 2 rows below by name and stop code, and fails any other difference.
It also fails under the regression floor of 106 of 108. The floor is what was measured, not the bar. On
the 2 it also requires no input outside the native set. So a reverse answer there is incomplete, not wrong.

The row asks for equality on every producer. That needs a change to the reader in `pkg/lang/deps`, which this row does
not change, or the row owner's acceptance of these 2 exceptions. Neither has happened.

| Subject | Compose file | Service | Tool | Native | Cause in the LP2-46a reader |
|---|---|---|---|---|---|
| vitessio__vitess | examples/compose/docker-compose.yml | vitess-lite | 4 | 5211 | `read-limit`: more than 4096 context visits |
| manticore22__atlantiplex-hub | docker-compose.test.yml | flask-backend | 1 | 22 | `unsupported-construct`: line 8 of its ignore file, then `missing-config` for its sources |

## Limits

- One consumer file, `ts-deployment.yml` of microcosmx__workspace_microservices, is not graded for extra answers. The
  LP2-46b native Kubernetes reader did not finish it.
- Native gaps such as `source-unavailable` mean BuildKit lists no file for that source.
- `additional_contexts` of a Compose build is not read. A `COPY --from` of such a name reads as an external image.
- `extends` is not resolved. A service that uses it gets an `inherited-build` stop. Without a written context it gets no
  build arcs.
- A seed that no dialect claims, such as a data file, is answered but reads not-read and exits 1, as under `-kinds links`.
- Without `-trust-unmeasured dockerfile` a build can carry `unmeasured-reader`, so a reverse answer is often incomplete.
