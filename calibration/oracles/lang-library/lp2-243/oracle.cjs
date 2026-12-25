// node oracle.cjs TYPESCRIPT_DIR INSTALLED_TREE ROWS_JSONL CONFIGS_JSONL
// Compares the reader's edges and merged options with the pinned compiler's.
const [tsDir, treeArg, rowsFile, configsFile] = process.argv.slice(2);
const ts = require(tsDir);
const fs = require('fs');
const path = require('path');
const tree = fs.realpathSync(treeArg);
const rel = (p) => path.relative(tree, p).split(path.sep).join('/');
const lines = (f) => fs.readFileSync(f, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l));
const inTree = (p) => p !== undefined && !rel(p).startsWith('..') && !rel(p).split('/').includes('node_modules');

const parsed = new Map();
function parse(file) {
  if (!parsed.has(file)) {
    const read = ts.readConfigFile(file, ts.sys.readFile);
    const host = { ...ts.sys, readDirectory: () => [] };
    parsed.set(file, ts.parseJsonConfigFileContent(read.config || {}, host, path.dirname(file), undefined, file));
  }
  return parsed.get(file);
}
function optionsFor(file) {
  for (let dir = path.dirname(file); ; dir = path.dirname(dir)) {
    for (const name of ['tsconfig.json', 'jsconfig.json']) {
      if (fs.existsSync(path.join(dir, name))) return parse(path.join(dir, name)).options;
    }
    if (dir === tree || dir === path.dirname(dir)) break;
  }
  return { module: ts.ModuleKind.Node16, moduleResolution: ts.ModuleResolutionKind.Node16 };
}

// specifiers gives, per line of a file, what the compiler resolves each written name to.
const files = new Map();
function specifiers(file) {
  if (files.has(file)) return files.get(file);
  const full = path.join(tree, file);
  const options = optionsFor(full);
  const sf = ts.createSourceFile(full, fs.readFileSync(full, 'utf8'), ts.ScriptTarget.Latest, true);
  sf.impliedNodeFormat = ts.getImpliedNodeFormatForFile(full, undefined, ts.sys, options);
  const byLine = new Map();
  // The compiler reads no require call of a TypeScript file as an import, so Node judges it.
  const byNode = /\.(m|c)?tsx?$/.test(file);
  const load = require('module').createRequire(full);
  const add = (node, call) => {
    const mode = ts.getModeForUsageLocation(sf, node, options);
    const got = ts.resolveModuleName(node.text, full, options, ts.sys, undefined, undefined, mode).resolvedModule;
    const line = sf.getLineAndCharacterOfPosition(node.getStart()).line + 1;
    if (!byLine.has(line)) byLine.set(line, []);
    let to = got && got.resolvedFileName;
    if (call && byNode) {
      try { to = load.resolve(node.text); } catch { to = undefined; }
      if (to !== undefined && !path.isAbsolute(to)) to = undefined;
    }
    byLine.get(line).push({ raw: node.text, to, node: call && byNode });
  };
  const visit = (node) => {
    let s;
    let call = false;
    if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) s = node.moduleSpecifier;
    else if (ts.isExternalModuleReference(node)) s = node.expression;
    else if (ts.isImportTypeNode(node) && ts.isLiteralTypeNode(node.argument)) s = node.argument.literal;
    else if (ts.isModuleDeclaration(node) && ts.isStringLiteral(node.name) && ts.isExternalModule(sf)) s = undefined;
    else if (ts.isCallExpression(node) && (node.expression.kind === ts.SyntaxKind.ImportKeyword ||
      ts.isIdentifier(node.expression) && node.expression.text === 'require' ||
      ts.isPropertyAccessExpression(node.expression) && node.expression.getText() === 'require.resolve')) {
      s = node.arguments[0];
      call = node.expression.kind !== ts.SyntaxKind.ImportKeyword;
    }
    if (s && ts.isStringLiteralLike(s)) add(s, call);
    ts.forEachChild(node, visit);
  };
  visit(sf);
  files.set(file, byLine);
  return byLine;
}

