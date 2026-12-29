# LX-54t supervised grammar memory

LX-54t verdict: OPEN

The second registered refusal triggered LX-54q's revisit. ADR-122 keeps the
default at 64 MiB. The local tests exercise the six command paths, a real
allocator grow, refusal before startup, a separate child's reply and exit,
and a default read after a raised completion in the same cache directory.
The tests of child exit inject the recycle decision. The engine separately
tests the hard backstop count.

On Darwin arm64, `fathom-lang extract -root DIR -module-memory SIZE FILE`
reported the following on 2026-12-28. The process status alone is insufficient
because an incomplete file can exit 0.

| Source | Bytes | 64 MiB | 256 MiB |
| --- | ---: | --- | --- |
| Black `profiling/dict_huge.py` at the public LP2-124 revision `8a737e727ac5` | 1,118,824 | module-memory-limit | complete, module and config |
| Synthetic TypeScript array of 58,000 objects | 1,624,025 | module-memory-limit | read-deadline |
| Synthetic TypeScript with 3,255 type aliases, 19 properties per alias | 898,380 | module-memory-limit | read-deadline |

Black SHA-256 was `ca5c11cb9560f16b89a8b8e49460e04cda8e9bbbe77eb1b7b574f26d446ab381`.
Its path and size match the second registered refusal. The historical reading
does not identify the original commit. The synthetic inputs hit the unchanged
30-second read deadline during concurrent corpus runs. On a second run at lower host load, the same type declarations completed
with 65,101 symbols. The 1,624,025-byte array still reached the deadline.
These stress controls cannot stand in for
the 830,435-byte TypeScript input in LX-54q, which is unidentified in the public
reading. No held source was used. A higher memory cap cannot guarantee a
complete read within the time budget.
