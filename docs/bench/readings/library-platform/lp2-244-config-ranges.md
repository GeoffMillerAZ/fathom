LP2-244 verdict: PASS

# Source ranges of 17 configuration formats against native parsers

13 of the 17 formats meet every bar. 12 were needed. No graded range is wrong. The other 4 formats are partial with their number.

## Third reading, the verdict

| Format | Projects | Symbols | Start equal | Other start | No place | Ends graded | Ends equal | Result |
|---|---|---|---|---|---|---|---|---|
| alertmanager | 6 | 268 | 268 | 0 | 0 | 268 | 268 | meets |
| ansible | 7 | 9390 | 9390 | 0 | 0 | 9390 | 9390 | meets |
| argo | 4 | 5543 | 5543 | 0 | 0 | 5543 | 5543 | meets |
| cloudformation | 4 | 15192 | 15192 | 0 | 0 | 15192 | 15192 | meets |
| crossplane | 3 | 514 | 514 | 0 | 0 | 514 | 514 | meets |
| envoy | 8 | 694 | 694 | 0 | 0 | 694 | 694 | meets |
| flux | 7 | 216 | 216 | 0 | 0 | 216 | 216 | meets |
| gatekeeper | 4 | 1108 | 1108 | 0 | 0 | 1108 | 1108 | meets |
| gitlab-ci | 6 | 394 | 394 | 0 | 0 | 394 | 394 | meets |
| kyverno | 3 | 2384 | 2384 | 0 | 0 | 2384 | 2384 | meets |
| makefile | 45 | 7767 | 5941 | 407 | 1419 | 0 | 0 | partial: make names starts only, names no place for 1230 symbols, another line for 407 and timed out on 189 |
| nginx | 8 | 321 | 315 | 0 | 6 | 315 | 315 | partial: 6 symbols sit in 2 files the crossplane lexer rejects |
| openapi | 11 | 9822 | 9822 | 0 | 0 | 9822 | 9822 | meets |
| otel-collector | 9 | 2034 | 2034 | 0 | 0 | 2034 | 2034 | meets |
| prometheus | 14 | 11851 | 11851 | 0 | 0 | 11851 | 11851 | meets |
| protobuf | 26 | 82207 | 82036 | 0 | 171 | 82036 | 82036 | partial: 171 symbols sit in 20 files protoc does not compile |
| traefik | 2 | 24 | 4 | 0 | 20 | 4 | 4 | partial: 24 symbols of 200 and 2 projects of 3, and 20 symbols sit in TOML files libyaml cannot read |

The reader of configuration ranges is the one of the second reading. The second reading was a MISS with 9 formats: alertmanager and kyverno were short of projects, and envoy and flux were short of symbols. Ruled 2026-12-25 that a short count is not a miss, so subjects were added and every clause was read again. This is the last reading.

### Added projects

The pins were added to `pins.json` before their first run. Three candidates were dropped for their licence before any run (two AGPL, one CC BY-SA).

| Format | Added | Now holds symbols in |
|---|---|---|
| alertmanager | VictoriaMetrics/VictoriaMetrics, cortexproject/cortex, stefanprodan/dockprom, stefanprodan/swarmprom, thanos-io/kube-thanos | 6 projects |
| kyverno | kyverno/chainsaw | 3 projects, 2384 symbols |
| envoy | envoyproxy/examples, envoyproxy/go-control-plane, envoyproxy/ratelimit, istio/istio, projectcontour/contour | 8 projects, 694 symbols |
| flux | fluxcd/flagger, fluxcd/flux2, fluxcd/kustomize-controller | 7 projects, 216 symbols |

The third kyverno project is fluxcd/kustomize-controller, pinned for flux, with 1 kyverno symbol. kyverno/chainsaw, pinned for kyverno, gave none. The other 2383 kyverno symbols sit in kyverno/kyverno and kyverno/policies.

Every added project was read for all 17 formats, so other counts grew too.

## Byte digest

