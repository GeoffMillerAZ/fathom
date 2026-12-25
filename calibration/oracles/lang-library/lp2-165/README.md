# Helm symbol ranges against libyaml

`oracle.rb` reads `values.yaml` and `Chart.yaml` with Ruby's Psych (libyaml) and prints the first and last line of
every values key, chart and dependency. `grade.py` compares them with `fathom-lang extract` over the projects of
`subjects.json`, matched by name and first line.

    python3 -I grade.py CORPUS FATHOM_LANG OUT.jsonl

`recorded.jsonl` holds one row per project. `TestHelmRangesAgreeWithLibyaml` replays `oracle.rb` offline on the
fixtures of `internal/extractor/testdata/lp2-165`.
