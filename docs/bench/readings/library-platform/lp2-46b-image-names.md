# LP2-46b: image names from a Compose build to the places that run them

## Verdict

The bar is met. 246 native pairs come from 21 projects. The largest holds 75
(30 percent). 186 pairs are between two families and 23 need the
`default-registry` strategy. Precision and recall are 1.000 for `written-name`
(223 pairs) and `default-registry` (23 pairs). 14 more tool pairs have no
native verdict and are not graded.

## Question

Does `fathom-lang links -family container-image` find the same pairs as names
read by compose-go and the Kubernetes decoder and parsed by
`distribution/reference`?

## Method

`calibration/oracles/lang-library/lp2-46b` reads the subjects in
`subjects.json` at their pinned revisions, compares its pairs with the tool's
candidates and writes `record.json`. A pair is the consumer file and object,
the producer file and service, and the strategy.
`TestContainerImageLinksAgreeWithNativeNames` holds the record to the bar.

Compose files are read with the compose-go model loader. Kubernetes documents
are read with the Kubernetes decoder. A custom kind with a pod template, such
as a Knative `Service`, is read as unstructured and its pod as a `PodSpec`.

Subjects came in two rounds. The first was a list of well known multi-service
projects and one code search. It gave 84 pairs from four projects and no
`default-registry` pair, short of the bar. The second added code searches for
`docker.io` in manifest, workflow and Compose file names. It ran every one of
839 repositories found that could be cloned and had a `build` line in a file
with `compose` in its name. Every project with a candidate was added.

## Result

| Project | Builds | Builds with a consumer | Native pairs | Between families | Tool pairs graded | Agreeing |
|---|---:|---:|---:|---:|---:|---:|
| 0xPellNetwork/aegis | 27 | 12 | 12 | 0 | 12 | 12 |
| Ashton-Sidhu/docker-images | 3 | 1 | 2 | 2 | 2 | 2 |
| MESH-Research/knowledge-commons-profiles | 12 | 2 | 2 | 0 | 2 | 2 |
| PacktPublishing/Containers-for-Developers-Handbook | 6 | 2 | 2 | 2 | 2 | 2 |
| chzigotzky/kernels | 8 | 4 | 4 | 0 | 4 | 4 |
| delimitrou/DeathStarBench | 12 | 8 | 64 | 64 | 64 | 64 |
| dockersamples/wordsmith | 2 | 2 | 2 | 2 | 2 | 2 |
| fax4ever/image-caption-generation | 4 | 4 | 4 | 4 | 4 | 4 |
| fax4ever/infinispan-demo | 2 | 1 | 1 | 1 | 1 | 1 |
| kubernetes/kompose | 19 | 1 | 2 | 0 | 2 | 2 |
| manticore22/atlantiplex-hub | 12 | 2 | 2 | 2 | 2 | 2 |
| microcosmx/workspace_microservices | 110 | 49 | 75 | 75 | 75 | 75 |
| oleksiikomarychev/athletic-performance-server | 15 | 7 | 9 | 0 | 9 | 9 |
| openegiz-io/openegiz | 6 | 2 | 2 | 0 | 2 | 2 |
| the-bsnt/Splitzy | 2 | 2 | 4 | 0 | 4 | 4 |
| vhive-serverless/vSwarm | 16 | 16 | 32 | 32 | 32 | 32 |
| vitessio/vitess | 1 | 1 | 16 | 0 | 16 | 16 |
| wuttinanhi/rust-forum | 1 | 1 | 1 | 0 | 1 | 1 |
| xmlking/ngx-starter-kit | 2 | 1 | 1 | 1 | 1 | 1 |
| zilliztech/woodpecker | 1 | 1 | 1 | 1 | 1 | 1 |
| chatwoot/chatwoot | 9 | 0 | 0 | 0 | 0 | 0 |
| baserow/baserow | 17 | 4 | 8 | 0 | 8 | 8 |
| Total | 287 | 123 | 246 | 186 | 246 | 246 |

123 of 287 builds (43 percent) have a consumer.

The last two rows were added on 2026-12-24 for LP2-46c, outside the two rounds
above. Each service of `chatwoot` that reuses an image also inherits `build`
through a YAML merge, so it has no consumer.

## Limits

- 21 of the 23 `default-registry` pairs come from one project, vSwarm, and their
  consumers are Knative services. The other 2 come from one other project.
- The 14 ungraded pairs are in one `microcosmx` manifest. The Kubernetes
  document reader stops at a malformed `--` separator. The tool reads on.
- The oracle applies the same two exclusions as the tool: a service that
  extends another and a service without `build` in an override file are not
  consumers. The pairs do not test those rules.
- One Compose file in the Packt project did not load, so its builds are not
  counted.
- No native pair has a GitHub Actions consumer. Fixtures cover that family.
- The compared key has no line. Some pairs come from test fixtures and sample
  code.