const count = { resolved: 0, equal: 0, runtimeSibling: 0, wrong: 0, external: 0, externalWrong: 0, unmatched: 0, missed: 0 };
const calls = { resolved: 0, equal: 0, declarationSibling: 0, wrong: 0, external: 0, externalWrong: 0, missed: 0 };
const wrong = [];
const unmatched = [];
const missed = {};
const edges = lines(rowsFile).filter((r) => r.row === 'edge' && r.kind === 'import');
const mine = new Map();
for (const e of edges) {
  const key = e.from + ':' + e.line;
  if (!mine.has(key)) mine.set(key, []);
  mine.get(key).push(e);
}
const jsOfDts = (to, other) => /\.(m|c)?jsx?$/.test(to) && other && /\.d\.(m|c)?ts$/.test(other);
for (const e of edges) {
  if (e.resolution !== 'file' && e.resolution !== 'external') continue;
  const at = (specifiers(e.from).get(e.line) || []).filter((s) => e.raw === '***' || s.raw === e.raw || e.resolution === 'external');
  if (at.length === 0) { count.unmatched++; unmatched.push([e.from, e.line, e.resolution]); continue; }
  const node = at.every((s) => s.node);
  const c = node ? calls : count;
  if (e.resolution === 'external') {
    c.external++;
    // An alias is listed under another name, so the written name matches too.
    const hit = at.find((s) => (s.raw === e.raw || 'npm:' + s.raw === e.to) && inTree(s.to));
    if (hit) { c.externalWrong++; wrong.push([e.from, e.line, 'external', rel(hit.to)]); }
    continue;
  }
  c.resolved++;
  const theirs = at.map((s) => s.to && rel(s.to));
  if (theirs.includes(e.to)) c.equal++;
  else if (!node && theirs.some((t) => jsOfDts(e.to, t))) c.runtimeSibling++;
  // The reader also gives the declaration beside the file Node loads.
  else if (node && theirs.some((t) => jsOfDts(t, e.to))) c.declarationSibling++;
  else { c.wrong++; wrong.push([e.from, e.line, e.to, theirs[0] || 'unresolved', node ? 'node' : 'compiler']); }
}
const unknowns = new Map(lines(rowsFile).filter((r) => r.row === 'unknown').map((r) => [r.from + ':' + r.line, r.code]));
// A name the compiler resolves to a tree file and the reader gives no edge for.
for (const file of new Set(edges.map((e) => e.from))) {
  for (const [line, at] of specifiers(file)) {
    const got = (mine.get(file + ':' + line) || []).filter((e) => e.resolution === 'file');
    for (const s of at) {
      if (!inTree(s.to) || got.some((e) => e.to === rel(s.to))) continue;
      (s.node ? calls : count).missed++;
      // What the reader said instead.
      const external = (mine.get(file + ':' + line) || []).some((e) => e.resolution === 'external' && e.raw === s.raw);
      const why = external ? 'external' : unknowns.get(file + ':' + line) || unknowns.get(file + ':0') || 'nothing';
      if (why === 'nothing' && process.env.SHOW && count.missed % 61 === 0) console.error(file, line, s.raw, JSON.stringify(mine.get(file + ':' + line)));
      missed[why] = (missed[why] || 0) + 1;
    }
  }
}

// The import written for JSX has no line. The compiler resolves its name.
const implied = { edges: 0, externalWrong: [], fileWrong: [] };
for (const e of lines(rowsFile).filter((r) => r.row === 'edge' && r.implied)) {
  implied.edges++;
  const full = path.join(tree, e.from);
  const got = ts.resolveModuleName(e.raw, full, optionsFor(full), ts.sys).resolvedModule;
  const to = got && got.resolvedFileName;
  if (e.resolution === 'external' && inTree(to)) implied.externalWrong.push(e.from);
  if (e.resolution === 'file' && to && rel(to) !== e.to) implied.fileWrong.push(e.from);
}

// Merged options. convert gives the compiler's form of one value stated in dir.
const names = new Map(ts.optionDeclarations.map((o) => [o.name.toLowerCase(), o.name]));
const options = { configs: 0, equal: 0, unreadParent: 0, different: [] };
const stable = (v) => JSON.stringify(v, (k, x) => x && typeof x === 'object' && !Array.isArray(x)
  ? Object.fromEntries(Object.entries(x).sort()) : x);
for (const { File: file, Config: c } of lines(configsFile)) {
  options.configs++;
  if (c.Broken || (c.Unread || []).length) { options.unreadParent++; continue; }
  const full = path.join(tree, file);
  const child = path.dirname(full);
  const sub = (v) => typeof v === 'string' ? v.startsWith('${configDir}') ? path.resolve(child, './' + v.slice(12)) : path.isAbsolute(v) ? path.resolve(v) : v
    : Array.isArray(v) ? v.map(sub)
      : v && typeof v === 'object' ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, sub(x)])) : v;
  // The compiler gives a jsconfig.json defaults that no file states.
  const ours = path.basename(file).startsWith('jsconfig')
    ? { ...ts.parseJsonConfigFileContent({}, { ...ts.sys, readDirectory: () => [] }, child, undefined, full).options } : {};
  delete ours.configFilePath;
  for (const [key, o] of Object.entries(c.Options || {})) {
    const name = names.get(key);
    if (!name || o.Value === null) continue;
    const converted = ts.convertCompilerOptionsFromJson({ [name]: sub(o.Value) }, path.join(tree, o.Dir)).options;
    if (converted[name] !== undefined) ours[name] = converted[name];
    if (name === 'paths') ours.pathsBasePath = path.join(tree, o.Dir);
  }
  const theirs = {};
  for (const [k, v] of Object.entries(parse(full).options)) {
    if (k !== 'configFilePath' && v !== undefined) theirs[k] = sub(v);
  }
  const keys = [...new Set([...Object.keys(ours), ...Object.keys(theirs)])].sort()
    .filter((k) => stable(ours[k]) !== stable(theirs[k]));
  if (keys.length === 0) options.equal++;
  else options.different.push([file, keys.join(',')]);
}
console.log(JSON.stringify({ count, calls, options, implied, missed, wrong: wrong.sort(), unmatched: unmatched.sort() }));
