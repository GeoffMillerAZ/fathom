'use strict';
const native = require('./native.cjs');
const { predictedSkip } = require('./skip.cjs');
const { pair } = require('./pairs.cjs');
const { ts } = native;
const { extname } = require('node:path');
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
function reshape(row, edit, tag, seq, same = false, nested = false, rejectSkip = () => {}) {
  const { file, sf, entry, eligible } = row;
  const text = sub(sf.text, edit.start, edit.end, edit.text);
  const skip = predictedSkip(Buffer.from(text));
  if (skip) {
    rejectSkip(extname(file).slice(1),text,skip);
    return {skip};
  }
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
    return matches.length === 1 ? { ...pair(n, sf, left, matches[0], parsed.sf, right), base: row.filename } : null;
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
  return {files:[['a',left],['b',right]],pairs:[{...expected,role:'owner-context',base:null}]};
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
function editFor(row, mode, rnd) {
  const entry = row.entry;
  if (mode === 'signature' && entry.node.name && entry.node.name.kind !== ts.SyntaxKind.PrivateIdentifier) {
    return { start: entry.node.name.getStart(row.sf), end: entry.node.name.end, text: 'lxSignatureProbe' };
  }
  if (mode === 'body') return bodyEdit(row,rnd);
  if (mode === 'context') return { start: 0, end: 0, text: '"lx context probe";\n' };
  if (mode === 'lf-offset') return { start: 0, end: 0, text: '// déplacement\n\n' };
  if (mode === 'crlf-offset') return { start: 0, end: 0, text: '// déplacement\r\n\r\n' };
  if (mode === 'line') return { start: entry.start, end: entry.start, text: '// ordinary lycée\n' };
  if (mode === 'jsdoc') return { start: entry.start, end: entry.start, text: '/** @deprecated probe */\n' };
  if (mode === 'ts-directive') return { start: entry.start, end: entry.start, text: '// @ts-ignore\n' };
  if (mode === 'block') {
    const candidates = native.tokens(entry.node, row.sf).filter(t => t.start > entry.start && t.end > t.start);
    if (candidates.length) {
      const at = candidates[rnd(candidates.length)].start;
      return { start: at, end: at, text: ' /* comment */ ' };
    }
  }
  return null;
}

function countQualifiedPrimaryPairs(pool,qualifies,predicate) {
  return pool.reduce((total,attempt)=>total+(qualifies(attempt)?attempt.pairs.filter(pair=>!pair.role&&predicate(pair)).length:0),0);
}
function nextQueueRow(queue,bodylessDrawn,reserveBodyless,allowCrossQueueReuse) {
  const items=reserveBodyless?queue.subgroup:queue.rows;
  const pointer=reserveBodyless?(allowCrossQueueReuse?'topUpSubgroupCursor':'subgroupCursor'):'cursor';
  while(queue[pointer]<items.length) {
    const row=items[queue[pointer]++];
    if(queue.attempted.has(row)||reserveBodyless&&!allowCrossQueueReuse&&bodylessDrawn.has(row)) continue;
    queue.attempted.add(row);
    return row;
  }
  return null;
}

function mutation(bar, pop, rejectSkip = () => {}) {
  const seed = { b3: 5403, b5: 5405, b6: 5406 }[bar];
  const allotment = { b3: 14, b5: 20, b6: 11 }[bar];
  const modes = { b3: ['signature','body','context'], b5: ['lf-offset','crlf-offset'],
    b6: ['line','block','jsdoc','ts-directive'] }[bar];
  const rnd = random(seed);
  const rejects = {};
  const add = key => rejects[key] = (rejects[key] || 0) + 1;
  const pool = [];
  const bodylessDrawn = new Set();
  const queues = shapeList.flatMap(shape => modes.map(mode => {
    const rows = shuffle(pop.filter(row => row.entry.shape === shape),rnd);
    const subgroup = mode === 'body' ? [] : rows.filter(row => row.entry.bodyless);
    return {shape,mode,rows,subgroup,cursor:0,subgroupCursor:0,topUpSubgroupCursor:0,attempted:new Set(),accepted:0};
  }));

  function take(queue, reserveBodyless = false, qualifiedOnly = false, allowCrossQueueReuse = false) {
    const mode = queue.mode;
    while (true) {
      const row=nextQueueRow(queue,bodylessDrawn,reserveBodyless,allowCrossQueueReuse);
      if(!row) return false;
      const edit = editFor(row,mode,rnd);
      if (!edit) { add('no-site'); continue; }
      // Top-up runs after all original draws; rejected extra rows cannot allocate
      // skipped-variant controls or shift the original variant prefix.
      const attempt = reshape(row,edit,bar+'/'+mode,pool.length,bar!=='b3',bar==='b3',qualifiedOnly?()=>{}:rejectSkip);
      if (!attempt) { add('native-refused-or-unstable'); continue; }
      if (attempt.skip) { add('variant-skip:' + attempt.skip); continue; }
      const primary = attempt.pairs[0], truth = primary.expect;
      if (bar === 'b3' ? truth[mode] !== 'different' :
          Object.values(truth).includes('different') || bar === 'b5' && primary.a.span.start_byte === primary.b.span.start_byte) {
        add('native-orientation');
        continue;
      }
      if(qualifiedOnly&&!attempt.files.every(([,content])=>Buffer.byteLength(content)<500000)) {
        add('top-up-size');
        continue;
      }
      queue.accepted++;
      if (primary.a.bodyless && primary.b.bodyless) bodylessDrawn.add(row);
      return attempt;
    }
  }

  function fill(eligible, full, reserveBodyless = false) {
    while (!full()) {
      let progress = false;
      for (const queue of queues) {
        if (full()) break;
        if (eligible(queue)) {
          const attempt=take(queue,reserveBodyless);
          if(attempt) { pool.push(attempt); progress = true; }
        }
      }
      if (!progress) break;
    }
  }

  const bodylessPopulation = pop.filter(row => row.entry.bodyless).length;
  const bodylessTarget = Math.min(30,bodylessPopulation);
  const stratumFull = () => bodylessDrawn.size >= bodylessTarget;
  fill(q=>q.accepted < allotment,stratumFull,true);
  // One viable shape may supply the stratum even when two of its modes have fewer than 30 allotted slots.
  fill(()=>true,stratumFull,true);
  const bodylessReserved = bodylessDrawn.size;
  for (const queue of queues) {
    while (queue.accepted < allotment) {
      const attempt=take(queue);
      if(!attempt) break;
      pool.push(attempt);
    }
  }

  const nominal = queues.length * allotment;
  const unfilledByShape = {};
  for (const queue of queues) {
    if (queue.accepted < allotment) {
      unfilledByShape[queue.shape] = (unfilledByShape[queue.shape] || 0) + allotment - queue.accepted;
    }
  }
  const initial = pool.length;
  const pooledFull = () => pool.length >= nominal;
  // First use other shapes, then use any remaining viable edit streams if the donor set runs out.
  fill(q=>!(q.shape in unfilledByShape),pooledFull);
  fill(()=>true,pooledFull);

  const shapeAccept = {};
  for (const {shape,mode,accepted} of queues) (shapeAccept[shape] ||= {})[mode] = accepted;
  const redistributed=pool.length-initial;
  const unfilled=Math.max(0,nominal-pool.length);
  const qualified=attempt=>attempt.files.every(([,content])=>Buffer.byteLength(content)<500000);
  const primaryPairs=attempt=>attempt.pairs.filter(pair=>!pair.role);
  const countPairs=predicate=>countQualifiedPrimaryPairs(pool,qualified,predicate);
  const bodylessGroup=p=>['function','method'].includes(p.a.shape)&&p.a.bodyless&&p.b.bodyless;
  const groupTopUp=topUpPool(pool,queues,{target:30,count:()=>countPairs(bodylessGroup),
    eligible:q=>['function','method'].includes(q.shape)&&q.mode!=='body',
    draw:q=>take(q,true,true,true),qualifies:attempt=>qualified(attempt)&&primaryPairs(attempt).some(bodylessGroup)});
  const byShape={};
  for(const shape of shapeList) {
    const predicate=p=>p.a.shape===shape;
    const topped=topUpPool(pool,queues,{target:30,count:()=>countPairs(predicate),eligible:q=>q.shape===shape,
      draw:q=>take(q,false,true),qualifies:attempt=>qualified(attempt)&&primaryPairs(attempt).some(predicate)});
    byShape[shape]=topped.added;
  }
  const allocation = { nominal, bodylessPopulation, bodylessReserved, bodylessUniqueDrawn:bodylessDrawn.size,
    unfilledByShape, redistributed, unfilled, topUp:{bodylessGroup:groupTopUp.added,byShape} };
  return { pool, rejects, shapeAccept, allocation };
}
function topUpPool(pool, queues, {target,count,eligible,draw,qualifies}) {
  let total=count(pool), added=0;
  while(total<target) {
    let progress=false;
    for(const queue of queues) {
      if(total>=target) break;
      if(!eligible(queue)) continue;
      const candidate=draw(queue);
      if(!candidate) continue;
      progress=true;
      if(!qualifies(candidate)) continue;
      pool.push(candidate);
      total=count(pool);
      added++;
    }
    if(!progress) break;
  }
  return {count:total,added};
}
module.exports = { mutation, shapeList, reshape, ownerControl, topUpPool, countQualifiedPrimaryPairs, nextQueueRow };
