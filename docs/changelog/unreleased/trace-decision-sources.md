### Breaking

- Trace exports can replace legacy decision inputs with repeatable `--decision-source` paths, pinned in `readings.json` and re-read at the pack's commit; explicit mode recognizes exact project ADR forms without inventing invariant IDs. Verify these packs with an updated binary; omitted-flag exports retain legacy sources, grammar and bytes (migration: `docs/upgrades/0.27.0-trace-decision-sources.md`).
