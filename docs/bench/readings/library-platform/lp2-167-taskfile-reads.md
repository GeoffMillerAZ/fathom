# LP2-167: every literal entry of three Taskfile projects

Each literal `sources` or `dotenv` entry (no `*?[{$`) in every file with a Taskfile name, against the `reads` rows of `links -family taskfile` at the same file and line. Entries are listed with `yq`, and the line is the first one at or after its answer that holds the entry. A status is that of the rows at that line, which can include rows of another entry on the line. The check does not say a target is right.

| project | commit | literal entries | without a row | on a line with another literal | files yq did not read |
|---|---|---|---|---|---|
| go-task/task | 8de77aa19d57a0640e9e7117d436d9639f37ba01 | 61 | 0 | 2 | 0 |
| wailsapp/wails | d2b62f97cdadc1b4ed15dd63defbbec4853eff14 | 86 | 0 | 0 | 0 |
| charmbracelet/crush | 12484e5156d24448185dc99647e51c29aea3d1b2 | 4 | 0 | 0 | 0 |

## Misses against the bar

There is one link per matched file and task. A literal whose file a later `exclude` drops has no row. A literal that repeats a name, or names a file another literal of the task names, has no row of its own. Absent literals on one line share one row. The two counts above bound these in the three projects.

## Positions

### go-task/task

- `Taskfile.yml`: 32 linked, 48 linked, 94 linked, 95 linked, 103 linked, 104 linked, 113 linked
- `testdata/checksum/Taskfile.yml`: 19 linked, 28 linked
- `testdata/cmds_vars/Taskfile.yml`: 6 linked, 13 linked
- `testdata/dotenv/default/Taskfile.yml`: 3 linked
- `testdata/dotenv/include1/Taskfile.yml`: 3 linked
- `testdata/dotenv/missing_env/Taskfile.yml`: 3 unknown
- `testdata/dotenv/parse_error/Taskfile.yml`: 3 linked
- `testdata/dotenv_task/default/Taskfile.yml`: 8 linked, 13 linked
- `testdata/dry_checksum/Taskfile.yml`: 8 linked
- `testdata/for/cmds/Taskfile.yml`: 57 linked, 58 linked
- `testdata/for/deps/Taskfile.yml`: 54 linked, 55 linked
- `testdata/generates/Taskfile.yml`: 17 unmatched, 30 unmatched, 50 unmatched
- `testdata/list_json_dir/Taskfile.yml`: 6 linked, 13 linked
- `testdata/method_invalid/Taskfile.yml`: 9 linked
- `testdata/method_taskfile_none/Taskfile.yml`: 10 linked
- `testdata/method_taskfile_timestamp/Taskfile.yml`: 10 linked
- `testdata/override/Taskfile.yml`: 9 linked
- `testdata/status/Taskfile.yml`: 8 unmatched, 16 unmatched, 25 unmatched
- `testdata/status_vars/Taskfile.yml`: 6 linked, 13 linked
- `testdata/timestamp/Taskfile.yml`: 8 linked
- `testdata/var_inheritance/v3/entrypoint-global-dotenv/Taskfile.yml`: 5 linked
- `testdata/var_inheritance/v3/entrypoint-global-vars/Taskfile.yml`: 5 linked
- `testdata/var_inheritance/v3/entrypoint-task-call-dotenv/Taskfile.yml`: 5 linked, 14 linked, 22 linked
- `testdata/var_inheritance/v3/entrypoint-task-call-task-vars/Taskfile.yml`: 5 linked, 14 linked
- `testdata/var_inheritance/v3/entrypoint-task-call-vars/Taskfile.yml`: 5 linked, 14 linked
- `testdata/var_inheritance/v3/entrypoint-task-dotenv/Taskfile.yml`: 5 linked, 14 linked
- `testdata/var_inheritance/v3/entrypoint-task-vars/Taskfile.yml`: 5 linked, 14 linked
- `testdata/var_inheritance/v3/included-global-vars/Taskfile.yml`: 5 linked
- `testdata/var_inheritance/v3/included-task-call-dotenv/Taskfile.yml`: 5 linked
- `testdata/var_inheritance/v3/included-task-call-task-vars/Taskfile.yml`: 5 linked
- `testdata/var_inheritance/v3/included-task-call-vars/Taskfile.yml`: 5 linked
- `testdata/var_inheritance/v3/included-task-dotenv/Taskfile.yml`: 5 linked
- `testdata/var_inheritance/v3/included-task-vars/Taskfile.yml`: 5 linked
- `testdata/var_inheritance/v3/included-task/Taskfile.yml`: 5 linked
- `testdata/vars/Taskfile.yml`: 3 linked
- `website/Taskfile.yml`: 12 linked, 13 linked

### wailsapp/wails

- `v3/examples/android/build/Taskfile.yml`: 14 linked, 15 linked, 50 linked, 84 linked, 85 linked, 95 linked
- `v3/examples/android/build/android/Taskfile.yml`: 240 linked, 241 linked
- `v3/examples/badge-custom/build/Taskfile.yml`: 14 linked, 15 unmatched, 57 unmatched, 58 unmatched, 68 linked
- `v3/examples/badge/build/Taskfile.yml`: 14 linked, 15 unmatched, 57 unmatched, 58 unmatched, 68 linked
- `v3/examples/custom-protocol-example/build/Taskfile.yml`: 14 linked, 15 linked, 56 unmatched, 57 unmatched, 67 linked
- `v3/examples/dev/Taskfile.yml`: 18 linked, 19 linked, 91 linked
- `v3/examples/dock/build/Taskfile.yml`: 14 linked, 15 linked, 57 unmatched, 58 unmatched, 68 linked
- `v3/examples/ios/build/Taskfile.yml`: 14 linked, 15 linked, 50 linked, 84 linked, 85 linked, 95 linked
- `v3/examples/ios/build/ios/Taskfile.yml`: 238 linked, 239 linked, 298 linked, 309 linked, 310 linked
- `v3/examples/mac-window-tabs/build/Taskfile.yml`: 22 linked, 23 unmatched, 57 unmatched, 100 linked, 101 linked, 111 linked, 112 unmatched
- `v3/examples/mobile/build/Taskfile.yml`: 14 linked, 15 linked, 50 unmatched, 84 linked, 85 linked, 95 linked
- `v3/examples/mobile/build/android/Taskfile.yml`: 238 linked, 250 linked, 251 linked
- `v3/examples/mobile/build/ios/Taskfile.yml`: 242 linked, 243 linked, 302 linked, 313 linked, 314 linked
- `v3/examples/notifications/build/Taskfile.yml`: 14 linked, 15 linked, 57 unmatched, 58 unmatched, 68 linked
- `v3/examples/server/Taskfile.yml`: 27 linked
- `v3/internal/commands/_build_assets_fluidui/ios/Taskfile.yml`: 242 unmatched, 243 unmatched, 302 unmatched, 313 unmatched, 314 unmatched
- `v3/internal/commands/build_assets/android/Taskfile.yml`: 252 unmatched, 264 unmatched, 265 unmatched
- `v3/internal/commands/build_assets/ios/Taskfile.yml`: 211 unmatched, 212 unmatched, 271 unmatched, 282 unmatched, 283 unmatched
- `v3/internal/generator/Taskfile.yaml`: 50 linked
- `v3/internal/runtime/Taskfile.yaml`: 13 linked
- `website/Taskfile.yml`: 12 linked, 13 linked

### charmbracelet/crush

- `Taskfile.yaml`: 51 linked, 54 linked, 128 linked, 131 linked
