LP2-240 verdict: MISS

Two readings. The second is the last one and the verdict is its result: 3 wrong of 12,847 imports that the compiler
judges, and 143 wrong of 153 `require` calls that Node judges. The bar is 0 wrong.

## Second reading

The subjects and compiler are in `calibration/oracles/lang-library/lp2-240/pins.json`, written before the run.
`run.sh` there repeats it. The compiler is TypeScript 5.9.3 and Node is v24.21.0. Packages were installed with scripts
off. Three projects are in neither the first reading nor LP2-66b.

| Project | Commit | In an earlier reading |
|---|---|---|
| vitejs/vite | 744c1c3c6a98234674b51a081467c4c17e16337f | no |
| vitest-dev/vitest | 6dcac14e55bd7143081a03f0d3fedf1c67d515e3 | no |
| honojs/hono | 4e045df87f25992af6ec0be559f1e372ca10a382 | no |
| trpc/trpc | cc244082da130563811707d8d3bd0bbfef1c99dd | first |
| typescript-eslint/typescript-eslint | 5b4f20efc7cfcfe421b6468d5a81723f81464652 | first |

### The rule for calls

Fixed before the run. An import, an export from, an `import()` and an `import x = require()` are judged by the compiler.
A `require` or `require.resolve` call in a TypeScript file is no import for the compiler. Node judges it with
`createRequire(file).resolve`, and it is counted apart. A declaration edge beside the file Node loads counts as a
declaration sibling.

### Resolved imports

| Project | File edges | Equal | Runtime sibling | Wrong | External edges | External wrong | Not given |
|---|---|---|---|---|---|---|---|
| vite | 1,507 | 1,507 | 0 | 0 | 0 | 0 | 80 |
| vitest | 2,904 | 2,896 | 8 | 0 | 0 | 0 | 1,185 |
| hono | 1,141 | 1,138 | 0 | 3 | 53 | 0 | 0 |
| trpc | 3,301 | 3,301 | 0 | 0 | 0 | 0 | 135 |
| typescript-eslint | 3,994 | 3,994 | 0 | 0 | 554 | 0 | 12 |
| All | 12,847 | 12,836 | 8 | 3 | 607 | 0 | 1,412 |

"Not given" is a name the compiler resolves to a tree file and the reader gives no edge for. None is claimed external.
15 external edges of typescript-eslint are in files with deliberate syntax errors and were not graded.

| `require` calls judged by Node | File edges | Equal | Wrong | External edges | External wrong |
|---|---|---|---|---|---|
| vite | 1 | 1 | 0 | 0 | 0 |
| hono | 0 | 0 | 0 | 1 | 0 |
| typescript-eslint | 152 | 9 | 143 | 2 | 0 |

### The misses

1. Three imports of a `.json` file in hono: `vite.config.ts` lines 104 and 105, and
   `src/middleware/jwk/index.test.ts` line 14. The nearest configuration is a solution file that states no option, so
   the compiler reads no JSON module. The reader took JSON modules as on. The rule is older than this row, and `extends`
   and `references` had hidden it.
2. 143 `require` calls in `packages/eslint-plugin/src/rules/index.ts` of typescript-eslint. Each names a TypeScript
   source without its extension. Node does not resolve such a name from the source tree, and the reader gives the
   source file.

### After the run

The reader now turns JSON modules on by default only for `node20`, `nodenext`, the `bundler` resolution and module
`preserve`. A solution file reads JSON modules only when every project of it does. A second run on the same pins gave
0 wrong of 12,844 compiler-judged imports, and every other number in this reading was the same. This run does not change
the verdict, since the change was made after the result was known. The 143 calls stay wrong under the rule above.

### Merged options

316 configurations. 310 merge to the compiler's options and 0 differ. 6 have a parent that was not read: 4 of vite and
2 of trpc.

### Files with no stopper

Read on the clone without packages. Before is the reader without this change.

| Project | Files | Before | After |
|---|---|---|---|
| vite | 660 | 97 | 176 |
| vitest | 2,313 | 77 | 428 |
| hono | 427 | 8 | 27 |
| trpc | 1,335 | 69 | 328 |
| typescript-eslint | 2,870 | 61 | 1,662 |
| All | 7,605 | 312 | 2,621 |

Reasons left, as files that have at least one unknown of the code. A file can have several.

| Code | vite | vitest | hono | trpc | typescript-eslint | All |
|---|---|---|---|---|---|---|
| `unsupported-construct` | 474 | 1,398 | 309 | 978 | 214 | 3,373 |
| `unresolved-alias` | 29 | 692 | 116 | 47 | 684 | 1,568 |
| `external-unpinned` | 0 | 0 | 37 | 0 | 374 | 411 |
| `parse-error` | 6 | 8 | 10 | 4 | 278 | 306 |
| `missing-config` | 0 | 0 | 0 | 0 | 124 | 124 |
| `dynamic-import` | 23 | 23 | 1 | 4 | 6 | 57 |
| `config-extends-unread` | 5 | 0 | 0 | 16 | 0 | 21 |

### Changes since the first reading

- An unread parent has its own code, `config-extends-unread`.
- `customConditions` is read. Each name joins the conditions of `exports` and `imports`.
- `resolvePackageJsonExports` and `resolvePackageJsonImports` set to true stop nothing.
- `needs` follows a parent named by package when the tree holds it, with its own parents.

