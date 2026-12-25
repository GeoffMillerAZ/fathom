# Manifest deltas against libyaml and hclsyntax

`oracle.rb` reads Kubernetes YAML with Ruby's Psych (libyaml) and prints the identity and lines of every resource.
The `hcl` command prints the same for Terraform from the hclsyntax block ranges. `grade.py` seeds edits from those
marks over the projects of `subjects.json`. It takes only files that `fathom-lang` reads as the dialect being graded. It compares what `fathom-lang delta` lists with what was edited.

    go build -o HCL_ORACLE ./calibration/oracles/lang-library/lp2-172/hcl
    python3 -I grade.py CORPUS FATHOM_LANG HCL_ORACLE OUT.jsonl

`recorded.jsonl` holds one row per edit. `TestDeltaManifestBlocksAgreeWithSeededEdits` runs offline on
hand-written files.
