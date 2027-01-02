LX-49a verdict: PASS

# LX-49a · Token-identical Go bodies in SQLite

T40 scopes Q14 to Go and sets the threshold at 50 normalized body tokens
before counting. Q14 emits one row per member in each group of two or more
symbols. Each member carries its stable export position, body fingerprint,
token count, group size and `lower_bound`. Whether repeated code should be
removed is the reader's judgment.

## C8 before build

Base `5a6718bb1`, Go `1.27.3`. The population is every regular tracked
`.go` blob in each pinned commit, including tests and generated Go. A
pooled group uses all members of a fingerprint across selections; each
selection has its own path prefix. A native `go/ast` parse locates each
body by raw declaration offsets. The standard Go scanner records token
kinds and literals after LX-54a normalization. The scanner drops comments
and normalizes and discards separators according to LX-54a's rule.
The comparison uses the full token sequence for every member and checks
for missing bodies and identical streams split across fingerprints.

| Population | Files | Body facts | 20 tokens groups / members | 50 tokens groups / members | 100 tokens groups / members |
|---|---:|---:|---:|---:|---:|
| Cobra | 36 | 665 | 2 / 4 | 0 / 0 | 0 / 0 |
| CLI | 737 | 5,550 | 40 / 86 | 11 / 24 | 5 / 10 |
| Prometheus | 618 | 10,795 | 105 / 311 | 37 / 113 | 14 / 28 |
| **First pooled reading** | **1,391** | **17,010** | **154 / 417** | **49 / 139** | **19 / 38** |
| HashiCorp Raft | 65 | 950 | 0 / 0 | 0 / 0 | 0 / 0 |
| NATS Server | 258 | 13,423 | 43 / 101 | 17 / 37 | 5 / 11 |
| Pebble | 647 | 9,919 | 48 / 123 | 11 / 22 | 3 / 6 |
| etcd Raft | 89 | 1,144 | 10 / 25 | 0 / 0 | 0 / 0 |
| Caddy | 389 | 4,204 | 23 / 63 | 8 / 16 | 5 / 10 |
| etcd | 1,100 | 12,002 | 37 / 103 | 11 / 22 | 4 / 8 |
| **Enlarged pooled reading** | **3,939** | **58,652** | **322 / 857** | **101 / 246** | **37 / 75** |

The first reading stopped below the 100-group floor, with zero differing
groups. The enlargement was registered before grading, using the four
spent [LX-54 holdout pins](../../../../calibration/bench/tools/lx54-b2/holdout-pins.json)
([second set](../../../../calibration/bench/tools/lx54-b2/holdout2-pins.json))
and two [Go dependency holdout pins](../../../../calibration/oracles/dep-coverage/god_holdout_pins.json).
The initial three selections are the [LX-54 development pins](lx-54-fingerprints.md#count-before-build).
At 50 or more tokens the enlarged reading has 101 groups against the floor
of 100, zero groups with different token streams and zero identical native
streams split across hashes. All 3,939 Go files were read with no reported
read failure or skip. 58,652 of the 84,131 emitted symbols carried a body
fingerprint.

C8 receipt SHA-256:
- First reading `815c4aafdca30783698e16b13ef1a08fbb2a36f91038f830cdd2ec205af73790`
- Enlarged reading `c15a1e380e8db9a7c6a434b35000c3ad6da68123661a752fc826105432fb5ea2`
- Enlarged preregistration `9551721caf1e3c7d8e05b9c3c873e79ae31be08655867bc7fa8e2e3887d616f3`

## SQL replay and scope

The row count comes from the same normalized stream the Go reader hashes
and follows its symbol through sorting. The supervised and in-process
extracts supply the same fields. The body count is optional in rows v2
and is carried only in the row export. Older body rows without counts stay out of Q14 and make any remaining answer a lower bound. The scope also
inherits read failures and stops from the loaded file rows. Q14 withholds
answers on conflicting row identities. Files outside the export and
symbols without a body fact are outside its population.

The shipped kit ran on SQLite 3.53.2 via the repository's
`modernc.org/sqlite` v1.52.0 pin. All 58,652 exported body counts matched
the independent scanner. Q14 matched all 101 expected groups and 246
members by path, sorted position, fingerprint, token count and group size.
Zero mismatches. The gate fixture checks the 49/50 boundary, distinct
positions with a repeated key, repeated and conflicting row IDs,
legacy counts, non-Go inputs, and incomplete reads.

The original reading covered SQLite. The [LX-49 engine replay](lx-49-sql-kit.md#engine-replay-2027-01-01)
pins the DuckDB CLI and checks Q14 against Go groupings on the CLI and
Prometheus development pins. Its scope is smaller than this scanner
comparison. The remaining queries and prerequisite readings stay in LX-49.
