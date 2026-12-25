# PASS: LP2-64b, splice Go files against recorded merges

358 files from 6 pinned projects, 182 of them git conflicts. `splice` merges 137 files, 15 of them git conflicts.
No merged file holds a lost, doubled or foreign unit. 2 merged files differ from the committed file, both for a change in another file.
The bar of 15 resolved conflicts is met with no file to spare. The verb stays experimental.

## The bar

Ruled 2026-12-24, after the first reading missed. In place of no difference from the committed file, the merged files hold
zero lost changes, zero doubled changes and zero units that neither side holds.
Every differing file is listed with its cause, and only two causes may appear: a change in another file, or an edit people
made that neither side made. The reading is on merges the first did not have.

| | Bar | Measured |
|---|---|---|
| Projects | at least 5 | 6 |
| Files | at least 200 | 358 |
| Files `git merge-file` leaves in conflict | at least 60 | 182 |
| Conflicts `splice` merges | at least 15 | 15 |
| Lost, doubled or foreign units | 0 | 0 |
| Differing files with another cause | 0 | 0 |

## Method

`calibration/oracles/lang-library/lp2-64b/record.py` walks the merges of the pinned heads in `pins.json`, newest first.
It keeps Go files that both sides changed from one merge base, at most 8 per merge.
`git merge-file` sorts them. A project gives at most 40 clean files and 100 conflicts, from at most 3000 merges.
Vendored files and files with the `Code generated` line are left out, because a tool wrote the merged file.
The six projects are new. None was in the list of the first reading.

| Project | Git clean | Git conflict |
|---|---|---|
| hashicorp/consul | 40 | 47 |
| caddyserver/caddy | 10 | 10 |
| syncthing/syncthing | 40 | 22 |
| grafana/loki | 6 | 1 |
| cli/cli | 40 | 100 |
| minio/minio | 40 | 2 |

The test checks each merged file in two ways.

- Lost, doubled and foreign: it reads base, ours, theirs and merged with `go/scanner` as named units, apart from the code of `splice`.
  A unit is a function, a spec, an import, the package name or a comment outside them.
  The merged file must hold each unit as the side that changed it does, or else as the base does.
- Differing: it compares the merged file with the committed one by tokens and comment text, per declaration and per gap.
  Only their order is ignored. A differing file must be in `differences.json` with its cause. An unlisted or stale entry fails.

Replay with `python3 -I record.py WORK_DIR replay`, then run `TestSpliceEqualsRecordedGoMerges` with `FATHOM_LP2_64B_ORACLE` set to WORK_DIR.

## Two runs

The first run used at most 1500 merges per project, set before looking so that the recording would fit in 20 minutes.
It gave 282 files and 106 conflicts, merged 7 conflicts and had no lost, doubled, foreign or differing file. That is under the bar of 15.
The recording took 3 minutes, so the limit was not needed. The second run used the 3000 of the committed rule.
It took under 5 minutes. Its files hold all files of the first run.
So the sample grew after a count was seen. `splice` and the checks did not change between the two runs, or after either.

## Differing files

| Project | Merge | File | Cause | What people committed |
|---|---|---|---|---|
| cli/cli | 4a01e6b7021f | pkg/cmd/run/run.go | `go.mod` | the new module path on an import that ours added, after theirs renamed the module |
| cli/cli | a889bfab20d6 | api/queries_repo.go | `go.mod` | the new version of a library in a function that ours added, after theirs replaced it |

`git merge-file` leaves both in conflict. By its imports, neither merged file would build against the committed `go.mod`. Neither was built.
In the second file people also removed a comment that ours had copied above its new function. That is an edit neither side made.

## Reasons

| Reason | Git clean | Git conflict |
|---|---|---|
| changed-twice | 49 | 146 |
| removed-and-changed | 3 | 12 |
| added-twice | 0 | 3 |
| order-changed | 2 | 2 |
| import-conflict | 0 | 2 |
| gap-changed | 0 | 1 |
| package-changed | 0 | 1 |
| All | 54 | 167 |

No file was refused for another reason.

## The first reading

On the six projects of that list, 6 of 197 merged files differed from the committed file and the bar allowed none.
Three were changes in another file and three were edits that neither side made.
Three more files had differed for faults of `splice`. Each is a refusal with a test.
Its list and counts are in the history of this file.

## Files git merges cleanly and splice refuses

hashicorp/consul:

- `3d2dffff16f3` `agent/agent.go`: changed-twice at `agent.Agent`
- `3d2dffff16f3` `agent/config/builder.go`: changed-twice at `builder.builder.checkVal`
- `3d2dffff16f3` `agent/config/runtime.go`: changed-twice at `config.RuntimeConfig`
- `3d2dffff16f3` `agent/config/runtime_test.go`: changed-twice at `config.TestLoad_FullConfig`
- `3d2dffff16f3` `agent/txn_endpoint.go`: changed-twice at `HTTPHandlers.HTTPHandlers.convertOps`
- `d9fe3578acdc` `agent/xds/listeners.go`: changed-twice at `ResourceGenerator.ResourceGenerator.listenersFromSnapshotConnectProxy`
- `560d410c6d52` `agent/grpc-external/services/peerstream/stream_resources.go`: changed-twice at `Server.Server.realHandleStream`
- `f3437eaf052d` `agent/config/runtime_test.go`: changed-twice at `config.TestLoad_FullConfig`
- `1c43a1a7b407` `agent/grpc-external/services/peerstream/stream_resources.go`: changed-twice at `Server.Server.realHandleStream`
- `5dee55588885` `agent/agent.go`: changed-twice at `agent.Agent`
- `5dee55588885` `agent/config/runtime.go`: changed-twice at `config.RuntimeConfig`
- `5dee55588885` `agent/config/runtime_test.go`: changed-twice at `config.TestLoad_FullConfig`

