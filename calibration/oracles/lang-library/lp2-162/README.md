# Tool document ranges against libyaml

`oracle.rb` reads YAML and JSON files with Ruby's Psych (libyaml) and prints first and last lines. `grade.py`
compares them with every Taskfile, Kustomize and `package.json` symbol of `fathom-lang extract` over the projects
of `subjects.json`.

    python3 -I grade.py CORPUS FATHOM_LANG OUT.jsonl

`recorded.jsonl` holds one row per project, before and after the change. `TestToolDocumentRangesAgreeWithLibyaml`
replays `oracle.rb` offline on the fixtures of `internal/extractor/testdata/lp2-162`.
