LP2-72b verdict: MISS

# LP2-72b: the second and last reading, after the repair

Read 2026-12-25 with the same oracles, commit rule, bar and subjects, on the product with the five causes below
repaired. Two projects were added and pinned before the run: grpc/grpc (Apache-2.0) and twilio/twilio-oai (MIT).
The change table gained the package rule only. 1540 cases, one at a time, all graded. Full report SHA-256:
c8d8d449429e163148a5fa86a2ee3775eb505d9631ecc926eaa14a9fff84d652.

## Result against the bar

| | protobuf | OpenAPI | Bar |
|---|---|---|---|
| native changes | 3513 | 3079 | 100, three projects |
| types | 766 | 655 | 15 |
| fields | 2599 | 2203 | 15 |
| required-ness | 52 (two projects) | 47 | 15 |
| operations | 93 | 174 | 15 |
| equal commits | 151 | 160 | 50 |
| delta change rows | 5848 | 308 | |
| rows that disagree | **2** | 0 | 0 |
| native changes absent with no unknown | 0 | 0 | 0 |
| unknown share | 0.012 (41) | **0.916** (2821) | at most 0.10 |
| equal commits with a row | 0 | 0 | 0 |

The delta does not pass. OpenAPI is far worse on the unknown share than in the first reading.

## Causes

1. **A file-wide marker hides most OpenAPI changes.** A side with `idl.unread` now makes the whole `idl` family of
   its file unknown, so nothing is reported as added to or removed from that side. Of 621 graded files, 530 have an
   `idl-unread` row on each side. An inline or composed schema anywhere in a document is enough. The marker names an
   entity, and the ruled repair does not use it.
2. **A type moved to an imported file reads as changed** (both wrong rows). temporalio/api 9ff74a709456
   `common/replication.proto`, `HistoryTaskV2Attributes.events` and `.newRunEvents`. `DataBlob` moves to
   `common/common.proto` and keeps its full name. One side resolves it in the file and the other cannot, and the
   delta calls a resolved name against an unresolved one a change.
3. **Large files are still not read.** No flag raises the per-file limit for one call, and none was added. The limit
   is 2 MiB (2097152 bytes). 56 `oversize` rows are OpenAPI and 2 are protobuf.

## Unknown rows

OpenAPI: 530 `idl-unread-old`, 530 `idl-unread-new`, 56 `oversize`, 422 `type-unread`. protobuf: 1943
`type-name-unresolved`, 11 `idl-unread-new`, 10 `idl-unread-old`, 2 `oversize`. The harness reads one file without
its imports, so every imported type is unresolved.

## Left out

Imports do not resolve: grpc/grpc-proto 18, apache/mesos 4, grpc/grpc 2, googleapis/googleapis 1. protoc refused:
grpc/grpc-proto 7, open-telemetry/opentelemetry-proto 1, temporalio/api 1. Not OpenAPI 3: ory/hydra 28,
ory/kratos 6. The YAML reader refused: twilio/twilio-oai 13. oasdiff refused: qdrant/qdrant 1.

---

# The first reading, before the repair

LP2-72b verdict: MISS

# LP2-72b: the fact delta on the IDL surface, against protoc and oasdiff

Read 2026-12-25 with protoc 29.3 and oasdiff v1.46.0. The harness, the commit rule and the change table are in
`calibration/oracles/lang-library/lp2-72b`. The rule and the table were fixed before the first run. The one later
harness edit reads the answer of a `treedelta` that exits 1 as incomplete. Full report SHA-256:
1e9495e9ae223ae648eb23f5865b64ebd04239a8f96175f98d594b0ac0a70c06.

## Result against the bar

| | protobuf | OpenAPI | Bar |
|---|---|---|---|
| native changes | 3268 | 2191 | 100, three projects |
| types | 710 | 415 | 15 |
| fields | 2423 | 1590 | 15 |
| required-ness | 52 (two projects) | 39 | 15 |
| operations | 83 | 147 | 15 |
| equal commits | 132 | 136 | 50 |
| delta change rows | 5482 | 3173 | |
| rows that disagree | **1** | **1** | 0 |
| native changes absent with no unknown | **63** | 0 | 0 |
| unknown share | 0.005 (17) | **0.169** (370) | at most 0.10 |
| equal commits with a row | **1** | **1** | 0 |

The counts are large enough. Both formats miss. 480 protobuf commits gave 761 graded files and 315 OpenAPI commits
gave 342.

## Causes

Findings against LP2-41 and LP2-72a. Nothing was repaired here.

1. **A package change is silent** (54 of the 63 absent). Facts name a type without its package, so a renamed package
   gives no row and no unknown, while every full name changes.
   temporalio/api 8ec9c34af48f `workflow.proto` (22), apache/mesos 6857d8ae7825 `.../network/cni/spec.proto` (32).
2. **A type name that now resolves elsewhere is silent** (9 of the 63). The written name stays and the type behind it
   is another one. apache/kudu 4666b49e960a `src/server/metadata.proto` (4), apache/mesos ddfab613acdb
   `include/mesos/mesos.proto` (1) and fbfe48af887b both `master.proto` (2), googleapis/googleapis e115ab1839cb
   `.../visionai/v1/platform.proto` (2).