caddyserver/caddy:

- `44b7ce98505a` `modules/caddyhttp/caddyhttp.go`: changed-twice at `App.App.Start`
- `44b7ce98505a` `modules/caddyhttp/fileserver/caddyfile.go`: changed-twice at `fileserver.parseTryFiles`

syncthing/syncthing:

- `8d37e8f30769` `cmd/syncthing/main.go`: removed-and-changed at `main.syncthingMain`
- `8d37e8f30769` `lib/model/indexhandler_test.go`: changed-twice at `model_test.TestIndexhandlerConcurrency`
- `8d37e8f30769` `lib/model/model_test.go`: changed-twice at `model.TestConnCloseOnRestart`
- `8d37e8f30769` `lib/model/requests_test.go`: changed-twice at `model.TestRequestIndexSenderClusterConfigBeforeStart`
- `79bac4380010` `build.go`: changed-twice at `main.runCommand`
- `bb91f53641f2` `lib/config/folderconfiguration.go`: changed-twice at `FolderConfiguration.FolderConfiguration.prepare`
- `bb91f53641f2` `lib/model/folder_recvenc.go`: changed-twice at `receiveEncryptedFolder.receiveEncryptedFolder.revertHandleDirs`
- `bb91f53641f2` `lib/model/folder_recvonly.go`: changed-twice at `deleteQueue.deleteQueue.flush`
- `bacf506e90ca` `lib/config/optionsconfiguration.go`: changed-twice at `config.OptionsConfiguration`
- `abe34fc1f673` `lib/config/config_test.go`: changed-twice at `config.TestDefaultValues`
- `abe34fc1f673` `lib/config/optionsconfiguration.go`: changed-twice at `config.OptionsConfiguration`
- `abe34fc1f673` `lib/syncthing/syncthing.go`: changed-twice at `App.App.startup`
- `ed6575411f1f` `lib/ur/contract/contract.go`: changed-twice at `contract.Report`
- `95b39a791db2` `cmd/syncthing/monitor.go`: removed-and-changed at `main.monitorMain`

grafana/loki:

- `14385b1d5463` `pkg/chunkenc/memchunk.go`: changed-twice at `MemChunk.MemChunk.Bytes`

cli/cli:

- `c601748945c7` `pkg/cmd/skills/search/search.go`: changed-twice at `search.promptInstall`
- `d528f20f2ee0` `internal/skills/registry/registry_test.go`: changed-twice at `registry.TestInstallDir`
- `2a98d3b14d74` `pkg/cmd/pr/merge/merge_test.go`: changed-twice at `merge.TestPRMergeTTY_withDeleteBranch`
- `412c5fae6323` `pkg/cmd/skills/install/install_test.go`: changed-twice at `install.TestInstallRun`
- `7f885723a9cb` `pkg/cmd/skills/install/install.go`: changed-twice at `install.NewCmdInstall`
- `7c439196c1fc` `internal/ghcmd/cmd.go`: changed-twice at `ghcmd.Main`
- `2c1f5b2f723e` `pkg/cmd/skills/install/install_test.go`: changed-twice at `install.TestInstallRun`
- `73f390073c0f` `pkg/cmd/skills/search/search.go`: changed-twice at `search.promptInstall`
- `3265170df9be` `pkg/cmd/root/root.go`: changed-twice at `root.NewCmdRoot`
- `cf1afc9b88f2` `pkg/cmd/skills/publish/publish.go`: changed-twice at `publish.publishRun`
- `8f7d20855e1e` `pkg/cmd/issue/create/create.go`: changed-twice at `create.createRun`
- `8f7d20855e1e` `pkg/cmd/issue/create/create_test.go`: changed-twice at `create.TestIssueCreate_AtCopilotAssignee`
- `69d89a6590a7` `pkg/cmd/issue/create/create.go`: changed-twice at `create.createRun`

minio/minio:

- `b90cefdb883b` `cmd/api-errors.go`: changed-twice at `cmd.errorCodeResponse`
- `b90cefdb883b` `cmd/gateway-handlers.go`: changed-twice at `gatewayAPIHandlers.gatewayAPIHandlers.ListObjectsV1Handler`
- `b90cefdb883b` `cmd/gateway-s3.go`: order-changed
- `d740d3aaaebf` `server-main.go`: changed-twice at `main.serverMain`
- `7d0fb1b9c69c` `main.go`: changed-twice at `main.main`
- `68f36f5e08a6` `pkg/encoding/erasure/erasure_decode.go`: changed-twice at `Encoder.Encoder.Decode`
- `5461ab2605ee` `main.go`: order-changed
- `982a52e0d4ec` `pkg/storage/encoded/encoded.go`: changed-twice at `StorageDriver.StorageDriver.CreateObject`
- `e21020b337e6` `pkg/api/minioapi/api_test.go`: changed-twice at `MySuite.MySuite.TestContentTypePersists`
- `e21020b337e6` `pkg/storage/storage.go`: changed-twice at `storage.Storage`
- `77210fead31b` `pkg/webapi/minioapi/minioapi.go`: changed-twice at `minioapi.HttpHandler`
- `3a3d9989d186` `pkg/storage/inmemory/inmemory.go`: removed-and-changed at `Storage.Storage.StoreBucket`
