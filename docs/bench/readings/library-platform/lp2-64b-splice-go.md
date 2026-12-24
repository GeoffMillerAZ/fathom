# FAIL: LP2-64b, splice Go files against recorded merges

The bar is not met. 6 of 197 merged files differ from the committed file, and the bar allows none. The verb ships as experimental.

The other parts of the bar are met: 6 projects, 544 files, 304 git conflicts and 36 of those conflicts merged.

## Method

`calibration/oracles/lang-library/lp2-64b/record.py` walks the merges of the pinned heads in `pins.json`, newest first.
It keeps Go files that both sides changed from one merge base, at most 8 per merge.
`git merge-file` sorts them. A project gives at most 40 clean files and 100 conflicts, from at most 3000 merges.
Vendored files and files with the `Code generated` line are left out, because a tool wrote the merged file.
`cases.json` lists each merge and path. `record.py` adds the blob ids, and `TestSpliceEqualsRecordedGoMerges` pins the digest of the result.
The test compares the merged file with the committed one by `go/scanner` tokens and comment text.
It compares per function, per spec, per import and per gap between them. Only their order is ignored.
Replay with `record.py WORK_DIR replay`, then run the test with `FATHOM_LP2_64B_ORACLE` set to WORK_DIR.
The test fails on replay, because the bar is not met. Without the variable one hand written merge runs.

## Five readings

The first list had at most 30 conflicts per project. It was fixed before `splice` first ran on it.
It resolved 11 conflicts, under the 15 of the bar, with 3 files that differ.
Two changes followed. `splice` now refuses one module at two major versions, which was one of the 3 files.
The list grew to 100 conflicts per project by the same rule, so 210 files were new.
The second reading refused one new file as `result-does-not-parse`. That was an error in `splice`: it put ours first where the kept gap needs theirs first.
It is repaired, and that file is now refused as `import-conflict`.
The third reading merged 200 files, and 9 of them differ. Three of the 9 were faults of `splice`, and each is now a refusal with a test.
In the fourth reading the three new refusals took away those 3 files and no file that equals the committed one.
A review then found that `splice` could lose the removal of a comment beside a removed symbol. No file of the list shows it.
It is repaired with tests. The fifth reading is below, and its counts equal the fourth.
So the last list is not a holdout for any of these rules.

| | First list, first reading | Whole list, last reading |
|---|---|---|
| Files | 334 | 544 |
| Files `git merge-file` leaves in conflict | 94 | 304 |
| Merged, git clean | 161 of 240 | 161 of 240 |
| Merged, git conflict | 11 of 94 | 36 of 304 |
| Merged files that differ | 3 | 6 |

## The nine files

These are the 9 files that differed in the third reading. Every declaration and gap `splice` printed is one that ours or theirs holds.

Three were faults of `splice`, because a change of one side was lost or doubled. They are refused now.

| Project | Merge | File | Fault | Reason now |
|---|---|---|---|---|
| traefik/traefik | cab9b3ab7fad | pkg/proxy/httputil/proxy_test.go | both sides renamed one test, and both copies were kept | `renamed-twice` |
| prometheus/prometheus | 1e420ef37301 | tsdb/tsdbutil/histogram.go | theirs changed two signatures, and new functions of ours call them the old way | `signature-changed` |
| traefik/traefik | 8335b2934ea4 | pkg/server/server_entrypoint_tcp_test.go | ours replaced a name at each use, and a new test of theirs uses the old one | `removed-and-used` |

Six still differ. In three the cause is a change in another file, which `splice` is not given.