3. **A spelling change reads as a type change** (protobuf wrong row). apache/kudu be36e33b9d05
   `src/consensus/log.proto`, `LogSegmentHeaderPB.initial_id`: the same type, written with a shorter name.
4. **An unread type reads as a changed type** (OpenAPI wrong row). openai/openai-openapi cdc1b6503556
   `RunStepDetailsToolCallsFileSearchObject.file_search` gained inline properties. It is `object` on both sides for
   oasdiff. The facts go from `object` to `unknown` and the delta calls that a change.
5. **`idl.unread` is compared as a fact** (both equal commits with a row). apache/kudu cef7b10239a1 adds an `extend`
   block and qdrant/qdrant cb7619e58fdf drops an unread marker. Both give a change row under `idl.unread`.
6. **Large files are not read** (OpenAPI unknown share). The default file limit gives `oversize`: 129 changes, which
   is all of github/rest-api-description, and 218 of openai/openai-openapi. The other 23 are `type-unread`. Without
   the oversize files the share would be 23 of 1844, or 0.012. That figure is not the result.

## Unknown rows

Counted per file read. protobuf: 2 `oversize`. OpenAPI: 56 `oversize`, and `idl.fieldtype.*` `type-unread` rows that
stand for 285 field types.

## Subjects

Pins are in `main.go`. Apache-2.0: grpc/grpc-proto, open-telemetry/opentelemetry-proto, googleapis/googleapis,
apache/mesos, apache/kudu, ory/kratos, ory/hydra, qdrant/qdrant, kubernetes/kubernetes. MIT: temporalio/api,
github/rest-api-description, openai/openai-openapi. No file of theirs is in this repository.

## Limits of the oracles

- Members of composed schemas and nested inline fields are not counted as native changes.
- `$ref` under `components.schemas` is rewritten before oasdiff reads it, as the README states.
- Extension fields, enum values, field numbers and rpc message types are outside the family.
- oasdiff pairs paths that differ only in a parameter name. No disagreement came from that in this sample.

## Left out

67 files. `not OpenAPI 3` means a side has no `openapi` key.

- apache/mesos, imports do not resolve, `src/master/registry.proto`: 2f725c0db435
- apache/mesos, imports do not resolve, `src/messages/messages.proto`: 7cef9760892d, bf310b1ec65f, f1070cbc676b
- googleapis/googleapis, imports do not resolve, `google/logging/v2/logging_config.proto`: 7710ead49522
- grpc/grpc-proto, imports do not resolve, `grpc/gcp/s2a/s2a.proto`: 62cf1cdcbe54
- grpc/grpc-proto, imports do not resolve, `grpc/instrumentation/v1alpha/monitoring.proto`: a4fb3e2d5ddd, fc5ac87d67aa
- grpc/grpc-proto, imports do not resolve, `grpc/service_config/service_config.proto`: 0307d8309a08, 154a1b24afac, 1ff7890719ce, 2768528c9c73, 2b62aeba3ac6, 41c75f27cee7, 42311feab70f, 4489ffe132a2, 70047d8648df, 813330824839, 96b7b9985e1f, a3cb718b6156, cf828d0e1155, ec99424f3b7d
- grpc/grpc-proto, imports do not resolve, `grpc/testing/report_qps_scenario_service.proto`: 6d08a4f0d381
- grpc/grpc-proto, protoc refused, `grpc/binlog/v1alpha/binarylog.proto`: 2af3375a90fc, 38138dd29439, 77aadeb468e5, 7de2f5c8abd9
- grpc/grpc-proto, protoc refused, `grpc/gcp/s2a/s2a.proto`: 43b6617ea5a7
- grpc/grpc-proto, protoc refused, `grpc/gcp/s2a/s2a_context.proto`: 62cf1cdcbe54, 720fb1a86e8c
- open-telemetry/opentelemetry-proto, protoc refused, `opentelemetry/proto/trace/v1/trace.proto`: 012679536838
- ory/hydra, not OpenAPI 3, `spec/api.json`: 10ce004628de, 159c788f581b, 1807e893fd3f, 2f01882f8ec3, 3340baa73ad4, 3e37546a878b, 41b2d856ee58, 4d58f1fa1061, 5795bc3e6508, 6191630b334b, 68055469716b, 6a18f62935bc, 7122bae5b238, 737685ec478c, 7ba4b4708fef, 7c7dc40050f0, b12e70c9a08a, b597c88e5ad7, b6c34e0e837b, ba9501c87515, bdbb775b56ab, bdc365d2e6f8, dc97559dcdce, e0ccaf3c5817, e3d9158aebb7, ec93526ede0a, f991a1799dbc, fcc0dd201559
- ory/kratos, not OpenAPI 3, `spec/api.json`: 162df3e5d76b, 20cf594d3fc4, 80e9eb817c38, 91f0531de468, d1c8cef6c92d, ea309797bf59
- qdrant/qdrant, oasdiff refused, `docs/redoc/master/openapi.json`: c4b862c4926d
- temporalio/api, protoc refused, `workflow_service.proto`: 8ec9c34af48f
