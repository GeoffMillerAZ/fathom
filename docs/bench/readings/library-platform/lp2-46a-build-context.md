# LP2-46a: Dockerfile inputs under a declared build context

## Result

| Measure | Bar | Read |
|---|---|---|
| Native local sources | 100 | 181 |
| Under a context that is not the root | 30 | 113 |
| Directories or globs | 20 | 64 |
| With an ignored member | 10 | 13 |
| Resolved share | 0.80 | 176 of 181 (0.972) |
| Resolved sets that differ from native | 0 | 0 |

The truth is BuildKit v0.33.1: its parser, its ignore matcher and its copy walker (`calibration/oracles/deps-docker` with `-context`).

## Subjects

| Repository | Revision | Builds | Sources | Non-root | Directory or glob | Ignored member |
|---|---|---|---|---|---|---|
| docker/awesome-compose | `2fee7d3e736cd8a6576bdbc8ac8b85508b5f5959` | 35 | 96 | 96 | 28 | 1 |
| dockersamples/example-voting-app | `63e9150ca17af4ed05880d4245e486481f73fcb4` | 5 | 8 | 8 | 7 | 0 |
| excalidraw/excalidraw | `c2afe49b0c37eef1983e65fc6a4a15d873a1fd0c` | 1 | 1 | 0 | 1 | 1 |
| hoppscotch/hoppscotch | `f690151d3f262c97305f87ddf141c6c39699b21e` | 4 | 12 | 0 | 5 | 4 |
| immich-app/immich | `c1404a48f30751361513a640122b3201df9e4852` | 4 | 43 | 9 | 16 | 4 |
| open-telemetry/opentelemetry-demo | `312df1f4dd3e8e32800bf1be195d85057e0daf20` | 1 | 1 | 0 | 1 | 1 |
| getredash/redash | `4b6a2fad4c304960cc3a3c97d38184a86f6335fc` | 1 | 11 | 0 | 4 | 1 |
| umami-software/umami | `71b7be542490e6b7b342e4cf6873af592fbc1833` | 1 | 9 | 0 | 2 | 1 |

The first set was awesome-compose, example-voting-app and opentelemetry-demo. It had 2 sources with an ignored member, so five projects were added before the grade.

## Not resolved

- 4 sources in one hoppscotch Dockerfile read `read-limit`. A `COPY . .` passes the 4096 visit cap, and every later source of that file says so.
- 1 immich source holds a variable and reads `computed-path`. It counts against the share, although BuildKit has no set for it either without build arguments.
- 1 more hoppscotch source has no native set because its file is not tracked. It is left out of the 181.

## Committed record

The reading ran on all eight projects. `record.json` holds seven, because immich is licensed under AGPL-3.0 and its Dockerfiles are not copied here. The committed record has 9 sources with an ignored member, where the reading has 13. The licenses of the seven are in `THIRD-PARTY-LICENSES.txt`.

## Limits

- A Compose build whose context or Dockerfile path holds a variable was not recorded. This removes most opentelemetry-demo builds.
- Trees are the tracked files. An untracked file in a real checkout joins the set, and so does `.git` unless an ignore file removes it.
- The recorded tree holds paths only. File contents are not needed for a file set.
- A source that is a symlink reads unknown. The reader does not follow it to see whether it leaves the context.
- A leading slash and `..` are normalized to the context root, as BuildKit does.
- The dockerfile reader stays not admitted, so no file reads complete.

## Reproduce

Check out each subject at its revision into one directory. Build the oracle, then run `python3 -I calibration/oracles/lang-library/lp2-46a/record.py --oracle BIN --checkouts DIR`. `TestBuildContextAgreesWithBuildKitRecord` grades the reader against the record.
