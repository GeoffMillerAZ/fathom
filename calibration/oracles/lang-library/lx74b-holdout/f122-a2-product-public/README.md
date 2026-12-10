# LX-74b one-shot product adapter, public source

Status: source and synthetic Python controls only. No held source, pin lookup,
Go build, SDK run, or campaign was performed here.

The adapter calls only `lang.New(cue.Option())` and `Reader.Extract`. It supplies
no native truth. `campaign.py` consumes the native-only `f122-a2-public` schema:
`frozen/sources.ndjson`, `frozen/freeze.json`, `wire/lsp.ndjson`,
`wire/native-capture.json`, `NATIVE-FLOORS.json`,
`NATIVE-ARTIFACT-SHA256.json`, `NATIVE-FINAL.json`,
`NATIVE-FINAL-ARTIFACT-SHA256.json`, `NATIVE-SOURCE-STATUS.ndjson`,
`T71-DIAGNOSIS.json`, and the frozen r3 A2/A3/A4 witness files under
`t61-proof/`. The final manifest must retain the prior 32 artifact hashes
exactly and add only the final receipt and corrected near-miss log. The public
T71 continuation manifest, both final receipts and the corrected log are
checked against their pinned SHA-256 values. The original floor had one
historical unpaid `near_miss_floor` verifier stage; the final bound receipt
supersedes only that verifier. All five native bars and six other stages must
remain complete. The status file has one row for each of the 852 frozen
slots and fixes each native cause. The T71 diagnosis binds the source-set
digest and exactly three source IDs, SHA-256 hashes and `parse` classes. Both
are native inputs, not product classifications. Natural incomplete cases stay
distinct from A4 seeds. The grader checks the native H3 observed share and
the T71 `B/3` lower bound as exact rational values against the final
`t71_admission` receipt, including its `bar_met` and component counts. If the
prior floor also contains that value, the two must match. Its two T71 file
SHA-256 fields must match the manifest-bound files.

All commands below are **for the independent operator after release**, inside a
private mode-0700 custody root. Run `prepare` only after verifying the updated
T71 native preflight and its artifact manifest. Keep all raw requests, results,
stderr, and failure detail inside that root. Outside custody publish aggregate
counts, issue classes and custody digests only.

```sh
python3.13 campaign.py prepare "$CUSTODY" "$CUSTODY/T71-DIAGNOSIS.json"
# Build product_adapter.go against exact LAND-170 6304a2131145cc9a0406c2ead68f0b97222517dc
# in that module, with GOWORK=off and go build -buildvcs=false; record module
# tree, adapter source and binary hashes before release. Do not use a VCS stamp
# from an enclosing checkout as product provenance (T57-R2/R3).
python3.13 campaign.py run "$CUSTODY" "$PRODUCT_BINARY" "$CUSTODY/BUILD-BINDING.json" "$CUSTODY/T71-DIAGNOSIS.json"
python3.13 campaign.py grade "$CUSTODY" "$CUSTODY/T71-DIAGNOSIS.json"
```

`BUILD-BINDING.json` contains exactly `land_commit` (the LAND-170 commit above),
`land_tree` (`57e6c1899e3ba1b1bcd69bfb81363d1254ed764d`),
`adapter_source_sha256`, `binary_sha256`, `buildvcs: false`, and `gowork: "off"`.
The independent reviewer verifies the actual clean source tree and build log;
the receipt alone does not prove its own provenance.

`prepare` writes exclusive private mode-0600 files and binds the exact native
artifact manifest, adapter and grader sources, diagnosis, request bytes and
IDs. Requests cover every original selected slot, both sides
of each frozen A2/A3 witness and all 40 frozen A4 seeds, with unique IDs and
tracked sibling paths. `run` creates a mode-0600 exclusive marker before the
single batch SDK process and leaves it on any failure. It refuses changed
inputs or binary bytes. `grade` rejects empty, duplicate, missing or extra
events and compares native spans, hashes and coordinates in both directions;
A2 pair sides, A3 complete facts, A4 whole-file and package/import withholding,
and A5 physical sites. It checks the exact native skip reason and empty evidence,
the cue dialect on active symbols, absent context, and zero body token counts.
The aggregate A5 table reports native A1 nodes admitted or mismatched (including
wrong coordinates), frozen distinct A2 physical sites, passing sites and pair
mismatches. A reader mismatch never reduces native site supply. Shapes below
30 are explicitly `not graded`; product-only extras stay separate.
No A6 incumbent-output comparison is made. The exclusive mode-0600
`PRODUCT-ISSUES.jsonl` holds bounded case IDs and classes without paths or
source. Its counts conserve exactly into aggregate `PRODUCT-GRADE.json`, which
also refuses overwrite. `issues` must be empty
for a PASS; the H3 lower bound must be at least 70 percent. Neither condition
is inferred from native supply alone.

Public controls: `python3.13 -m unittest discover -s . -p test_campaign.py -v`.
They exercise the single process restriction, exclusive marker, empty/missing/
duplicate events, wrong skip reason, evidence leaked despite skip, wrong A4
withholding and spans, case conservation, completed-grade guard, and omitted
native artifact without invoking Go.
