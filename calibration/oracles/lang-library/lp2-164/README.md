# Kubernetes ranges against libyaml

`oracle.rb` reads YAML files with Ruby's Psych (libyaml) and prints first and last lines. `grade.py` compares
them with every resource, container and fact key of `fathom-lang extract` over the projects of `subjects.json`.

    python3 -I grade.py CORPUS FATHOM_LANG OUT.jsonl

`recorded.jsonl` holds one row per project. `TestKubernetesRangesAgreeWithLibyaml` replays `oracle.rb` offline on
the fixtures of `internal/extractor/testdata/lp2-164`.

The LX-28 replay in `lx-28.jsonl` uses a fresh output file. It matches fact keys by field path and the
key's own line range. Separate counts retain symbols in refused streams and embedded Grafana payloads.
