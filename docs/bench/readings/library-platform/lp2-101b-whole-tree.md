# LP2-101b: reading this repository whole by default

Read on 2026-12-24 at 3541f9ae1 against its parent, on a clean clone of this repository (15,518 tracked files). The
machine has 10 cores and 16 GB and ran other work at the same time, so the bar on time is judged on CPU time too. The
changed file was `pkg/lang/view/links.go`. The old reader got the new limits as flags, so both read the same files.

| Verb | Wall | CPU | Peak memory |
| --- | --- | --- | --- |
| `affected`, old reader | 404 s | 229 s | 2,266 MiB |
| `affected`, new reader | 33 s | 23 s | 2,207 MiB |
| `links` | 105 s | 96 s | 1,023 MiB |
| `inventory` | 110 s | 103 s | 1,107 MiB |
| `closure -reverse -go-packages` | 3 s | 1 s | 63 MiB |

The bar is met. The `affected` outputs are byte-equal (6,956,305 bytes). No verb lists an inventory, file, byte or time
limit for the tree, each stays under 4 GiB, and `affected` takes about a tenth of its old time.

Five files are still not read. Each is larger than the 2 MiB limit for one file, and each is listed with
`file-byte-limit`. That limit did not change here.

`links` and `inventory` ran beside each other and beside `affected`, so their times are upper bounds.
