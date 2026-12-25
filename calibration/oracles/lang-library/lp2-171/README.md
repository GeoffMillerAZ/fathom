# Task and job deltas against libyaml

`oracle.rb` reads Taskfiles and workflows with Ruby's Psych (libyaml) and prints the name and lines of every task
and job. `grade.py` seeds edits from those marks over the projects of `subjects.json` and compares what
`fathom-lang delta` lists with what was edited.

    python3 -I grade.py CORPUS FATHOM_LANG OUT.jsonl

`recorded.jsonl` holds one row per edit. `TestDeltaTaskAndJobBlocksAgreeWithSeededEdits` runs offline on
hand-written files.
