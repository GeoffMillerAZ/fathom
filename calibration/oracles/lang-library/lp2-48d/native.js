// native.js: the native side of LP2-48d. AWS's own policy model, aws-cdk-lib's aws_iam, reads each statement.
// A policy is found by its shape, a Statement whose members have an Effect. The shape and key rules are written
// here apart from the reader's.
//
//   NODE_PATH=<dir>/node_modules node native.js <corpus-dir> <subject>...
//
// Reads every .json, .yaml, .yml and .template file under <corpus-dir>/<subject> that holds the text Statement
// and writes <corpus-dir>/native.json. The node_modules hold aws-cdk-lib 2.279.0 and yaml 2.x. Bench only.
'use strict';

const fs = require('fs');
const path = require('path');
const YAML = require('yaml');
const iam = require('aws-cdk-lib/aws-iam');

const [corpus, ...subjects] = process.argv.slice(2);

// What follows a slash is cut, and only a service:Name form is printed.
function keyRule(written) {
  const [name, ...rest] = written.split('/');
  if (!/^[A-Za-z0-9-]+:[A-Za-z0-9-]+$/.test(name)) return 'withheld';
  return 'named ' + name + (rest.length ? ' cut' : '');
}

const isMap = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
// An intrinsic is {name, arg}: the long form, or a short tag the loader turned into the long form.
function intrinsic(v) {
  if (!isMap(v)) return null;
  const k = Object.keys(v);
  return k.length === 1 && (k[0] === 'Ref' || k[0] === 'Condition' || k[0].startsWith('Fn::')) ? { name: k[0], arg: v[k[0]] } : null;
}
const plain = (v) => {
  const i = intrinsic(v);
  if (!i) return false;
  if (i.name === 'Ref') return typeof i.arg === 'string' && i.arg !== 'AWS::NoValue';
  if (i.name !== 'Fn::GetAtt') return false;
  return typeof i.arg === 'string' || (i.arg.length === 2 && i.arg.every((a) => typeof a === 'string'));
};
const hasIntrinsic = (v) => {
  if (intrinsic(v)) return true;
  return v !== null && typeof v === 'object' && Object.values(v).some(hasIntrinsic);
};

// build turns a parsed node into a value and remembers where each map starts.
function build(node, starts) {
  if (node === null || node === undefined) return null;
  let v;
  if (YAML.isMap(node)) {
    v = {};
    for (const p of node.items) v[String(p.key.value)] = build(p.value, starts);
  } else if (YAML.isSeq(node)) {
    v = node.items.map((i) => build(i, starts));
  } else {
    v = node.value;
  }
  const tag = node.tag && node.tag.startsWith('!') && !node.tag.startsWith('!!') ? node.tag.slice(1) : null;
  if (tag) v = { [tag === 'Ref' || tag === 'Condition' ? tag : 'Fn::' + tag]: v };
  if (v !== null && typeof v === 'object' && node.range) starts.set(v, node.range[0]);
  return v;
}

const sortStrings = (a) => [...a].sort();

