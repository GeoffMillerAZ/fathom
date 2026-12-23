# LP2-60c: Godot scene and resource dependencies

## Result

| Measure | Bar | Read |
|---|---|---|
| Projects (pinned repositories) | 3 | 3 |
| Graded files | 300 | 692 |
| Native dependencies | 1,500 | 1,941 |
| Native script dependencies | 200 | 673 |
| Definite edges with no native equal | 0 | 0 |
| Native dependencies absent without an unknown | 0 | 0 |
| Unknown share | 0.05 | 0 of 1,941 (0.000) |

The truth is `ResourceLoader.get_dependencies` in headless Godot 4.8.stable (`6b1d9928d`), the official macOS build, checked against the release `SHA512-SUMS.txt`. The oracle is `calibration/oracles/lang-library/lp2-60c`. A dependency with a `uid` is graded against the path Godot holds for it, else the written path.

## Subjects

All are MIT. Each was imported before it was read.

| Repository | Revision | Files | Native | Scripts |
|---|---|---|---|---|
| godotengine/godot-demo-projects | `64e8cd6dd1495acf1dfa1461d632b9b18abeab0e` | 534 | 1,565 | 496 |
| nathanhoad/godot_dialogue_manager | `48d7f71bb4607bbba5a04ec5303ccc2713d8f9cf` | 24 | 46 | 33 |
| Maaack/Godot-Game-Template | `7b7701b691a09f71812ca32652974191468af3ff` | 134 | 330 | 144 |

dialogic-godot/dialogic was tried first and replaced. Its only `project.godot` is under `.github`, so no scene of it has a project and no file was graded.

## The offline record

`pkg/lang/deps/testdata/godot/record.json.gz` (gzip, each `uid` replaced by a counter) holds, for 575 files with an entry or a native dependency, the entry lines and the native answer. `TestGodotScenesAgreeWithEngine` replays it and reads the same 1,941 definite edges and 0 unknowns.

## Not measured

- No graded entry was missing, outside the project, without a path or moved by its `uid`. Only the unit tests cover those unknowns.
- Godot 3 files.
- Binary `.scn` and `.res` files. They are named as not read.
- Loading by script and dependencies through `.import` files. Neither is claimed.
