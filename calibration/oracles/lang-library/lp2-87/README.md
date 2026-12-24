# YAML symbol ends against libyaml

`oracle.rb` reads YAML files with Ruby's Psych (libyaml) and prints last lines by start line. `grade.py` compares
them with every GitHub Actions and Compose symbol of `fathom-lang extract` over the projects of `subjects.json`.

    python3 -I grade.py CORPUS FATHOM_LANG OUT.jsonl

`recorded.jsonl` holds one row per project, before and after the change. `TestYAMLSymbolRangesAgreeWithLibyaml`
replays `oracle.rb` offline on the fixtures of `internal/extractor/testdata/lp2-87`.
