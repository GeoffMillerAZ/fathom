LP2-231 verdict: PASS. On three public TypeScript projects not in the first reading, the new `tsc` errors are exactly the candidates with `used_in_file` false where `noUnusedLocals` is on, one each, and there is no other new error. All 42 scanned projects now read, against 21.

The first pass of this second reading missed. The fix came from that miss, so the passing run is not blind to it.

## Second reading

Sample rule: of the 42 public TypeScript projects scanned, the three with the most candidates with no reason, leaving out the three of the first reading. No project on the reserved list was opened. Each was cloned at depth 1 and installed with lifecycle scripts off. `tsc --noEmit --declaration false` ran with the project's own `tsconfig.json` files, before and after the removal. Errors are compared by file, code and message. The removal script keeps the expression of `export default <expression>`, and puts `void (...)` around an object, function or class.

| Project | Commit | Config | No reason | `used_in_file` false | Errors before | Errors after | New |
|---|---|---|---|---|---|---|---|
| remeda/remeda | 800d4e823054b7ee999bc8b7c061f65b6be5805a | packages/docs, packages/brand | 20 | 13 | 66, 2 | 79, 2 | 13, 0 |
| gothinkster/node-express-realworld-example-app | 30b68e1e881462b2f4164ea09ab4c4f5699c7b0b | app, spec | 3 | 0 | 2, 2 | 2, 2 | 0, 0 |
| Saluki/nestjs-template | d10b46097021e9d1fe8286995a0b685c8a444dfe | root | 2 | 1 | 8 | 9 | 1 |

The 14 new errors are TS6133 and TS6196, each on one candidate with `used_in_file` false.

The second project's own settings do not compile the one file that holds its 3 candidates. A scratch config that extends the app config and adds that file gave 2 errors before and 2 after. That project therefore adds little.

### First pass of this reading

The sample was then remeda (36 candidates), santiq/bulletproof-nodejs (6) and the second project above. remeda got 61 new errors. Its configuration extends another, so the dependency reader did not resolve `@/...`, and imports by files that were read were dropped. The command now follows `paths` and `baseUrl` through `extends` for those imports, and `TestUnusedTypeScriptExportsAliasImports` seeds it. The counts changed, so the sample rule picked again.

Two other faults were in the removal script: `void` without brackets broke a `satisfies`, and an old `typescript` package lacked a function the script calls.

### Checks beside the reading

With the final binary, the same removal on projects outside this sample:

| Project | Commit | No reason | `used_in_file` false | New errors |
|---|---|---|---|---|
| santiq/bulletproof-nodejs | 7ce1b4690c4e96659cb1ed0d367b08b3ab35a24b | 1 | 1 | 0, `noUnusedLocals` off |
| Sairyss/domain-driven-hexagon | 5c2d15a7e2d69e83dfddf28468ee9f30e02c30de | 18 | 2 | 0, off |
| brocoders/nestjs-boilerplate | 9620f159eefe38f47747d02ab162852367c5472c | 22 | 11 | 0, off |
| NarHakobyan/awesome-nest-boilerplate | 28bc9bb2940a3409c852ae69b29e28c8b095f414 | 47 | 28 | 27, on |

The one candidate of the last project with no error is in a file its `tsc` does not compile. The global script collision of the first reading is gone.

### Not proven

- The `tsc` proof covers application code. Most libraries give every export a reason.
- A file with a syntax error still has no exports listed.
- A generated-type step such as `astro sync` or `prisma generate` was not run, so code that depends on those types was checked with them missing.
- A declaration with overload signatures, a destructuring of only unused names and two unused exports of one local can give a count of `tsc` errors other than one each. The sample had none.

## First reading: MISS

One of three projects gets 28 new `tsc` errors when the `export` keyword of every candidate with no reason is removed. The other two get 0.

### Seeded proof

`TestUnusedTypeScriptExports` finds every seeded unused export, at least 40, and lists none of at least 40 seeded uses.

### Projects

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

### Found on the way

A barrel `export * from` fails with TS2306 when its target loses every export. The first project had 5 such errors. Those files are now named in `unknown` with the reason `star-target`.

### Not proven

- The TypeScript grammar rejects some valid files. One such file makes the whole answer unknown. Parse errors and skipped symlinks left 21 of 42 scanned projects unknown.
- Most libraries read every export with a reason, mainly `package-entry` and `unread-importer`. The `tsc` proof covers 92 candidates of applications only.
