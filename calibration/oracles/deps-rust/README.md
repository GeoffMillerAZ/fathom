# deps-rust: LX-14 native oracles for the Rust dependency reader

Opt-in instruments only; the library never runs a tool (T1). `pins.json` pins the development pool (ruling
D4). Clone each subject into a scratch directory outside the repository at its pinned commit, and copy it again
for each oracle run so no subject file is written.

Toolchain (O4): install 1.98.1 by explicit version into a scratch `RUSTUP_HOME`
(`rustup toolchain install 1.98.1 --profile minimal`) and set `RUSTUP_TOOLCHAIN=1.98.1` and an isolated
`CARGO_HOME` for every run. That overrides a subject's `rust-toolchain.toml`.

    oracle.py metadata <copy> <copy>-nodeps.json --no-deps        # roots (cargo metadata --no-deps)
    oracle.py depinfo  <copy> <copy>-nodeps.json <copy>-depinfo.json   # O2: rustc --emit=dep-info per root
    oracle.py metadata <copy> <copy>-meta.json                     # O1: cargo fetch --locked, then metadata --locked --offline --all-features
    oracle.py grade    <reader.jsonl> <name> <copy>-depinfo.json [<copy>-meta.json]

`metadata` refuses to finish when `Cargo.lock` changed. `depinfo` runs each crate root twice (plain, and with
`--cfg test` plus every feature) with no build script and no externs, and unions the module file sets: dep-info
is written after expansion even when extern paths fail. The reader JSONL holds `{"repo": name, "f": FileDeps}`
per line, read with `TrustUnmeasured("rust")`.

`TestRustClosedListProbe` in `pkg/lang/deps` is the O3 probe: `FATHOM_LX14_RUSTC=<rustc 1.98.1> go test
./pkg/lang/deps -run TestRustClosedListProbe`.
