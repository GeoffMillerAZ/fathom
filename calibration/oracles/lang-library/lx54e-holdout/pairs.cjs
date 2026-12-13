'use strict';

const path = require('node:path');
const native = require('./native.cjs');
const { predictedSkip } = require('./skip.cjs');
const prettier = require(path.join(process.env.FATHOM_LX54E_RUNTIME, 'tools/prettier'));
const fields = Object.freeze({ body: 'body_fingerprint', signature: 'signature_fingerprint', context: 'context' });

function record(entry, sf, file) {
  function pos(offset) {
    const p = sf.getLineAndCharacterOfPosition(offset);
    return [p.line + 1, Buffer.byteLength(sf.text.slice(sf.getPositionOfLineAndCharacter(p.line, 0), offset)) + 1];
  }
  const [line, col] = pos(entry.start), [endLine, endCol] = pos(entry.end);
  const span = { start_byte: Buffer.byteLength(sf.text.slice(0, entry.start)),
    end_byte: Buffer.byteLength(sf.text.slice(0, entry.end)), line, col, end_line: endLine, end_col: endCol };
  return { file, span, shape: entry.shape, bodyless: entry.bodyless, native:native.streams(entry,sf),
    name: entry.name,
    wireName: entry.shape === 'method' ? entry.node.parent.name.getText(sf) + '.' + entry.name : entry.name,
    kinds: native.kindSets[entry.shape] };
}

function pair(a, sf, ap, b, bf, bp) {
  const x = native.streams(a, sf), y = native.streams(b, bf), expect = {};
  for (const key of Object.keys(fields)) {
    expect[key] = x[key] === null && y[key] === null ? 'absent' : native.same(x[key], y[key]) ? 'equal' : 'different';
  }
  return { a: record(a, sf, ap), b: record(b, bf, bp), expect,
    changedSpan: sf.text.slice(a.start, a.end) !== bf.text.slice(b.start, b.end) };
}

const bump = (obj, k, n = 1) => obj[k] = (obj[k] || 0) + n;
const allowed = sf => native.list(sf).filter(e => !e.reason);

async function formatPool(inputs, supply, rejectSkip = () => {}) {
  const refusals = {}, unpaired = {};
  for (const f of inputs) {
    if (!f.eligible.length) continue;
    const leaves = native.tokens(f.sf, f.sf);
    const commas = leaves.filter(t => t.kind === native.ts.SyntaxKind.CommaToken).map(t => t.end);
    let expanded = '', cursor = 0;
    for (const comma of commas) {
      expanded += f.sf.text.slice(cursor, comma) + '   ';
      cursor = comma;
    }
    expanded += f.sf.text.slice(cursor);
    const expandedSkip = predictedSkip(Buffer.from(expanded));
    if (expandedSkip) {
      rejectSkip(f.ext,expanded,expandedSkip);
      bump(refusals,'expanded-skip:' + expandedSkip);
      bump(unpaired,'expanded-skip:' + expandedSkip,f.eligible.length);
      continue;
    }
    const left = native.parse(f.file, expanded);
    if (!left.sf || !native.same(leaves.map(native.visible), native.tokens(left.sf, left.sf).map(native.visible))) {
      bump(refusals, 'expansion-refused-or-drift');
      bump(unpaired, 'expansion-refused-or-drift', f.eligible.length);
      continue;
    }
    let printed;
    try { printed = await prettier.format(expanded, { parser: 'typescript', filepath: f.file }); }
    catch {
      bump(refusals, 'formatter-refused');
      bump(unpaired, 'formatter-refused', f.eligible.length);
      continue;
    }
    const printedSkip = predictedSkip(Buffer.from(printed));
    if (printedSkip) {
      rejectSkip(f.ext,printed,printedSkip);
      bump(refusals,'printed-skip:' + printedSkip);
      bump(unpaired,'printed-skip:' + printedSkip,f.eligible.length);
      continue;
    }
    const right = native.parse(f.file, printed);
    if (!right.sf) {
      bump(refusals, 'printed-native-refusal');
      bump(unpaired, 'printed-native-refusal', f.eligible.length);
      continue;
    }
    const orig = native.groups(f.eligible), a = native.groups(allowed(left.sf)), b = native.groups(allowed(right.sf));
    const pairs = [];
    for (const n of f.eligible) {
      const old = orig.get(n.key);
      const x = a.get(n.key) || [], y = b.get(n.key) || [];
      if (x.length !== old.length || y.length !== old.length) {
        bump(unpaired, x.length !== old.length ? 'expanded-identity-count' : 'printed-identity-count');
        continue;
      }
      const index = old.indexOf(n);
      if (!native.same(native.streams(n, f.sf), native.streams(x[index], left.sf))) {
        bump(unpaired, 'expansion-stream-drift');
        continue;
      }
      pairs.push({ ...pair(x[index], left.sf, 'a', y[index], right.sf, 'b'), base: f.filename });
    }
    if (pairs.length) supply(f.ext, [['a', expanded], ['b', printed]], pairs);
  }
  return { refusedFiles: refusals, unpaired };
}

module.exports = { record, pair, fields, bump, formatPool };
