'use strict';
const native = require('./native.cjs');
const { pair } = require('./pairs.cjs');
const { ts } = native;
const shapeList = ['class', 'enum', 'function', 'function-variable', 'interface', 'method', 'type', 'variable'];

function random(seed) {
  let s = seed | 0;
  return n => {
    s ^= s << 13;
    s ^= s >>> 17;
    s ^= s << 5;
    return (s >>> 0) % n;
  };
}
function shuffle(list, rnd) {
  const out = [...list];
  for (let i = out.length - 1; i > 0; i--) {
    const j = rnd(i + 1);
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}
const sub = (file, start, end, add) => file.slice(0, start) + add + file.slice(end);
const stableTree = (sf) => {
  const nodes = [];
  function visit(n) {
    nodes.push(n.kind);
    ts.forEachChild(n, visit);
    nodes.push(-n.kind);
  }
  visit(sf);
  return [nodes, native.tokens(sf, sf).map(native.visible)];
};
const sameTree = (a,b) => native.same(stableTree(a), stableTree(b));
function reshape(row, edit, tag, seq, same = false, nested = false) {
  const { file, sf, entry, eligible } = row;
  const text = sub(sf.text, edit.start, edit.end, edit.text);
  const parsed = native.parse(file, text);
  if (!parsed.sf || same && !sameTree(sf, parsed.sf)) return null;
  const amended = native.list(parsed.sf).filter(n => !n.reason);
  const left = tag + '/' + seq + '/a/' + file, right = tag + '/' + seq + '/b/' + file;
  function compare(n) {
    let start = n.start;
    if (edit.end <= start && (edit.start < start || edit.end === edit.start)) {
      start += edit.text.length - (edit.end - edit.start);
    }
    const matches = amended.filter(m => m.shape === n.shape && m.start === start);
    return matches.length === 1 ? pair(n, sf, left, matches[0], parsed.sf, right) : null;
  }
  const target = compare(entry);
  if (!target) return null;
  const pairs = [target];
  if (nested && edit.start < edit.end) {
    const edited = eligible.filter(n => n.start <= edit.start && edit.end <= n.end)
      .sort((a,b) => (a.end-a.start) - (b.end-b.start));
    const leaf = edited[0];
    const scope = leaf && (leaf.statement?.parent || leaf.node.parent);
    if (scope && (edited.length > 1 || !ts.isSourceFile(scope) && !ts.isModuleBlock(scope))) {
      const roles = new Map(edited.map((n,index) => [n,index ? 'enclosing' : 'edited-descendant']));
      const parents = new Set(edited.map(n => n.node.parent));
      for (const n of eligible) {
        if (parents.has(n.node.parent) && !roles.has(n)) roles.set(n,'sibling');
      }
      roles.delete(entry);
      for (const [n,role] of roles) {
        const related = compare(n);
        if (!related) return null;
        const unchangedAncestor = role === 'enclosing' && related.expect.body !== 'different';
        const changedSibling = role === 'sibling' && Object.values(related.expect).includes('different');
        if (unchangedAncestor || changedSibling) return null;
        pairs.push({...related,role});
      }
    }
  }
  return { files: [[left, sf.text], [right, text]], pairs };
}

function ownerControl() {
  const file = 'owner-control.ts';
  const left = 'class Before { ownerProbe() { return 1; } }\n';
  const right = left.replace('Before','After');
  const a = native.parse(file,left).sf, b = native.parse(file,right).sf;
  const method = sf => native.list(sf).find(n => !n.reason && n.name === 'ownerProbe');
  const expected = pair(method(a),a,'a',method(b),b,'b');
  return {files:[['a',left],['b',right]],pairs:[{...expected,role:'owner-context'}]};
}

function bodyEdit(row, rnd) {
  const { sf, entry } = row;
  if (!entry.body) return null;
  const [start,end] = entry.body;
  const leaves = native.tokens(entry.node, sf).filter(t => t.start >= start && t.end <= end);
  const edits = [];
  for (const t of leaves) {
    switch (t.kind) {
      case ts.SyntaxKind.NumericLiteral:
        edits.push({ start: t.start, end: t.end, text: '73129' });
        break;
      case ts.SyntaxKind.StringLiteral:
        edits.push({ start: t.start, end: t.end, text: '"lx body edit"' });
        break;
      case ts.SyntaxKind.Identifier:
        edits.push({ start: t.start, end: t.end, text: 'lxBodyEdit' });
        break;
      case ts.SyntaxKind.TrueKeyword:
        edits.push({ start: t.start, end: t.end, text: 'false' });
        break;
      case ts.SyntaxKind.FalseKeyword:
        edits.push({ start: t.start, end: t.end, text: 'true' });
        break;
    }
  }
  return edits.length ? edits[rnd(edits.length)] : null;
}
function mutation(bar, pop) {
  const seed = { b3: 5403, b5: 5405, b6: 5406 }[bar];
  const rnd = random(seed);
  const rejects = {};
  const add = key => rejects[key] = (rejects[key] || 0) + 1;
  const pool = [];
  const shapeAccept = {};
  const modes = { b3: ['signature','body','context'], b5: ['lf-offset','crlf-offset'],
    b6: ['line','block','jsdoc','ts-directive'] }[bar];
  for (const shape of shapeList) {
    for (const mode of modes) {
      const cohort = shuffle(pop.filter(row => row.entry.shape === shape),rnd);
      let accepted = 0;
      for (const row of cohort) {
        if (accepted >= (bar === 'b3' ? 14 : bar === 'b5' ? 20 : 11)) break;
        const entry = row.entry;
        let edit;
        if (mode === 'signature' && entry.node.name && entry.node.name.kind !== ts.SyntaxKind.PrivateIdentifier) {
          edit = { start: entry.node.name.getStart(row.sf), end: entry.node.name.end, text: 'lxSignatureProbe' };
        } else if (mode === 'body') edit = bodyEdit(row,rnd);
        else if (mode === 'context') edit = { start: 0, end: 0, text: '"lx context probe";\n' };
        else if (mode === 'lf-offset') edit = { start: 0, end: 0, text: '// déplacement\n\n' };
        else if (mode === 'crlf-offset') edit = { start: 0, end: 0, text: '// déplacement\r\n\r\n' };
        else if (mode === 'line') edit = { start: entry.start, end: entry.start, text: '// ordinary lycée\n' };
        else if (mode === 'jsdoc') edit = { start: entry.start, end: entry.start, text: '/** @deprecated probe */\n' };
        else if (mode === 'ts-directive') edit = { start: entry.start, end: entry.start, text: '// @ts-ignore\n' };
        else if (mode === 'block') {
          const candidates = native.tokens(entry.node, row.sf).filter(t => t.start > entry.start && t.end > t.start);
          if (candidates.length) {
            const at = candidates[rnd(candidates.length)].start;
            edit = { start: at, end: at, text: ' /* comment */ ' };
          }
        }
        if (!edit) { add('no-site'); continue; }
        const attempt = reshape(row, edit, bar + '/' + mode, pool.length, bar !== 'b3', bar === 'b3');
        if (!attempt) { add('native-refused-or-unstable'); continue; }
        const truth = attempt.pairs[0].expect;
        if (bar === 'b3' ? truth[mode] !== 'different' :
            Object.values(truth).includes('different') || bar === 'b5' && attempt.pairs[0].a.span.start_byte === attempt.pairs[0].b.span.start_byte) {
          add('native-orientation'); continue;
        }
        accepted++;
        pool.push(attempt);
      }
      (shapeAccept[shape] ||= {})[mode] = accepted;
    }
  }
  return { pool, rejects, shapeAccept };
}
module.exports = { mutation, shapeList, reshape, ownerControl };
