# LX-42 Git-only supply instruments

The registered `../pairs.tsv` records the original 40 pairs per repository. The count extends that
first-parent selection to 2,000 and derives `../f205-pairs.tsv` from the resulting ordered receipts.
These Python tools read Git metadata and exact candidate sizes. They run independently of treedelta.

Copy the Python files and the original `pairs.tsv` into an ignored scratch directory under
`workspace/tmp/`. Check the F205 disk floor before each step. Run `python3 acquire.py` for shallow
blob-free exact-pin acquisition. To reuse the local Fathom object store, set `LX42_FATHOM_OBJECTS`
to the absolute Git objects directory. Otherwise acquisition uses the registered public URL.
Deepen the clap pin from 2,400 to 8,000 with the same blob filter before the extended pass.
The original acquisition recorded in the reading used a workstation-local object store for Fathom.
The retained acquisition script makes that object store optional and configurable.

In scratch, run `python3 run_all.py --control`, `python3 fixture_control.py`,
`python3 run_all.py` and `python3 check_proxy.py > check-proxy.log`. Save control and extended
transcripts as `controls-r2.log` and `count-r2.log` to reproduce the reporting inputs.
The only object reads beyond commit and tree metadata are exact candidate blob-size lookups.
The count's entry and file proxy does not estimate total bytes or elapsed time.

Copy the committed `g7-evidence.sha256` to `evidence.sha256` in the count scratch directory.
It binds the original command receipts, controls and per-repository pair receipts. Run
`python3 pool.py . f205-pairs.tsv capped.json` there. The pool selector verifies the registered
manifest and each of the 27 per-repository pair receipt hashes against the archived manifest.
Acquisition receipts contain host-specific free-space observations. The pool does not use those
observations as input. Compare the output pair file with the committed `../f205-pairs.tsv`.