| Project | Merge | File | Class | What people committed |
|---|---|---|---|---|
| traefik/traefik | a8b6f57c0787 | pkg/provider/file/file_test.go | other file | the new name of a method that ours renamed in `file.go`, git clean |
| traefik/traefik | 1cddc653692f | pkg/config/static/static_config_test.go | other file | a test of ours without a default that theirs removed in `entrypoints.go` |
| prometheus/prometheus | f6beddd492fd | cmd/prometheus/features_test.go | other file | no new test of ours, because theirs dropped the option in `main.go` |
| prometheus/prometheus | 6979b237b95a | promql/engine_test.go | extra edit | other evaluation times in a new test of theirs |
| nats-io/nats-server | 1de9a1cf3b12 | server/client_test.go | extra edit | a test that ours removed and theirs left as it was |
| nats-io/nats-server | d0a7a8169a82 | server/jetstream_cluster_3_test.go | extra edit | a new test of ours without its first lines, so it uses a name it no longer declares |

The merge that `git merge-file` makes cleanly differs from the committed file too, in the one clean case.
No difference is an order of declarations, because the comparison ignores it.
A bar of no difference counts every edit people make in a merge. No merge of one file by symbol can meet it on this list.

## Reasons

| Reason | Git clean | Git conflict |
|---|---|---|
| changed-twice | 74 | 244 |
| removed-and-changed | 2 | 9 |
| added-twice | 1 | 3 |
| order-changed | 2 | 3 |
| import-conflict | 0 | 4 |
| gap-changed | 0 | 1 |
| removed-and-used | 0 | 2 |
| renamed-twice | 0 | 1 |
| signature-changed | 0 | 1 |
| All | 79 | 268 |

No file was refused as `not-go`, `absent-side`, `unread`, `package-changed`, `constant-order` or `result-does-not-parse`.

## Files git merges cleanly and splice refuses

prometheus/prometheus:

- `58a93a37ca7f` `storage/remote/queue_manager.go`: changed-twice at `remote.QueueManager`
- `58a93a37ca7f` `storage/remote/queue_manager_shard_labels_test.go`: changed-twice at `remote.BenchmarkRemoteWriteV2ShardingLocality`
- `4c7f3f7a5141` `storage/remote/write_handler_test.go`: changed-twice at `remote.TestRemoteWriteHandlerHeadersHandling_V1Message`
- `6b30228e146b` `web/api/v1/search_test.go`: changed-twice at `v1.TestSearchCursorRejected`
- `c696e942d256` `promql/durations.go`: changed-twice at `durationVisitor.durationVisitor.calculateDuration`
- `c696e942d256` `promql/durations_test.go`: changed-twice at `promql.TestCalculateDuration`
- `95abcb9bf2d0` `cmd/prometheus/main.go`: changed-twice at `main.main`
- `6bb984de52e7` `promql/durations_test.go`: changed-twice at `promql.TestCalculateDuration`
- `0bfe73be648b` `web/api/v1/search.go`: changed-twice at `v1.searchParams`
- `0bfe73be648b` `web/api/v1/search_test.go`: changed-twice at `v1.TestSearchCursorPagination`
- `03bfb64967f3` `web/api/v1/search.go`: changed-twice at `API.API.parseSearchParams`

nats-io/nats-server:

- `6cdf62e8f352` `server/opts.go`: changed-twice at `Options.Options.processConfigFileLine`
- `08f7bd21cee8` `server/server.go`: changed-twice at `Server.Server.Shutdown`
- `89e1f329e29c` `server/jetstream.go`: changed-twice at `Account.Account.EnableJetStream`
- `0d754e1c757c` `server/consumer.go`: changed-twice at `consumer.consumer.processAckMsgLocked`
- `bf30e1a1d159` `server/raft.go`: changed-twice at `server.raft`

etcd-io/etcd:

- `c4e53cdd272e` `etcdutl/etcdutl/common_test.go`: changed-twice at `etcdutl.TestGetLatestWalSnap`
- `c4e53cdd272e` `etcdutl/snapshot/v3_snapshot.go`: changed-twice at `v3Manager.v3Manager.saveWALAndSnap`
- `c4e53cdd272e` `server/etcdserver/bootstrap.go`: changed-twice at `etcdserver.openWALFromSnapshot`
- `030ecec42ef9` `etcdctl/ctlv3/command/printer_json.go`: changed-twice at `jsonPrinter.jsonPrinter.printJSON`
- `0ff58ea37928` `cache/cache.go`: changed-twice at `Cache.Cache.validateWatch`
- `0581728bf156` `server/storage/mvcc/kvstore_compaction.go`: changed-twice at `store.store.scheduleCompaction`
- `7b9ea29f9a44` `tests/integration/cache_test.go`: changed-twice at `integration.testWatch`
- `f10ebf6f9d61` `cache/demux.go`: changed-twice at `demux.demux.resyncLaggingWatchers`
- `f10ebf6f9d61` `cache/ringbuffer_test.go`: changed-twice at `cache.TestRebaseHistory`
- `cc240d6c0836` `tools/benchmark/cmd/mvcc-put.go`: order-changed
- `86fa2e0991d2` `tests/antithesis/test-template/robustness/finally/main.go`: changed-twice at `main.main`

traefik/traefik:

- `65afa7ef5788` `pkg/observability/metrics/otel_test.go`: changed-twice at `metrics.TestOpenTelemetry`
- `65afa7ef5788` `pkg/server/router/tcp/manager.go`: changed-twice at `Manager.Manager.addTCPHandlers`
- `ba04ca13eadf` `pkg/middlewares/accesslog/logger.go`: changed-twice at `Handler.Handler.ServeHTTP`
- `ba04ca13eadf` `pkg/middlewares/accesslog/logger_test.go`: changed-twice at `accesslog.doLoggingTLSOpt`
- `9695ba4000df` `pkg/server/router/tcp/router_test.go`: changed-twice at `tcp.Test_Routing`
- `6b49c6ccf774` `cmd/traefik/traefik.go`: changed-twice at `main.setupServer`
- `6b49c6ccf774` `pkg/observability/metrics/otel_test.go`: changed-twice at `metrics.TestOpenTelemetry`
- `693203472796` `pkg/config/dynamic/http_config.go`: changed-twice at `dynamic.ServersTransport`
- `693203472796` `pkg/provider/kubernetes/crd/kubernetes.go`: removed-and-changed at `Provider.Provider.loadConfigurationFromCRD`
- `e6ee1537e88f` `pkg/provider/kubernetes/crd/kubernetes.go`: changed-twice at `Provider.Provider.Provide`
- `e6ee1537e88f` `pkg/provider/kubernetes/crd/kubernetes_http.go`: changed-twice at `crd.configBuilder`
- `e6ee1537e88f` `pkg/provider/kubernetes/ingress/kubernetes.go`: changed-twice at `Provider.Provider.Provide`
- `e6ee1537e88f` `pkg/provider/kubernetes/ingress/kubernetes_test.go`: changed-twice at `ingress.TestLoadConfigurationFromIngressesWithCrossProviderNamespaces`
- `ae7f2047f6c6` `pkg/provider/kubernetes/k8s/parser.go`: changed-twice at `k8s.MustParseYaml`
- `ae7f2047f6c6` `pkg/provider/kubernetes/knative/kubernetes.go`: changed-twice at `knative.Provider`
- `ae7f2047f6c6` `pkg/redactor/redactor_config_test.go`: removed-and-changed at `redactor.init`
- `ece978d30599` `pkg/redactor/redactor_config_test.go`: added-twice at `redactor.TestAnonymize_staticConfiguration`
- `ece978d30599` `pkg/server/aggregator.go`: changed-twice at `server.findConflictingRouters`
- `6261203e25c6` `pkg/muxer/http/matcher.go`: changed-twice at `http.host`
- `6261203e25c6` `pkg/muxer/http/matcher_test.go`: changed-twice at `http.TestHostMatcher`
- `4f213e7178e8` `pkg/middlewares/auth/forward_test.go`: changed-twice at `auth.TestForwardAuthConnectionBoundAuthentication`
- `b73070140f9f` `pkg/config/static/static_config.go`: changed-twice at `Configuration.Configuration.SetEffectiveConfiguration`
- `b73070140f9f` `pkg/provider/kubernetes/gateway/grpcroute.go`: changed-twice at `Provider.Provider.loadGRPCRouteConfiguration`
- `b73070140f9f` `pkg/provider/kubernetes/ingress-nginx/translator.go`: changed-twice at `Provider.Provider.translate`
- `b73070140f9f` `pkg/server/server_entrypoint_tcp.go`: changed-twice at `server.newHTTPServer`
- `a3cc33cc651f` `pkg/server/server_entrypoint_tcp_http3.go`: changed-twice at `server.newHTTP3Server`