`byteTier` in `pkg/lang/fingerprint_bytes.go` now takes a dialect only from a list of code dialects. The set that takes the byte digest does not change.

| | Dialects |
|---|---|
| Before | css, html, jenkinsfile, php, rego |
| After | css, html, jenkinsfile, php, rego |

`TestByteTierLeavesDocumentDialectsOut` forces every dialect to level L4 with a proven span and an unmeasured fingerprint. Only the list may take a digest, and no symbol of an ansible, gitlab-ci, kyverno or plain YAML fixture with a password line gets one.

## Capability cells

Each of the 17 formats now has a `span` cell that states the numbers above. The 11 formats outside the two rings are listed as `graded_dialects`. Their other cells and their view caps stay those of a dialect without a table entry.

## Second reading

| Format | Projects | Symbols | Start equal | Other start | No place | Ends graded | Ends equal | Result |
|---|---|---|---|---|---|---|---|---|
| alertmanager | 2 | 250 | 250 | 0 | 0 | 250 | 250 | partial: 2 pinned projects of the 3 needed |
| ansible | 7 | 9390 | 9390 | 0 | 0 | 9390 | 9390 | meets |
| argo | 3 | 5536 | 5536 | 0 | 0 | 5536 | 5536 | meets |
| cloudformation | 4 | 15192 | 15192 | 0 | 0 | 15192 | 15192 | meets |
| crossplane | 3 | 514 | 514 | 0 | 0 | 514 | 514 | meets |
| envoy | 3 | 122 | 122 | 0 | 0 | 122 | 122 | partial: 122 symbols of the 200 needed |
| flux | 5 | 141 | 141 | 0 | 0 | 141 | 141 | partial: 141 symbols of the 200 needed |
| gatekeeper | 3 | 1092 | 1092 | 0 | 0 | 1092 | 1092 | meets |
| gitlab-ci | 6 | 394 | 394 | 0 | 0 | 394 | 394 | meets |
| kyverno | 2 | 2383 | 2383 | 0 | 0 | 2383 | 2383 | partial: 2 pinned projects of the 3 needed |
| makefile | 33 | 5289 | 3877 | 321 | 1091 | 0 | 0 | partial: make names starts only, names no place for 902 symbols, another line for 321 and timed out on 189 |
| nginx | 7 | 320 | 314 | 0 | 6 | 314 | 314 | partial: 6 symbols sit in 2 files the crossplane lexer rejects |
| openapi | 9 | 9775 | 9775 | 0 | 0 | 9775 | 9775 | meets |
| otel-collector | 7 | 2017 | 2017 | 0 | 0 | 2017 | 2017 | meets |
| prometheus | 9 | 11225 | 11225 | 0 | 0 | 11225 | 11225 | meets |
| protobuf | 20 | 81338 | 81167 | 0 | 171 | 81167 | 81167 | partial: 171 symbols sit in 20 files protoc does not compile |
| traefik | 2 | 24 | 4 | 0 | 20 | 4 | 4 | partial: 24 symbols of 200 and 2 projects of 3, and 20 symbols sit in TOML files libyaml cannot read |

## First reading, before the repair

| Format | Projects | Symbols | Start equal | Other start | No place | Ends graded | Ends equal |
|---|---|---|---|---|---|---|---|
| alertmanager | 2 | 250 | 250 | 0 | 0 | 250 | 250 |
| ansible | 7 | 9390 | 9390 | 0 | 0 | 9390 | 9390 |
| argo | 3 | 5536 | 5536 | 0 | 0 | 5536 | 5536 |
| cloudformation | 4 | 15192 | 15192 | 0 | 0 | 15192 | 15192 |
| crossplane | 3 | 514 | 514 | 0 | 0 | 514 | 514 |
| envoy | 3 | 122 | 122 | 0 | 0 | 122 | 122 |
| flux | 5 | 141 | 141 | 0 | 0 | 141 | 141 |
| gatekeeper | 3 | 1092 | 1092 | 0 | 0 | 1092 | 1092 |
| gitlab-ci | 6 | 394 | 394 | 0 | 0 | 394 | 394 |
| kyverno | 2 | 2383 | 2383 | 0 | 0 | 2383 | 2383 |
| makefile | 33 | 5289 | 3877 | 321 | 1091 | 0 | 0 |
| nginx | 7 | 320 | 314 | 0 | 6 | 314 | 305 |
| openapi | 9 | 9775 | 9775 | 0 | 0 | 9775 | 9775 |
| otel-collector | 7 | 2017 | 2017 | 0 | 0 | 2017 | 2017 |
| prometheus | 9 | 11225 | 11225 | 0 | 0 | 11225 | 11225 |
| protobuf | 20 | 81338 | 81167 | 0 | 171 | 81167 | 81167 |
| traefik | 2 | 24 | 4 | 0 | 20 | 4 | 4 |

