LP2-244 verdict: MISS

# Source ranges of 17 configuration formats against native parsers

9 of the 17 formats meet every bar. 12 were needed. No graded range is wrong in the second reading. The other 8 formats are partial with their number.

## Second reading, the verdict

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

The capability matrix has a `span` cell for six of the 17: cloudformation is proven, makefile and protobuf are partial.

ansible, gitlab-ci and openapi meet the bar here, and their cells stay unmeasured. A proven `span` cell on a level L3 dialect with an unmeasured fingerprint turns on `byte_fingerprint`. It is an unkeyed digest of whole lines, and on these formats a line such as `password: hunter2` can be guessed back from it. Their cells can be proven once the byte tier leaves document dialects out (`byteTier` in `pkg/lang/fingerprint_bytes.go`). The other 11 formats have no row in the matrix, so this reading is their only record. This row added no dialect to the matrix.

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

Each one is in `lp2-244-disagreements.tsv`, one line per file, kind and cause, with the start line of each symbol in the last column. The first reading had these and the 9 nginx ends below.

| Format | Cause | Symbols |
|---|---|---|
| makefile | make names no recipe for the rule, so it names no line | 693 |
| makefile | make keeps no variable or define from this line: a later one replaced it, or a condition skipped it | 204 |
| makefile | make names another definition of the same name | 321 |
| makefile | the target is written as a function call, and make names its expansion (`name-not-on-line`) | 5 |
| makefile | make did not finish within 30 seconds | 189 |
| nginx | the crossplane lexer rejects the file | 6 |
| protobuf | protoc does not compile the file, 20 files: 18 of protocolbuffers/protobuf (unknown options or enum values, clashing JSON names, unresolved names or imports), 2 of argoproj/argo-workflows with a name protoc cannot resolve | 171 |
| traefik | the file is TOML | 20 |

## How it was read

- Pins: `calibration/oracles/lang-library/lp2-244/pins.json`, chosen before the first run and not changed for the second. No project was added for a format under its count. The same file pins the projects that only supply protobuf imports. Those were added while the truth side was built, and none is graded.
- Files: every tracked file with a configuration extension or name that `fathom-lang extract` gives one of the 17 dialects. All symbols are compared.
- YAML truth: libyaml events through PyYAML's C loader. A symbol starts on its key, or on the first key of its item or document. It ends on the last line of a token of its value.
- protobuf truth: protoc source info, `extend` blocks included. nginx truth: the crossplane lexer's line of each `;` or closing brace, and of the last token for the file. makefile truth: `make -pnRr` of GNU make 4.4.1 in a sandbox without network, writes or the home directory. The rule line is the line above the first recipe line that is not blank, comment or recipe.
- A symbol is matched to a place of its kind by its start line, by name first when several share the line.
- The truth side was corrected while the first reading was built: `extend` blocks, the nginx file end and protoc import roots. Both readings above use the final script.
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