lightningnetwork/lnd:

- `26ee2bace859` `chainntnfs/txnotifier.go`: changed-twice at `TxNotifier.TxNotifier.UpdateConfDetails`
- `26ee2bace859` `channeldb/channel.go`: changed-twice at `ChannelStateDB.ChannelStateDB.AdvanceCommitChainTail`
- `26ee2bace859` `config_builder.go`: changed-twice at `DefaultDatabaseBuilder.DefaultDatabaseBuilder.BuildDatabase`
- `2db219b09f25` `itest/lnd_sweep_test.go`: changed-twice at `itest.testFeeReplacement`
- `b217d19610a6` `funding/manager.go`: changed-twice at `Manager.Manager.fundeeProcessFundingCreated`
- `d5651c629902` `server.go`: changed-twice at `lnd.newServer`
- `fd33435844b6` `server.go`: changed-twice at `lnd.newServer`
- `edec785a03d0` `server.go`: changed-twice at `lnd.newServer`

containerd/containerd:

- `4480c2277912` `internal/cri/server/container_create.go`: changed-twice at `criService.criService.buildLinuxSpec`
- `297bdbbc3283` `core/runtime/v2/bundle.go`: changed-twice at `v2.NewBundle`
- `b54a638a1795` `internal/cri/server/images/image_pull.go`: changed-twice at `CRIImageService.CRIImageService.pullImageWithLocalPull`
- `aefce4e7cdbf` `internal/cri/server/service.go`: changed-twice at `server.NewCRIService`
- `43aa4ea134f3` `internal/cri/server/images/image_pull.go`: changed-twice at `CRIImageService.CRIImageService.pullImageWithLocalPull`
- `43aa4ea134f3` `internal/cri/server/images/image_pull_test.go`: order-changed
- `b26d2ba238d6` `cmd/ctr/commands/content/content.go`: changed-twice at `content.setLabelsCommand`
- `b26d2ba238d6` `cmd/ctr/commands/images/import.go`: changed-twice at `images.importCommand`
- `b26d2ba238d6` `cmd/ctr/commands/shim/shim.go`: changed-twice at `shim.shutdownCommand`
- `b26d2ba238d6` `cmd/ctr/commands/snapshots/snapshots.go`: changed-twice at `snapshots.setLabelCommand`
- `b26d2ba238d6` `core/unpack/unpacker.go`: changed-twice at `Unpacker.Unpacker.unpack`
- `5152cb5d5325` `core/unpack/unpacker.go`: changed-twice at `Unpacker.Unpacker.unpack`
- `d7bebd827a59` `core/remotes/docker/fetcher.go`: changed-twice at `dockerFetcher.dockerFetcher.Fetch`
- `1a34bf320a4f` `plugins/snapshots/erofs/erofs.go`: changed-twice at `snapshotter.snapshotter.mounts`
- `99d01fc51e13` `internal/cri/server/container_checkpoint_linux.go`: changed-twice at `criService.criService.CRImportCheckpoint`
- `a0086cfceec8` `internal/cri/server/container_checkpoint_linux.go`: changed-twice at `criService.criService.CRImportCheckpoint`
- `432a7af29942` `internal/cri/server/container_checkpoint_linux.go`: changed-twice at `criService.criService.CRImportCheckpoint`
- `ade39c7c93f7` `internal/cri/server/sandbox_run.go`: changed-twice at the `criService` method that starts a pod sandbox