## The one repair

The nginx reader ended the file symbol on the last line of the file, also when that was blank or a comment. 9 symbols of the first reading had this cause. The file symbol now ends on the line of its last token. `TestConfigRangesAgreeWithNativeMarks` held the failing case first. The epoch note is `internal/fusion/epochs/nginx-file-end.md`.

| Project | File | End read | True end |
|---|---|---|---|
| h5bp/server-configs-nginx | h5bp/tls/certificate_files.conf | 30 | 24 |
| nginxinc/NGINX-Demos | autoscaling-demo/nginx_config/demo.conf | 48 | 46 |
| nginxinc/NGINX-Demos | fun-with-health-checks/nginxplus/config/nginx.conf | 29 | 28 |
| nginxinc/NGINX-Demos | gce-nginx-plus-deployment-guide-files/etc_nginx_conf.d/gce-all-active-lb.conf | 44 | 43 |
| nginxinc/NGINX-Demos | nginx-regex-tester/regextester/regextester.conf | 14 | 13 |
| nginxinc/NGINX-Demos | nginx-swarm-demo/phpfpmbase/default.conf | 31 | 30 |
| nginxinc/NGINX-Demos | oauth2-token-introspection-oss/frontend.conf | 64 | 62 |
| nginxinc/NGINX-Demos | oauth2-token-introspection-plus/frontend.conf | 57 | 55 |
| nginxinc/NGINX-Demos | random-files/nginx.conf | 86 | 85 |

## Causes of what remains

Each one is in `lp2-244-disagreements.tsv`, one line per project, file, kind and cause, with the start line of each symbol in the last column. These are the counts of the third reading.

| Format | Cause | Symbols |
|---|---|---|
| makefile | make names no recipe for the rule, so it names no line | 943 |
| makefile | make keeps no variable or define from this line: a later one replaced it, or a condition skipped it | 278 |
| makefile | make names another definition of the same name | 407 |
| makefile | the target is written as a function call, and make names its expansion (`name-not-on-line`) | 9 |
| makefile | make did not finish within 30 seconds | 189 |
| nginx | the crossplane lexer rejects the file | 6 |
| protobuf | protoc does not compile the file, 20 files of protocolbuffers/protobuf and argoproj/argo-workflows | 171 |
| traefik | the file is TOML | 20 |

## How it was read

- Pins: `calibration/oracles/lang-library/lp2-244/pins.json`. The second reading used the pins of the first. The third added the projects above. The same file pins the projects that only supply protobuf imports. Those were added while the truth side was built, and none is graded.
- Files: every tracked file with a configuration extension or name that `fathom-lang extract` gives one of the 17 dialects. All symbols are compared.
- Tools of the third reading: PyYAML 6.0.5 with libyaml, protoc 37.1, the crossplane package, GNU make 4.4.1. protoc 29.3 rejects 173 files with 656 symbols on the same pins, because it does not know the newer editions.
- YAML truth: libyaml events through PyYAML's C loader. A symbol starts on its key, or on the first key of its item or document. It ends on the last line of a token of its value.
- protobuf truth: protoc source info, `extend` blocks included. nginx truth: the crossplane lexer's line of each `;` or closing brace, and of the last token for the file. makefile truth: `make -pnRr` of GNU make 4.4.1 in a sandbox without network, writes or the home directory. The rule line is the line above the first recipe line that is not blank, comment or recipe.
- A symbol is matched to a place of its kind by its start line, by name first when several share the line.
- The truth side was corrected while the first reading was built: `extend` blocks, the nginx file end and protoc import roots. All readings use the final script.
- Script: `calibration/oracles/lang-library/lp2-244/oracle.py`. Pins are fetched by `fetch.sh`, and the fixture marks are written by `record.py`.

