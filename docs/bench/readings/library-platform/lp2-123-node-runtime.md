LP2-123 verdict: PASS

# LP2-123: Node built-ins and package types are no stop

Date: 2026-12-24. Reader: `pkg/lang/deps`, dialects `javascript` and `typescript`.

## Command

```sh
python3 -I calibration/oracles/lang-library/lp2-123/compare.py f6fd6ef4d
```

| Binary | Commit |
|---|---|
| before | d3a55ff56da737e3e9841ea11e8a45d4f35b0f55, parent of the row |
| row | a1e3a3c8ae2f693f64c191483fb8a64354d4a480 |
| today | f6fd6ef4d0e8dd972890ae6c35b9f21afd319fc8 |

Each binary runs `deps -tree` over the same checkout. No code of a project is run.
A tree arc is an edge that resolves to a file or directory of the tree.

## Projects

| Project | License | Commit |
|---|---|---|
| expressjs/express | MIT | 43fca52d28a422c8be48fd489cbd4f2d6152bab6 |
| Leaflet/Leaflet | BSD-2-Clause | ca31671f7cafa0edc1ec60619fc52ee15d65de2d |
| fastify/fastify | MIT | 683453c4734ec0e15e11de66d1ce659a232a9776 |
| 11ty/eleventy | MIT | bf162512231ba72507d4bc23c77dbe04225af98f |

## Complete files

Counts are JavaScript and TypeScript files.
A file is freed by the row when Node built-ins and package types are its only stops.
To find the types stops, the script runs the older binary again with every `types` list emptied.

| Project | Files | Complete before | Complete today | Freed by the row | Freed and still incomplete |
|---|---|---|---|---|---|
| express | 142 | 25 | 41 | 16 | 0 |
| Leaflet | 156 | 74 | 80 | 6 | 0 |
| fastify | 310 | 35 | 182 | 147 | 0 |
| eleventy | 589 | 0 | 532 | 532 | 0 |

No file became complete for another reason. No complete file became incomplete.

## Tree arcs

| Project | Before | Row | Today | Lost by the row | Added by the row | Added wrongly |
|---|---|---|---|---|---|---|
| express | 302 | 302 | 302 | 0 | 0 | 0 |
| Leaflet | 835 | 835 | 1126 | 0 | 0 | 0 |
| fastify | 1450 | 1450 | 1450 | 0 | 0 | 0 |
| eleventy | 2031 | 2469 | 2469 | 0 | 438 | 0 |

The 438 eleventy arcs were hidden before, because `types: ["node"]` left the files unsupported.
The older binary reads every one of them once `types` is emptied.
The script also confirms each from the tree, without reader code, by one of these:

- A config reference to a manifest or lockfile of a folder above the file.
- A config reference to the manifest of an npm workspace member.
- An import line that writes a relative path to the target.
- An import line that writes the package's own name, where `exports` names the target under some condition.

The last rule accepts both the runtime target and the `types` target.
It does not decide which condition a given importer uses.

## Differences from other rows

Today Leaflet has 291 more tree arcs than the row commit. All start at `.html` files.
They come from LP2-118, which reads the files an HTML page loads.
No JavaScript or TypeScript arc changed after the row, and no arc was lost.

## Limits

- The script compares tree arcs and completeness. It does not compare external or runtime arcs.
- `isBuiltin` agreement is proven by `TestNodeRuntimeArcs`, not by this reading.
- Four projects cover the written forms they hold and no others.
