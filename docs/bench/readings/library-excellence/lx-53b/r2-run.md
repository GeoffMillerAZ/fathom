# LX-53b T87 R7/R11 replay setup

From any working directory inside a clean checkout of the instrument commit:

```sh
export LX53B_SPECIALIZED_SITES="$PWD/workspace/tmp/t87-private/r2-specialized-kind-sites.json"
python3 docs/bench/readings/library-excellence/lx-53b/prepare.py
node docs/bench/readings/library-excellence/lx-53b/measure.cjs
```

`prepare.py` resolves the checkout root from its tracked path. It reads only the three adjacent `r2-*.json` selection manifests, verifies every selected-path count and digest, fetches each source at its recorded commit, and copies the operator-held T83 specialized-kind input into ignored `workspace/tmp/t76/r2-specialized-kind-sites.json`. It verifies its SHA-256 `930f2c00259ba6e34ccc836491c4a1894dda297ce276eaed275e3c2296c531d7` and the source P4 digest before writing `workspace/tmp/t76/pools/manifest.json`, which also binds that input digest. The manifest contains the LX-6, T66, JavaScript, and JSX cohorts with their pinned source commits and roots. `measure.cjs` consumes that manifest directly; it does not assemble pools from nested lane artifacts.

The setup builds `fathom-lang` from reader commit `1f873a9ccd2cfe3bafeeb1e463a1dd6f5e8878a8` in `workspace/tmp/t76/source`. It builds the tracked `ts-errors.go` scanner from the instrument checkout. It downloads the TypeScript 6.0.3 npm tarball and verifies the SRI in `r2-primary-pins.json` before extraction. The pinned runtime requires Node v26.12.0, plus Git, Go, npm, and Python 3. `prepare.py` fails before tool provisioning if the Node version differs. On macOS arm64, the official Node archive is `node-v26.12.0-darwin-arm64.tar.gz` with SHA-256 `2a154d4a5458930e0a2d6a1ecf64eddf5a2b3e1c13636b609c2ecb042e8c4553` from `https://nodejs.org/dist/v26.12.0/SHASUMS256.txt`; unpack it under ignored `workspace/` and put its `bin` directory first on `PATH`. The output and downloaded source trees are under the repository's ignored `workspace/` tree.

Optional environment overrides are `LX53B_CONFIG_DIR`, `LX53B_ARTIFACTS_DIR`, `LX53B_RUNTIME_DIR`, `LX53B_OUT_DIR`, `LX53B_SOURCE_REPO`, and `LX53B_SPECIALIZED_SITES`. The 90 raw pool/file/name/span rows stay in the operator-held ignored input and are never checked in or relayed. They change locations only; the manifests, commit pins, path digests, and TypeScript package integrity remain checked. The clean-checkout control uses the same prepare-to-manifest-to-measure path with a one-file pinned local source fixture and test shims for the reader and scanner.

The K1 comparator reads only the custody input’s 90 same-name JSHook/JSClassComponent P4 sites accepted by T83, keyed by pool, file and name, and requires the native name to exist. The stage instrument intentionally reports `other` for every absent row in this reading. It does not infer S5 until emitted and native spans are proven against identical source bytes and one coordinate system.

## T87 R3 aggregate record

The tracked aggregate is `t87-r3-census.json`. It records 28 cohorts and 9,382 file memberships; the historical K1 result is 519 names in 1,031 memberships. R7 records 148 absent memberships collapsed to 81 unique file/name rows, all `other`; no S5 stage is assigned. The same-line reader evidence does not establish a comparable span or a stage. The full replay, selection manifest, assembled pool manifest, runtime, source reader, scanner, stage receipt and custody input are bound by digest in the aggregate. The custody input SHA-256 is `930f2c00259ba6e34ccc836491c4a1894dda297ce276eaed275e3c2296c531d7`; the input remains outside the tracked tree.

The three published TypeScript metrics have bounded missing provenance. No before/after is claimed:

| Metric | Published | C2 bound |
|---|---:|---|
| `record_agreement_files` | 1,216/1,224 | Missing per-file agreement results keyed to the 83 affected LX-6 memberships. |
| `fingerprint_eligible_symbols` | 3,627/16,762 | Missing per-symbol eligibility and grade joined to affected file memberships. |
| `range_agreement` | 3,678/3,710 | Missing file-to-range identity for eligible definitions. |

These are the accepted C2 limits, not regraded outcomes. The tracked aggregate contains cohort-level counts only; per-file and case rows remain in custody.
