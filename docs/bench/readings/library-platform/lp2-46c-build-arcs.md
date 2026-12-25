# LP2-46c: BAR MET, 112 of 112 producers equal the native join

Second reading, on 2026-12-24. The build arc kinds are experimental. The first reading, on 2026-12-23, missed at 106 of
108.

## Method

The corpus is the 22 LP2-46b subjects at their pinned commits. Two are new since the first reading: `chatwoot/chatwoot`
and `baserow/baserow`. The native inputs of each consumed Compose build come from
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
| Consumed builds in the record | 123 |
| Builds with a native input set | 112 |
| Builds with no native set: Dockerfile not in the tree | 7 |
| Builds with no native set: remote context | 4 |
| Producers whose inputs equal the native set | 112 |
| Inputs outside the native set | 0 |

The 2 producers that differed in the first reading are now equal. Two changes to the LP2-46a reader did that. It applies
ignore-file classes of letters, digits, `_`, `.` and `-`. Its context visit cap is 65536.

`chatwoot/chatwoot` has no consumed build, so it grades no producer. `baserow/baserow` adds 4 producers that the first
reading did not have, and all 4 are equal.

## Limits

- One consumer file, `ts-deployment.yml` of microcosmx__workspace_microservices, is not graded for extra answers. The
  LP2-46b native Kubernetes reader did not finish it.
- Native gaps such as `source-unavailable` mean BuildKit lists no file for that source.
- `additional_contexts` of a Compose build is not read. A `COPY --from` of such a name reads as an external image.
- `extends` is not resolved. A service that uses it gets an `inherited-build` stop. Without a written context it gets no
  build arcs.
- A seed that no dialect claims, such as a data file, is answered but reads not-read and exits 1, as under `-kinds links`.
- Without `-trust-unmeasured dockerfile` a build can carry `unmeasured-reader`, so a reverse answer is often incomplete.