## First reading

The bar is 0 wrong resolved imports over at least 5,000. The count is 2 wrong in 11,414.

### Subjects

Shallow clones at pinned commits. Packages were installed with scripts off. The compiler is TypeScript 5.9.3.

| Project | Commit | Shape |
|---|---|---|
| colinhacks/zod | 43ef1883df72bf73116cd49c5f9e5be057a6ced1 | extends |
| trpc/trpc | cc244082da130563811707d8d3bd0bbfef1c99dd | extends |
| typescript-eslint/typescript-eslint | 5b4f20efc7cfcfe421b6468d5a81723f81464652 | extends, references |
| vuejs/language-tools | d70c95e84c13e18d8605565b4545e03388d4c398 | extends, references |
| TanStack/query | af5dcd523398cc7dafa16a0fb3ca039fe2df41d3 | extends, references |

### Method

The reader ran on the clone without packages, on every TypeScript file, with `deps -rows -trust-unmeasured typescript`.
The oracle is `calibration/oracles/lang-library/lp2-240`. It asks `ts.resolveModuleName` on the installed copy with
the options of `ts.parseJsonConfigFileContent` for the nearest configuration.

### Resolved imports

| Project | File edges | Equal | Runtime sibling | Wrong | External edges | External wrong |
|---|---|---|---|---|---|---|
| zod | 731 | 731 | 0 | 0 | 0 | 0 |
| query | 2,526 | 2,523 | 3 | 0 | 0 | 0 |
| trpc | 3,301 | 3,301 | 0 | 0 | 0 | 0 |
| typescript-eslint | 4,145 | 4,144 | 0 | 1 | 556 | 0 |
| language-tools | 711 | 710 | 0 | 1 | 517 | 0 |
| All | 11,414 | 11,409 | 3 | 2 | 1,073 | 0 |

A runtime sibling is the `.js` edge the reader adds beside the declaration file the compiler picks.
An external edge is wrong when the compiler resolves the same name to a tree file.
15 external edges of typescript-eslint are in files with deliberate syntax errors and were not graded.

### The misses

Both are a `require` call in a TypeScript file. The compiler reads neither as an import. The reader gave both edges
before this change too.

1. `packages/website/docusaurus.config.mts` line 443 of typescript-eslint: `require.resolve` of a `.js` file without
   its extension. The compiler leaves it unresolved without `allowJs`.
2. `extensions/vscode/src/extension.ts` line 313 of language-tools: `require` of a `package.json` under
   `module: CommonJS`. The reader takes JSON modules as on there. The compiler takes them as off.

### Imports the reader does not give

The compiler resolves 875 more names to a tree file. None is claimed external. 726 are `unresolved-alias` and 147 are
`unsupported-construct`. The other 2 sit in one file that binds `require` again. That file is not complete.

### Merged options

796 configurations. 775 merge to the compiler's options and 0 differ. 21 have a parent that was not read and were not
compared: 19 of query and 2 of trpc. The options comparison follows installed packages, so it proves the merge rules
and not which parents a tree without packages holds.

### Files with no stopper

A file has no stopper when its dependency read has no unknown.

| Project | Files | Before | After |
|---|---|---|---|
| zod | 522 | 11 | 11 |
| query | 2,111 | 135 | 135 |
| trpc | 1,335 | 69 | 328 |
| typescript-eslint | 2,874 | 61 | 1,661 |
| language-tools | 381 | 3 | 158 |
| All | 7,223 | 279 | 2,293 |

zod and query stay low because their base configurations state an option that still stops. query also has solution
configurations whose projects are generated files that are not there (`.nuxt`).
Parents still unread are packages that are not in the tree (`@tsconfig/*`, `expo`), packages with an `exports` map
(`astro`, `expo`), and generated files that are not there (`.svelte-kit`).

### Options that stop a configuration

`options.cjs` resolves a fixed list of names with and without each option.

| Option | Compiler resolution | Reader |
|---|---|---|
| `moduleDetection` | same | admitted |
| `rootDirs`, `moduleSuffixes`, `customConditions`, `typeRoots` | changes | stops |
| `resolvePackageJsonExports`, `resolvePackageJsonImports` | changes | stops |
| `allowArbitraryExtensions`, `noResolve` | same in this fixture, which does not prove them | stops |
| `importHelpers`, `jsxImportSource` | not measured here, each adds an import no file writes | stops |
| `types` with a path, `pathsBasePath` | not measured | stops |

### Limits

- A parent that was not read is named under `unsupported-construct`, not under `config-extends-unread` as the row
  asks. A new unknown code needs the closed code lists and schemas, which the row does not list.
- A parent package with an `exports` map stays unread, though the compiler follows the map.
- `needs` still marks a set unproven when a parent is named by package, also when the other views read it.
- A solution configuration (`files` or `include` empty, with `references`) is held to its projects. A project that
  was not read, that states an option that stops, or whose resolution differs from the solution file stops the file.
  A project that states `paths` or `baseUrl` keeps names that are not relative unresolved.
  `TestTSConfigSolutionMatchesCompiler` compares these cases with the compiler.
