// Compares the signatures fathom-lang prints for generic callable declarations
// with the text the TypeScript compiler gives for them.
//
// usage: TYPESCRIPT=<dir of the typescript package> node signatures.js <fathom-lang> <repo dir>...
'use strict';
const cp = require('child_process');
const fs = require('fs');
const path = require('path');
const ts = require(process.env.TYPESCRIPT);
const [bin, ...roots] = process.argv.slice(2);

const skipped = new Set([ts.SyntaxKind.Decorator, ts.SyntaxKind.ExportKeyword, ts.SyntaxKind.DefaultKeyword, ts.SyntaxKind.DeclareKeyword]);

// text is the source from start to end without comments, white space collapsed.
function text(src, sf, start, end) {
  const scanner = ts.createScanner(ts.ScriptTarget.Latest, false, sf.languageVariant, src.slice(start, end));
  let out = '';
  for (let k = scanner.scan(); k !== ts.SyntaxKind.EndOfFileToken; k = scanner.scan()) {
    const comment = k === ts.SyntaxKind.SingleLineCommentTrivia || k === ts.SyntaxKind.MultiLineCommentTrivia;
    out += comment ? ' ' : scanner.getTokenText();
  }
  return out;
}

// printed is the reader's collapse, 200 rune cap and quote mask.
function printed(s) {
  s = s.split(/\s+/).filter(Boolean).join(' ');
  const runes = [...s];
  if (runes.length > 200) s = runes.slice(0, 199).join('').replace(/ +$/, '') + '…';
  const q = s.search(/["'`]/);
  return q < 0 ? s : s.slice(0, q) + '***';
}

function declarations(file, src) {
  const sf = ts.createSourceFile(file, src, ts.ScriptTarget.Latest, true);
  const out = [];
  const line = (pos) => sf.getLineAndCharacterOfPosition(pos).line + 1;
  const add = (node, fn) => {
    if (!fn.typeParameters || !node.name) return;
    const mods = ts.canHaveModifiers(node) ? node.modifiers || [] : [];
    let start = node.getStart(sf);
    for (const m of mods) {
      if (!skipped.has(m.kind)) break;
      start = ts.skipTrivia(src, m.end);
    }
    const body = fn.body;
    // A method signature holds its member separator and the reader's node does not.
    const end = body ? body.getStart(sf) : ts.isMethodSignature(node) || ts.isMethodDeclaration(node) ?
      node.end - (/[;,]$/.test(src.slice(start, node.end)) ? 1 : 0) : node.end;
    const nl = body ? -1 : src.slice(start, end).indexOf('\n');
    out.push({
      name: node.name.getText(sf),
      from: line(node.getStart(sf)),
      to: line(node.name.getStart(sf)),
      want: printed(text(src, sf, start, end)),
      // A declaration with no body cut at its first line, the cause of a miss.
      firstLine: nl < 0 ? null : printed(text(src, sf, start, start + nl)),
    });
  };
  const visit = (n) => {
    if (ts.isFunctionDeclaration(n) || ts.isMethodDeclaration(n) || ts.isMethodSignature(n)) add(n, n);
    else if ((ts.isVariableDeclaration(n) || ts.isPropertyAssignment(n)) && n.initializer &&
      (ts.isArrowFunction(n.initializer) || ts.isFunctionExpression(n.initializer))) add(n, n.initializer);
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}

const total = {};
const misses = {};
for (const root of roots) {
  const files = cp.execFileSync('git', ['-C', root, 'ls-files', '-z', '*.ts', '*.tsx', '*.mts', '*.cts'], { maxBuffer: 1 << 28 })
    .toString().split('\0').filter((f) => f && fs.lstatSync(path.join(root, f)).isFile()).sort();
  const n = { files: files.length, generic: 0, compared: 0, equal: 0, firstLine: 0, jsxCut: 0, tsCut: 0, angled: 0, other: 0, unmatched: 0 };
  for (let i = 0; i < files.length; i += 200) {
    const batch = files.slice(i, i + 200);
    const got = JSON.parse(cp.execFileSync(bin, ['extract', '-root', path.resolve(root), ...batch], { maxBuffer: 1 << 29 }));
    for (const f of got.files) {
      const src = fs.readFileSync(path.join(root, f.path), 'utf8').replace(/^\uFEFF/, '');
      const symbols = ((f.result && f.result.symbols) || []).filter((s) => s.signature);
      const used = new Set();
      for (const d of declarations(f.path, src)) {
        n.generic++;
        const found = symbols.filter((s) => !used.has(s) && s.line >= d.from && s.line <= d.to &&
          (s.name === d.name || s.name.endsWith('.' + d.name)));
        const s = found.find((c) => c.signature === d.want) || found[0];
        if (!s) {
          n.unmatched++;
          (misses.unmatched = misses.unmatched || []).push(`${path.basename(root)}/${f.path}:${d.to}`);
          continue;
        }
        used.add(s);
        n.compared++;
        const jsx = f.path.endsWith('.tsx');
        if (d.want.includes('<')) n.angled++;
        if (s.signature === d.want) {
          n.equal++;
          continue;
        }
        const cut = s.signature.endsWith('***') && d.want.startsWith(s.signature.slice(0, -3)) &&
          d.want[s.signature.length - 3] === '<';
        const cause = cut ? (jsx ? 'jsxCut' : 'tsCut') : s.signature === d.firstLine ? 'firstLine' : 'other';
        n[cause]++;
        (misses[cause] = misses[cause] || []).push(`${path.basename(root)}/${f.path}:${s.line}`);
      }
    }
  }
  console.log(path.basename(root), JSON.stringify(n));
  for (const k of Object.keys(n)) total[k] = (total[k] || 0) + n[k];
}
console.log('total', JSON.stringify(total));
for (const k of Object.keys(misses).sort()) console.log(k, misses[k].length, misses[k].slice(0, 12).join(' '));
