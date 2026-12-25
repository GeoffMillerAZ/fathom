// The LP2-60b grader for TypeScript and JavaScript verdicts. It asks the
// TypeScript compiler's module resolution what each site names. It runs no code
// of the subject: files are parsed and compiled, never evaluated.
//
// usage: node grade_tsjs.js ROOT < sites.json > grades.json
// NODE_PATH must hold typescript. ROOT is one commit's tree with its packages
// installed. A site is {class, path, line}. A grade adds verdict (in, out or
// open) and why. "in" names a file of the tree, "out" names none, "open" means
// the native tool cannot decide.
'use strict';
const fs = require('fs');
const path = require('path');
const vm = require('vm');
const { isBuiltin } = require('module');
const ts = require('typescript');

const root = fs.realpathSync(process.argv[2]);
const sites = JSON.parse(fs.readFileSync(0, 'utf8'));

const inTree = (file) => {
  const rel = path.relative(root, fs.realpathSync(file));
  return !rel.startsWith('..') && !path.isAbsolute(rel) && !rel.split(path.sep).includes('node_modules');
};

// The package names the tree itself declares.
const treeNames = new Set();
(function walk(dir) {
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    if (e.isDirectory() && e.name !== 'node_modules') walk(path.join(dir, e.name));
    if (e.isFile() && e.name === 'package.json') {
      try { treeNames.add(JSON.parse(fs.readFileSync(path.join(dir, e.name), 'utf8')).name); } catch {}
    }
  }
})(root);

const configs = new Map();
function optionsFor(file) {
  let dir = path.dirname(file);
  for (;;) {
    for (const name of ['tsconfig.json', 'jsconfig.json']) {
      const config = path.join(dir, name);
      if (fs.existsSync(config)) {
        if (!configs.has(config)) {
          const raw = ts.readConfigFile(config, ts.sys.readFile).config || {};
          configs.set(config, ts.parseJsonConfigFileContent(raw, { ...ts.sys, readDirectory: () => [] }, dir, undefined, config).options);
        }
        return configs.get(config);
      }
    }
    if (dir === root || path.dirname(dir) === dir) return {};
    dir = path.dirname(dir);
  }
}