function nativeStatement(st, conditional) {
  let computed = conditional;
  const refs = { resource: 0, principal: 0 };
  const hold = (v, what) => {
    const i = intrinsic(v);
    if (!i) {
      if (v !== null && typeof v === 'object') computed = true;
      return v;
    }
    if (what !== 'action' && plain(v)) {
      refs[what]++;
      return null;
    }
    computed = true;
    return null;
  };
  const list = (v, what) => (Array.isArray(v) ? v : [v]).map((x) => hold(x, what)).filter((x) => x !== null);
  const copy = {};
  for (const [k, v] of Object.entries(st)) {
    if (k === 'Action' || k === 'NotAction') copy[k] = list(v, 'action');
    else if (k === 'Resource' || k === 'NotResource') copy[k] = list(v, 'resource');
    else if (k === 'Principal' || k === 'NotPrincipal') {
      if (isMap(v) && !intrinsic(v)) copy[k] = Object.fromEntries(Object.entries(v).map(([t, x]) => [t, list(x, 'principal')]));
      else copy[k] = hold(v, 'principal');
    } else if (k === 'Condition') {
      if (hasIntrinsic(v)) computed = true;
      else copy[k] = v;
    } else {
      if (hasIntrinsic(v)) computed = true;
      copy[k] = v;
    }
  }
  if (computed) return { computed: true };

  let model;
  try {
    // A statement left with no action, resource or principal after its references are counted gets none.
    const input = {};
    for (const [k, v] of Object.entries(copy)) {
      if (v === null || (Array.isArray(v) && v.length === 0)) continue;
      if (isMap(v) && k.endsWith('Principal')) {
        const kept = Object.entries(v).filter(([, x]) => x.length);
        if (kept.length) input[k] = Object.fromEntries(kept);
        continue;
      }
      input[k] = v;
    }
    if (!input.Action && !input.NotAction) input.Action = ['x:x'];
    model = iam.PolicyStatement.fromJson(input);
    if (!copy.Action && !copy.NotAction) return { refused: 'no action' };
  } catch (e) {
    return { refused: String(e.message).split('\n')[0] };
  }

  const out = { computed: false, effect: model.effect };
  const not = (a, b) => (a in st ? a : b in st ? b : '');
  out.actionElement = not('Action', 'NotAction');
  out.actions = sortStrings(new Set([...model.actions, ...model.notActions].map((a) =>
    a === '*' ? 'all' : /^[A-Za-z0-9-]+:[A-Za-z0-9*?]+$/.test(a) ? 'pattern ' + a : 'withheld')));
  const classOf = (s) => (s === '*' ? 'all' : /[*?]|\$\{/.test(s) ? 'pattern' : 'exact');
  out.resourceElement = not('Resource', 'NotResource');
  const resources = [...model.resources, ...model.notResources].map(classOf);
  for (let i = 0; i < refs.resource; i++) resources.push('reference');
  out.resources = sortStrings(new Set(resources));
  out.principalElement = not('Principal', 'NotPrincipal');
  const principals = [];
  const raw = st[out.principalElement];
  for (const p of [...model.principals, ...model.notPrincipals]) {
    for (const [type, values] of Object.entries(p.policyFragment.principalJson)) {
      for (const v of values) principals.push((typeof raw === 'string' ? '' : type) + ' ' + classOf(v));
    }
  }
  if (typeof raw === 'string' && principals.length === 0) principals.push(' ' + classOf(raw));
  if (plain(raw)) principals.push(' reference');
  else if (isMap(raw)) {
    for (const [type, v] of Object.entries(raw)) for (const x of Array.isArray(v) ? v : [v]) if (plain(x)) principals.push(type + ' reference');
  }
  out.principals = sortStrings(new Set(principals));
  const conditions = model.toStatementJson().Condition || {};
  out.conditions = sortStrings(Object.entries(conditions).map(([op, m]) => op + ': ' + sortStrings(Object.keys(m).map(keyRule)).join(', ')));
  return out;
}

function analyze(file, text) {
  const found = [];
  const counter = new YAML.LineCounter();
  const doc = YAML.parseDocument(text, { lineCounter: counter, uniqueKeys: false, logLevel: 'error' });
  if (doc.errors.length) throw new Error(file + ': ' + doc.errors[0].message.split('\n')[0]);
  const starts = new Map();
  const root = build(doc.contents, starts);
  if (!isMap(root)) return found;

  const branches = (v, conditional, fn) => {
    if (v === null || v === undefined) return;
    const i = intrinsic(v);
    if (i && i.name === 'Ref' && i.arg === 'AWS::NoValue') return;
    if (i && i.name === 'Fn::If') {
      branches(i.arg[1], true, fn);
      branches(i.arg[2], true, fn);
      return;
    }
    fn(v, conditional);
  };
  // isDoc reports a Statement with a member that has an Effect.
  const isDoc = (v) => {
    let found = false;
    const look = (x) => { if (isMap(x) && !intrinsic(x) && x.Effect !== undefined) found = true; };
    branches(v.Statement, false, (list) => {
      if (Array.isArray(list)) list.forEach((i) => branches(i, false, look));
      else look(list);
    });
    return found;
  };
  const document = (v, conditional) => {
    branches(v.Statement, conditional, (list, c) => {
      for (const item of Array.isArray(list) ? list : [list]) {
        branches(item, c, (s, ci) => {
          if (!isMap(s) || intrinsic(s)) return;
          const at = counter.linePos(starts.get(s));
          found.push({ line: at.line, ...nativeStatement(s, ci) });
        });
      }
    });
  };
  const walk = (v, conditional) => {
    if (v === null || typeof v !== 'object') return;
    const i = intrinsic(v);
    if (i) {
      if (i.name === 'Fn::If') {
        walk(i.arg[1], true);
        walk(i.arg[2], true);
      } else if (i.name !== 'Ref') walk(i.arg, true);
      return;
    }
    if (Array.isArray(v)) {
      v.forEach((x) => walk(x, conditional));
      return;
    }
    const read = v.Statement !== undefined && isDoc(v);
    if (read) document(v, conditional);
    for (const [k, x] of Object.entries(v)) if (!(read && k === 'Statement')) walk(x, conditional);
  };

  if (isMap(root.Resources)) {
    for (const r of Object.values(root.Resources)) if (isMap(r)) walk(r.Properties, false);
  } else if (file.endsWith('.json') && root.Statement !== undefined && isDoc(root)) {
    document(root, false);
  }
  return found;
}

const list = (dir) => fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
  const p = path.join(dir, e.name);
  if (e.isDirectory()) return e.name === '.git' ? [] : list(p);
  return e.isFile() && /\.(json|ya?ml|template)$/.test(e.name) ? [p] : [];
});

const out = [];
for (const subject of subjects) {
  for (const p of list(path.join(corpus, subject)).sort()) {
    const text = fs.readFileSync(p, 'utf8');
    if (!text.includes('Statement')) continue;
    const file = path.relative(corpus, p);
    const statements = analyze(file, text).sort((a, b) => a.line - b.line);
    out.push({ file, statements });
  }
}
fs.writeFileSync(path.join(corpus, 'native.json'), '[\n' + out.map((f) => JSON.stringify(f)).join(',\n') + '\n]\n');
const all = out.flatMap((f) => f.statements);
process.stderr.write(`statements ${all.length}, computed ${all.filter((s) => s.computed).length}, refused ${all.filter((s) => s.refused).length}\n`);
for (const s of all.filter((x) => x.refused).slice(0, 8)) process.stderr.write('  ' + s.refused + '\n');
