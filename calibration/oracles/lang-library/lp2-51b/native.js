// Usage: node native.js <node_modules> <corpus primary dir> <out.json>
// Runs dependency-cruiser's reachable rules over each subject's rules file and
// records, per subject, the files it saw and the violating (rule, file) pairs
// with the length of its path. Run `npm install dependency-cruiser typescript`
// at the pinned versions in a scratch folder first.
'use strict';
const fs = require('fs');
const path = require('path');
const { pathToFileURL } = require('url');

const [modules, corpus, out] = process.argv.slice(2);
const escape = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

// The pinned release reads no import() type in the @property tags of a
// @typedef, because that typedef's type is a literal and not an expression.
// TypeScript reads them, so widen that one condition in the scratch install.
function readTypedefProperties() {
  const file = path.resolve(modules, 'dependency-cruiser/src/extract/tsc/extract-typescript-deps.mjs');
  const from = 'pTag.typeExpression?.kind === typescript.SyntaxKind.FirstJSDocNode,';
  const to = '(pTag.typeExpression?.kind === typescript.SyntaxKind.FirstJSDocNode ||\n' +
    '\t\t\t\tpTag.typeExpression?.kind === typescript.SyntaxKind.JSDocTypeLiteral),';
  const source = fs.readFileSync(file, 'utf8');
  if (source.includes(to)) return;
  if (!source.includes(from)) throw new Error('dependency-cruiser is not the pinned release');
  fs.writeFileSync(file, source.replace(from, to));
}

async function main() {
  readTypedefProperties();
  const load = (p) => import(pathToFileURL(path.resolve(modules, 'dependency-cruiser/src', p)));
  const { cruise } = await load('main/index.mjs');
  const { default: extractTSConfig } = await load('config-utl/extract-ts-config.mjs');
  const result = {};
  for (const file of fs.readdirSync(path.join(__dirname, 'rules')).sort()) {
    const name = file.replace(/\.json$/, '');
    const rules = JSON.parse(fs.readFileSync(path.join(__dirname, 'rules', file))).rules;
    const scope = rules[0].from[0].replace(/\/\*\*$/, '');
    process.chdir(path.join(corpus, name));
    // A tsconfig that extends a package nobody installed cannot be extracted.
    // The subject is then cruised without it.
    let tsConfig = fs.existsSync('tsconfig.json') ? path.resolve('tsconfig.json') : null;
    let parsed = {};
    if (tsConfig) {
      try {
        parsed = { tsConfig: extractTSConfig(tsConfig) };
      } catch (err) {
        console.error(name, 'tsconfig not used:', String(err.message).split('\n')[0]);
        tsConfig = null;
      }
    }
    const options = {
      validate: true,
      tsPreCompilationDeps: true,
      // We count JSDoc import types, as we count type-only imports.
      detectJSDocImports: true,
      doNotFollow: { path: 'node_modules' },
      ruleSet: {
        forbidden: rules.map((r) => ({
          name: r.id,
          severity: 'error',
          from: { path: '^' + escape(scope) + '/' },
          to: { path: '^' + escape(r.deny_reachable[0]) + '$', reachable: true },
        })),
      },
    };
    if (tsConfig) options.tsConfig = { fileName: tsConfig };
    const { output } = await cruise([scope], options, {}, parsed);
    result[name] = {
      files: output.modules.map((m) => m.source).filter((s) => s.startsWith(scope + '/')).sort(),
      violations: output.summary.violations
        .filter((v) => v.from.startsWith(scope + '/') && v.from !== v.to)
        .map((v) => ({ rule: v.rule.name, file: v.from, steps: v.via.length }))
        .sort((a, b) => (a.rule + '\0' + a.file < b.rule + '\0' + b.file ? -1 : 1)),
    };
    console.error(name, result[name].files.length, result[name].violations.length);
  }
  fs.writeFileSync(out, JSON.stringify(result) + '\n');
}
main();
