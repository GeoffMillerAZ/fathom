LX-22 verdict: PASS

The Compose reader supplies source declarations for services, images, build contexts and Dockerfiles, dependency conditions, includes and extends. Cross-file links read only the supplied tree. A local Dockerfile is looked up relative to the build context, including when it has an explicit basename that a file classifier does not claim.

## Native controls

The checksum-verified Docker Compose v5.1.4 binary supplied the two receipts in the dialect's `testdata/lx-22`. The single-file receipt covers four services, three explicit images, two build declarations (mapping and scalar), and two dependency declarations (mapping and list). It supplies the build and dependency defaults used by the source test. The layered receipt confirms that Compose produces an effective set involving both an included file and an extended service. The source reader publishes the literal input declarations and discloses the merge and image interpolation as unknown.

```sh
docker compose --project-directory stack -f stack/compose.yaml config --format json \
  --no-interpolate --no-env-resolution --no-path-resolution --no-consistency
```

Controlled source input records agreed on 1/2 files, with 0 native rejections and 0 outside dispatch.

Both controlled reads compare complete service, input fact and reference
multisets against their native receipts. The single-file source accounts for
the effective input records, including one reference occurrence per native
dependency. The comparison rejects omission and duplication of the worker's
dependency on `api`. The layered comparison also consumes the receipt
for the expanded service set, covers the separate include source, and checks
the inherited restart that the source reader leaves unresolved.

The same flags apply to `compose.layered.yaml`. These fixtures require neither a Docker daemon nor a registry fetch. A path outside the bounded tree remains unknown. An inline Dockerfile has no separate filesystem target.

## Whole link-site scope

The two inputs in `calibration/corpus.d/docker-compose.yaml` were read by
the existing Compose oracle, with the checksum-verified Compose binary
and network access disabled. The native oracle recorded 36 and 38 local
file endpoints. The native file-endpoint grade is 74/74.

Run `fathom-lang links -family docker-compose -root TREE` for each
pinned scope and save `samples-public-links.json` and
`suite-public-links.json`. Run
`python3 calibration/oracles/docker-compose/test_library_link_sites.py REPLAY_DIR ORACLE_DIR FATHOM_LANG CORPUS_DIR`
with the corresponding native JSON and pinned checkout directories named
`samples` and `suite`. The grader replays public extract with the pinned tree
inventory and checks each link's source owner, line, endpoint, status and
reason. It rejects a reason swap, invented paths and shifted occurrences. The first replay exits with a disclosure for three unreadable
TypeScript configuration files and still emits the full Compose report.

The `resolved_link_sites` evidence is 74/81 (2 unknown, 5 ungraded, 0 disagreed). The first subject contributes
36/36 and the second 38/45. Five build sites were linked to named files
from sources outside the oracle's Compose basename selection. One site
needs rendering and one names a target absent from the tree.

Nested YAML merge keys leave absent direct fields unknown. Explicit direct
values keep their written classes. The pinned native controls supply a
merged Dockerfile and dependency settings, accept scalar extends, and
distinguish typed invalid build and Dockerfile fields from quoted names.
The standalone Dockerfile reference resolves relative to its declared
context, including relative names such as `1:prod` and `git@prod`.
A remote build context leaves the Dockerfile's file endpoint unknown.
Scalar extends identifies the local service and leaves the effective merge
unknown.
