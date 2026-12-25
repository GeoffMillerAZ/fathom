LP2-231 verdict: MISS. One of three projects gets 28 new `tsc` errors when the `export` keyword of every candidate with no reason is removed. The other two get 0.

## Seeded proof

`TestUnusedTypeScriptExports` finds every seeded unused export, at least 40, and lists none of at least 40 seeded uses.

## Projects

Sample rule: of the public TypeScript projects scanned that read, the three with the most candidates with no reason. No project on the reserved list was opened. Each was cloned at depth 1 and installed with lifecycle scripts off. `tsc --noEmit --declaration false` ran on the untouched tree and again after the removal. A script removed the keyword from every declaration of each listed name. For `export default <expression>` it kept the expression.

| Project | Commit | No reason | Errors before | Errors after | After, with `noUnused*` off |
|---|---|---|---|---|---|
| Sairyss/domain-driven-hexagon | 5c2d15a7e2d69e83dfddf28468ee9f30e02c30de | 21 | 0 | 0 | 0 |
| brocoders/nestjs-boilerplate | 9620f159eefe38f47747d02ab162852367c5472c | 22 | 0 | 0 | 0 |
| NarHakobyan/awesome-nest-boilerplate | 28bc9bb2940a3409c852ae69b29e28c8b095f414 | 49 | 8 | 36 | 9 |

The last column also has the 8 errors that were there before.

The 28 new errors of the third project:

- 27 are TS6133 and TS6196. The project sets `noUnusedLocals`, so `tsc` reports each declaration that is dead once it is not exported.
- 1 is TS2451. The file had one export and no import. Without the keyword it is a global script, and its name collides with a test global.

## Found on the way

A barrel `export * from` fails with TS2306 when its target loses every export. The first project had 5 such errors. Those files are now named in `unknown` with the reason `star-target`.

## Not proven

- The TypeScript grammar rejects some valid files. One such file makes the whole answer unknown. Parse errors and skipped symlinks left 21 of 42 scanned projects unknown.
- Most libraries read every export with a reason, mainly `package-entry` and `unread-importer`. The `tsc` proof covers 92 candidates of applications only.
