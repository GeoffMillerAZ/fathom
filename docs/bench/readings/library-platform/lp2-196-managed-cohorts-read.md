LP2-196 verdict: PASS

# Which Java and C# releases are proven

`dialects -json` reads `cohort_state` `proven` for Java and C#.

- Java: 8 of 8 ranges proven, releases 10 to 25 as listed in the table.
- C#: 7 of 7 ranges proven, releases 8 to 14.
- Constructs: 22 of 22 pass (1.000).

`TestManagedCohortsReadWhole` replays the recorded compiler answers with no toolchain. It reads each fixture again.

The per cohort counts, the judges and the limits are in
`docs/bench/readings/language-bringup/lp2-196-managed-cohorts.md`.