// resolve grades one specifier written in file.
function resolve(spec, file) {
  if (isBuiltin(spec)) return ['out', 'builtin'];
  const clean = spec.replace(/[?#].*$/, '');
  const base = { ...optionsFor(file), allowJs: true, resolveJsonModule: true };
  const modes = [base,
    { ...base, module: ts.ModuleKind.ESNext, moduleResolution: ts.ModuleResolutionKind.Bundler },
    { ...base, module: ts.ModuleKind.NodeNext, moduleResolution: ts.ModuleResolutionKind.NodeNext },
    { ...base, module: ts.ModuleKind.CommonJS, moduleResolution: ts.ModuleResolutionKind.Node10 }];
  let outside = false;
  for (const options of modes) {
    for (const mode of [ts.ModuleKind.ESNext, ts.ModuleKind.CommonJS]) {
      const r = ts.resolveModuleName(spec, file, options, ts.sys, undefined, undefined, mode).resolvedModule;
      if (!r) continue;
      if (inTree(r.resolvedFileName)) return ['in', 'compiler'];
      outside = true;
    }
  }
  const relative = clean.startsWith('.') || clean.startsWith('/');
  if (relative) {
    const target = path.resolve(path.dirname(file), clean);
    if (fs.existsSync(target) && inTree(target)) return ['in', 'on-disk'];
    return outside ? ['out', 'compiler-outside'] : ['out', 'no-such-path'];
  }
  const name = clean.split('/').slice(0, clean.startsWith('@') ? 2 : 1).join('/');
  if (treeNames.has(name)) return ['open', 'tree-package-unresolved'];
  if (outside) return ['out', 'installed'];
  // A package installed beside the file that has no types still names no tree file.
  for (let dir = path.dirname(file); ; dir = path.dirname(dir)) {
    const installed = path.join(dir, 'node_modules', name);
    if (fs.existsSync(installed)) return inTree(fs.realpathSync(installed)) ? ['open', 'tree-package-unresolved'] : ['out', 'installed'];
    if (dir === root || path.dirname(dir) === dir) break;
  }
  return ['open', 'unresolved'];
}

// specifiers lists the module names a source writes, as {from, to, spec}. spec is
// null when the name is computed.
function specifiers(file, text) {
  const sf = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  const found = [];
  const line = (pos) => sf.getLineAndCharacterOfPosition(pos).line + 1;
  const add = (node, arg) => found.push({
    from: line(node.getStart(sf)), to: line(node.getEnd()),
    spec: arg && ts.isStringLiteralLike(arg) ? arg.text : null,
  });
  const visit = (node) => {
    if ((ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) && node.moduleSpecifier) add(node, node.moduleSpecifier);
    else if (ts.isImportEqualsDeclaration(node) && ts.isExternalModuleReference(node.moduleReference)) add(node, node.moduleReference.expression);
    else if (ts.isImportTypeNode(node) && ts.isLiteralTypeNode(node.argument)) add(node, node.argument.literal);
    else if (ts.isModuleDeclaration(node) && ts.isStringLiteral(node.name)) add(node.name, node.name);
    else if (ts.isCallExpression(node)) {
      const callee = node.expression;
      const text = callee.getText(sf);
      if (callee.kind === ts.SyntaxKind.ImportKeyword || text === 'require' || text === 'require.resolve' ||
        /^(jest|vi)\.(mock|requireActual|importActual|doMock|unmock)$/.test(text)) add(node, node.arguments[0]);
    }
    for (const doc of node.jsDoc || []) ts.forEachChild(doc, visit);
    ts.forEachChild(node, visit);
  };
  visit(sf);
  for (const ref of sf.referencedFiles) found.push({ from: line(ref.pos), to: line(ref.pos), spec: ref.fileName.startsWith('.') ? ref.fileName : './' + ref.fileName });
  for (const ref of sf.typeReferenceDirectives) found.push({ from: line(ref.pos), to: line(ref.pos), spec: ref.fileName });
  return found;
}

// combine grades a list of written names: one tree file makes the site "in".
function combine(list, file) {
  const got = list.map((s) => (s.spec === null ? ['open', 'computed'] : resolve(s.spec, file)));
  return got.find((g) => g[0] === 'in') || got.find((g) => g[0] === 'open') || got[0];
}

// dataFile asks whether a loader can take an import from a file that is not
// source. JSON is parsed as data. Node compiles any other unknown extension as
// CommonJS, so the text must compile for a require to take anything from it.
function dataFile(file) {
  const ext = path.extname(file).toLowerCase();
  if (ext === '.json') return ['out', 'json-loader-is-data'];
  if (['.mdx', '.vue', '.svelte', '.astro'].includes(ext)) return ['open', 'needs-a-bundler-loader'];
  const text = fs.readFileSync(file, 'utf8').replace(/^#!.*/, '');
  try {
    new vm.Script('(function (exports, require, module, __filename, __dirname) {' + text + '\n})');
  } catch {
    return ['out', 'does-not-compile'];
  }
  const list = specifiers(file + '.js', text);
  if (list.length) return combine(list, file);
  return /\brequire\b|\bimport\b/.test(text) ? ['open', 'loader-name'] : ['out', 'no-import'];
}

const parsed = new Map();
const grades = sites.map((site) => {
  const file = path.join(root, site.path);
  let grade;
  if (!fs.existsSync(file) || !fs.statSync(file).isFile()) grade = ['open', 'not-a-file'];
  else if (site.class.startsWith('file/')) grade = dataFile(file);
  else if (!/\.([mc]?[jt]sx?)$/.test(file)) grade = ['open', 'no-native-reader'];
  else {
    if (!parsed.has(file)) parsed.set(file, specifiers(file, fs.readFileSync(file, 'utf8')));
    const all = parsed.get(file);
    if (site.line === 0) grade = all.length ? combine(all, file) : ['out', 'no-import'];
    else {
      // The statement that starts on the line, or the narrowest one around it.
      let on = all.filter((s) => s.from === site.line);
      if (!on.length) on = all.filter((s) => s.from <= site.line && site.line <= s.to).sort((a, b) => a.to - a.from - (b.to - b.from)).slice(0, 1);
      grade = on.length ? combine(on, file) : ['open', 'no-specifier-on-line'];
    }
  }
  return { ...site, verdict: grade[0], why: grade[1] };
});
process.stdout.write(JSON.stringify(grades));
