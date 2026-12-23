// Records the written parameters of the fixtures as the TypeScript compiler
// reads them. It does not compare two snapshots.
//
//   NODE_PATH=<tools>/node_modules node oracle.js <fixtures> > record.json
'use strict';
const fs = require('fs');
const path = require('path');
const ts = require('typescript');

const kinds = { '.ts': 'TS', '.mts': 'TS', '.cts': 'TS', '.tsx': 'TSX', '.js': 'JS', '.mjs': 'JS', '.cjs': 'JS', '.jsx': 'JSX' };

function read(file, text) {
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind[kinds[path.extname(file)]]);
  if (source.parseDiagnostics.length) return { syntax_error: true };
  const found = new Map();
  const assigned = new Set();
  const line = (node) => source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1;
  const decorated = (node) => ts.canHaveDecorators(node) && (ts.getDecorators(node) || []).length > 0;
  const isFunction = (node) => node && (ts.isArrowFunction(node) || ts.isFunctionExpression(node));
  const add = (name, node, unsure) => {
    const parameters = node.parameters
      .filter((p) => !(ts.isIdentifier(p.name) && p.name.text === 'this') && p.name.kind !== ts.SyntaxKind.ThisKeyword)
      .map((p) => ({
        name: ts.isIdentifier(p.name) ? p.name.text : '',
        line: line(p),
        rest: !!p.dotDotDotToken,
        optional: !!p.questionToken,
        has_default: !!p.initializer,
        annotated: !!p.type,
      }));
    const names = parameters.map((p) => p.name).filter(Boolean);
    const repeated = new Set(names).size !== names.length;
    const previous = found.get(name);
    found.set(name, { name, unsure: unsure || repeated || !!previous, parameters });
  };
  const members = (name, node, unsure) => {
    for (const m of node.members) {
      if (!m.name && !ts.isConstructorDeclaration(m)) continue;
      if (m.name && !ts.isIdentifier(m.name) && !ts.isPrivateIdentifier(m.name)) continue;
      const full = name + '.' + (ts.isConstructorDeclaration(m) ? 'constructor' : m.name.text);
      const u = unsure || decorated(m);
      if (ts.isMethodDeclaration(m) || ts.isConstructorDeclaration(m)) add(full, m, u);
      else if (ts.isPropertyDeclaration(m) && isFunction(m.initializer)) add(full, m.initializer, u);
    }
  };
  const statements = (list, prefix) => {
    for (const s of list) {
      if (ts.isFunctionDeclaration(s)) add(prefix + (s.name ? s.name.text : 'default'), s, false);
      else if (ts.isClassDeclaration(s)) members(prefix + (s.name ? s.name.text : 'default'), s, decorated(s));
      else if (ts.isModuleDeclaration(s) && s.body) statements(s.body.statements, prefix + s.name.text + '.');
      else if (ts.isVariableStatement(s)) {
        const constant = (s.declarationList.flags & ts.NodeFlags.Const) !== 0;
        for (const d of s.declarationList.declarations) {
          if (isFunction(d.initializer)) add(prefix + d.name.text, d.initializer, !constant);
          else if (d.initializer && ts.isClassExpression(d.initializer)) members(prefix + d.name.text, d.initializer, false);
        }
      } else if (ts.isExpressionStatement(s) && ts.isBinaryExpression(s.expression) && ts.isIdentifier(s.expression.left)) {
        assigned.add(s.expression.left.text);
      }
    }
  };
  statements(source.statements, '');
  const functions = [...found.values()].sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  for (const f of functions) if (assigned.has(f.name)) f.unsure = true;
  return { functions };
}

const dir = process.argv[2];
const files = {};
for (const file of fs.readdirSync(dir).filter((f) => kinds[path.extname(f)]).sort()) {
  files[file] = read(file, fs.readFileSync(path.join(dir, file), 'utf8'));
}
process.stdout.write(JSON.stringify({ typescript: ts.version, files }, null, 1) + '\n');
