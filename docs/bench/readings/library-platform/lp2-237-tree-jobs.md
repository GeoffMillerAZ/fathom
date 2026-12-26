LP2-237 verdict: PASS

# Parsing a whole tree with several children

On prometheus the median of three `find` runs with four jobs is 0.396 of the median with one, on a quiet machine. The bar is 0.5. The outputs are byte equal in every case below. The first reading, on a busy machine, missed the bar at 0.56.

## Second reading

Taken once on 2026-12-25 with the reader at bead1857b, on the machine of the first reading. No other work ran, and the one-minute load was 2.5 to 3.0 of 10 cores. One run of each kind filled the file cache and was not counted. The question is the one below, `find -deadline 10m New`, 1 job and 4 jobs in turn.

| Run | 1 job | 4 jobs |
|---|---|---|
| not counted | 12.75 s | 5.02 s |
| 1 | 12.70 s | 5.05 s |
| 2 | 12.77 s | 5.09 s |
| 3 | 12.76 s | 4.96 s |
| median | 12.76 s | 5.05 s |

All eight answers are the same 270,612 bytes. Each run exits 1, since the tree holds files `find` lists as not read. The children together held at most 1,845,728 KiB with four jobs and 687,872 KiB with one, sampled every 0.2 s.

## Trees

| Tree | Commit | Tracked files |
|---|---|---|
| prometheus/prometheus | 9ec59baffb547e24f1468a53eb82901e58feabd8 | 1,542 |
| prometheus/client_golang | 8179a560819f2c64ef6ade70e6ae4c73aecaca3c | 207 |
| prometheus-operator/kube-prometheus | 54a465834112664de359c82a1c5d117a580dc97e | 323 |

## Equal output

`find` (every symbol, `-max 10000000 '*'`) and `links` ran with 1, 2 and 4 jobs under `-deadline 10m`. Each ran four times: no limit, `-max-files 100`, `-max-bytes 1MiB`, and one added file that ends its child. In all 24 combinations of tree, command and case the exit code and the output bytes were the same for every job count. In the first three cases they also match the binary built from the parent commit. The last case used the test binary, which ends the child at the added file. It has no parent commit comparison.

## First reading, time and memory

`find -deadline 10m New` on prometheus, the runs taken in turn (1 job, 4 jobs, parent commit). The machine has 10 cores and 16 GiB. Its one-minute load stayed between 17 and 20 from other work, so it was busy.

| Run | 1 job | 4 jobs | parent commit, in process |
|---|---|---|---|
| 1 | 11.66 s | 6.52 s | 11.33 s |
| 2 | 11.22 s | 5.60 s | 13.51 s |
| 3 | 12.33 s | 10.86 s | 22.46 s |
| median | 11.66 s | 6.52 s | 13.51 s |

Four jobs over one job is 0.56. Peak resident memory of all children, summed and sampled every 0.2 s, was 1,873,040 KiB with four jobs and 635,792 KiB with one.

## Not measured

The tree of 13,595 files that the row names.