## Kind to path

YAML kinds, from `kinds.json`. No kind was left out.

| Format | Kind | Paths |
|---|---|---|
| alertmanager | AlertmanagerConfig | `$` |
| alertmanager | AlertmanagerInhibitRule | `$.inhibit_rules[*]` |
| alertmanager | AlertmanagerReceiver | `$.receivers[*]` |
| alertmanager | AlertmanagerRoute | `$.route` `$.route..routes[*]` |
| alertmanager | AlertmanagerTemplate | `$.templates[*]` |
| alertmanager | AlertmanagerTimeInterval | `$.time_intervals[*]` `$.mute_time_intervals[*]` |
| ansible | AnsibleFile | `$` |
| ansible | AnsibleGroup | `$..children.*` |
| ansible | AnsibleHandler | `$[*].handlers[*]` |
| ansible | AnsibleHost | `$..hosts.*` |
| ansible | AnsibleInclude | `$[*].*` `$[*].tasks[*].*` `$[*].pre_tasks[*].*` `$[*].post_tasks[*].*` `$..block[*].*` `$..rescue[*].*` `$..always[*].*` `$[*].handlers[*].*` |
| ansible | AnsibleRole | `$[*].roles[*]` `$.dependencies[*]` `$[*].*` `$[*].tasks[*].*` `$[*].pre_tasks[*].*` `$[*].post_tasks[*].*` `$..block[*].*` `$..rescue[*].*` `$..always[*].*` `$[*].handlers[*].*` |
| ansible | AnsibleTask | `$[*]` `$[*].tasks[*]` `$[*].pre_tasks[*]` `$[*].post_tasks[*]` `$..block[*]` `$..rescue[*]` `$..always[*]` |
| ansible | AnsibleVar | `$.*` `$[*].vars.*` |
| argo | ArgoContainer | `$..container` `$..script` `$..containers[*]` `$..sidecars[*]` `$..initContainers[*]` |
| argo | ArgoResource | `$` |
| argo | ArgoStep | `$..steps[*][*]` |
| argo | ArgoTask | `$..dag.tasks[*]` |
| argo | ArgoTemplate | `$..templates[*]` |
| cloudformation | CFNCondition | `$.Conditions.*` |
| cloudformation | CFNMapping | `$.Mappings.*` |
| cloudformation | CFNMetric | `$.Resources.*` |
| cloudformation | CFNOutput | `$.Outputs.*` |
| cloudformation | CFNParameter | `$.Parameters.*` |
| cloudformation | CFNResource | `$.Resources.*` |
| cloudformation | CFNTemplate | `$` |
| cloudformation | TelemetryIdentity | `$.Resources.*` |
| crossplane | CrossplaneClaimKind | `$.spec.claimNames` |
| crossplane | CrossplaneComposedResource | `$.spec.resources[*]` `$.spec.pipeline[*].input.resources[*]` |
| crossplane | CrossplaneCompositeKind | `$.spec.names` |
| crossplane | CrossplaneResource | `$` |
| crossplane | CrossplaneStep | `$.spec.pipeline[*]` |
| crossplane | CrossplaneVersion | `$.spec.versions[*]` |
| envoy | EnvoyCluster | `$.static_resources.clusters[*]` `$.resources[*]` |
| envoy | EnvoyConfig | `$` |
| envoy | EnvoyListener | `$.static_resources.listeners[*]` `$.resources[*]` |
| envoy | EnvoyRoute | `$..routes[*]` |
| envoy | EnvoyRouteConfiguration | `$..route_config` `$.resources[*]` |
| envoy | EnvoyVirtualHost | `$..virtual_hosts[*]` |
| flux | FluxResource | `$` |
| gatekeeper | GatekeeperConstraint | `$` |
| gatekeeper | GatekeeperConstraintTemplate | `$` |
| gatekeeper | GatekeeperSuite | `$` |
| gatekeeper | GatekeeperTarget | `$.spec.targets[*]` |
| gitlab-ci | GitLabCIJob | `$.*` |
| gitlab-ci | GitLabCITemplate | `$.*` |
| kyverno | KyvernoPolicy | `$` |
| kyverno | KyvernoPolicyException | `$` |
| kyverno | KyvernoRule | `$.spec.rules[*]` |
| kyverno | KyvernoTest | `$` |
| openapi | OpenAPIDocument | `$` |
| openapi | OpenAPIHeader | `$.components.headers.*` |
| openapi | OpenAPIOperation | `$.paths.*.*` `$.webhooks.*.*` |
| openapi | OpenAPIParameter | `$.components.parameters.*` `$.parameters.*` |
| openapi | OpenAPIRequestBody | `$.components.requestBodies.*` |
| openapi | OpenAPIResponse | `$.components.responses.*` `$.responses.*` |
| openapi | OpenAPISchema | `$.components.schemas.*` `$.definitions.*` |
| openapi | OpenAPISecurityScheme | `$.components.securitySchemes.*` `$.securityDefinitions.*` |
| otel-collector | OtelConfig | `$` |
| otel-collector | OtelConnector | `$.connectors.*` |
| otel-collector | OtelDerivedMetric | `$.connectors.*` |
| otel-collector | OtelExporter | `$.exporters.*` |
| otel-collector | OtelExtension | `$.extensions.*` |
| otel-collector | OtelPipeline | `$.service.pipelines.*` |
| otel-collector | OtelProcessor | `$.processors.*` |
| otel-collector | OtelReceiver | `$.receivers.*` |
| otel-collector | TelemetryIdentity | `$.processors.*.attributes[*]` `$.processors.*.actions[*]` |
| prometheus | PrometheusAlertingRule | `$.groups[*].rules[*]` |
| prometheus | PrometheusFile | `$` |
| prometheus | PrometheusRecordingRule | `$.groups[*].rules[*]` |
| prometheus | PrometheusRuleGroup | `$.groups[*]` |
| prometheus | PrometheusScrapeJob | `$.scrape_configs[*]` |
| prometheus | PromtoolTest | `$.tests[*]` |
| prometheus | TelemetryIdentity | `$.scrape_configs[*]` |
| traefik | TraefikConfig | `$` |
| traefik | TraefikEntryPoint | `$.entryPoints.*` |
| traefik | TraefikMiddleware | `$.http.middlewares.*` |
| traefik | TraefikRouter | `$.http.routers.*` |
| traefik | TraefikService | `$.http.services.*` |
| traefik | TraefikTCPMiddleware | `$.tcp.middlewares.*` |
| traefik | TraefikTCPRouter | `$.tcp.routers.*` |
| traefik | TraefikTCPService | `$.tcp.services.*` |
| traefik | TraefikUDPRouter | `$.udp.routers.*` |
| traefik | TraefikUDPService | `$.udp.services.*` |
| protobuf | ProtoMessage, ProtoEnum, ProtoService, ProtoRPC | message, enum, service and method descriptors, `extend` blocks as ProtoMessage |
| nginx | NginxConfig, NginxServer, NginxLocation, NginxUpstream, NginxUpstreamServer | the file, `server`, `location`, `upstream`, `server` inside `upstream` |
| makefile | MakeTarget, MakePatternRule, MakeVariable, MakeDefine | the rule of a recipe line, the same with `%`, a variable line, a define line |
