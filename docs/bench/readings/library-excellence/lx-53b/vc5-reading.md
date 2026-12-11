# LX-53b V-C5 test-only reading

Reader commit: `aad3518c1f2c6a27833525ff31057328ef4e7c0a`.

Frozen input: T83 manifest `a164715ffa0ce0d33acf088607f608ffa23b84a7673158460383a043996eed09`. The replay verified all 9,382 TypeScript-family source digests against the count receipt. Count instrument SHA-256: `4dcac4ee43ad6efa2491b1ad7faf2d552cb8ffdeee0236bd3c5018a88e496426`; per-membership receipt SHA-256: `f6d2b3b94e579f82f517c1056a7a2a1f7b20290e3b0b5d076535c50206033941`.

All 203 flagged TypeScript-family memberships returned a `JSModule` answer on a line not held by another declaration. Every recorded module span was line 1 through that file's last line, with zero span mismatches. The public aggregate-only machine-readable record is `vc5-aggregate.json`; individual membership rows, source paths and per-file digests remain in lane custody.

Largest TypeScript pool: `LX-54/T66/mikro-orm`, pin `0b67de86038ebf519f3fd8521f70d07bdbd5390e`, 2,136 files, path digest `342367a5224286619fc8454aedd84d91f471421b229900de9698ce8a75041f5d`. Its 2,121 unflagged files yielded 341,910 `found`, 0 `unknown`, and 0 `none` line answers. Across 9,382 TypeScript-family files, one file lacked a module symbol spanning the complete file. The generated Kysely membership identified by F167-R5 is that one file: the direct replay returned no module symbol. Its frozen N-C count is zero, so it is outside the 203 flagged memberships and the 86 lost-name memberships. The current reader skips that exact generated source before parsing. For the largest pool’s 2,121 unflagged files, the recorded line results are 341,910 `found`, 0 `unknown`, and 0 `none`; no zero-`none` claim is made for other unflagged pools.

Replay instrument: `vc5-instrument.go.txt`. It asserts the reader commit, count receipt membership/source digests and largest-pool path digest. Replay command: `GOWORK=off go run ./workspace/tmp/lx53b-vc5` from the clean baseline checkout, with `FATHOM_LX53B_VC5_ROOT` set to the lane repo root. The original count instrument is included byte-for-byte as `t92-count-instrument.go.txt`.

V-C5 is test-only. It changes no product code and gates nothing. Its replay instrument and the T92 count instrument are included byte-for-byte in this records delivery. Per-membership receipts remain in lane custody by digest.
