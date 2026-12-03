# LX-5a native Go node replay

The population is the same last 200 Go-touching commits and first-parent
file snapshots at the pin used by the first LX-5a replay. Git identifies
file revisions and reads blobs. The comparison uses the Go compiler's
parser and physical syntax-node byte spans. It recomputes normalized token
sequences independently of the shipped fingerprint values.

```sh
python3 calibration/oracles/lang-library/lx5-delta/history.py   --repo "$PWD" --pin df1d8001b244ef02dac3e0475ee2917c40529de0 > "$SCRATCH/history.jsonl"
go build -o "$SCRATCH/lx5-delta" ./calibration/oracles/lang-library/lx5-delta
"$SCRATCH/lx5-delta" < "$SCRATCH/history.jsonl" > "$SCRATCH/reading.jsonl"
```

Each emitted entry must agree with the independent identity, occurrence,
kind and both applicable physical spans. Every native admitted change
must be present. Equal normalized tokens are counted without a change
entry. The native population and exact residual counts must both agree
with the door. Known file skips are graded separately as partial reads.
The parser and replay read only the source snapshots supplied to them.
