LX-73h verdict: PASS on the nine development pins.

# Certified Go dependency kinds in graph walks

The graph views no longer add a dependency unknown as a stopper when
`complete_kinds` covers every followed dependency kind. Go package
membership can leave a read's import and embed arcs fully known. The
default follows `build-input` too, so it keeps those Go membership stops.

The F120 replay covered 8,078 Go file starts with `-deps-kinds import,embed`.
Complete starts rose from 1,192 to 1,733. All 541 gains matched the
preregistered set with SHA-256
`fb68d6460fbd2861e877cb5110fd82bf6e8559da45a61da2a4205c5da5708fef`.
No complete start became incomplete and every followed arc stayed the same.
Every gain reached a marked file. The 1,091 marks matched the archived
emission classes and counts, with only package membership unknowns.

| Development pin | Complete before | Complete after | New complete |
| --- | ---: | ---: | ---: |
| cobra | 0 | 17 | 17 |
| cli | 112 | 121 | 9 |
| prometheus | 147 | 182 | 35 |
| caddy | 49 | 94 | 45 |
| etcd | 78 | 78 | 0 |
| tailscale | 380 | 601 | 221 |
| rclone | 166 | 262 | 96 |
| pocketbase | 74 | 89 | 15 |
| minikube | 186 | 289 | 103 |
| Pooled | 1,192 | 1,733 | 541 |

Default graph structures agreed on every pin. For each pin, the forward
and reverse closure, cycles and paths replays agreed byte for byte and
returned the same exit status. The public fixture's import-only closure
became complete. With import and embed selected together, only the asset
stops it. The default walk and the import-only file with an extra unknown
from `go:generate` still stop on the Go source.

This is development evidence for consuming the scope proved by LX-73g.
In-module package directory dependencies still carry a directory stopper.
LX-40b owns the native closure comparison. The dependency admission and
Go graph matrix states do not change on this reading.
