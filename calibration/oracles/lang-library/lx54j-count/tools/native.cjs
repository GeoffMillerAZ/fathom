'use strict';
const ts = require(require('node:path').join(process.env.FATHOM_LX54E_RUNTIME, 'tools/typescript'));

const kindSets = {
  function: ['JSFunc', 'JSHook', 'JSComponent'],
  method: ['JSMethod'],
  class: ['JSClass', 'JSClassComponent'],
  interface: ['TSInterface'],
  type: ['TSType'],
  enum: ['TSEnum'],
  variable: ['JSConst', 'JSComponent', 'JSHook'],
  'function-variable': ['JSConst', 'JSFunc', 'JSComponent', 'JSHook'],
  'assignment-function': ['JSFunc'],
  'assignment-value': ['JSConst'],
  'prototype-method': ['JSMethod'],
};
const templateKinds = new Set([ts.SyntaxKind.TemplateExpression, ts.SyntaxKind.NoSubstitutionTemplateLiteral]);
const terminatedKinds = new Set([
  'VariableStatement', 'ExpressionStatement', 'ReturnStatement', 'ThrowStatement', 'BreakStatement',
  'ContinueStatement', 'DebuggerStatement', 'DoStatement', 'ImportDeclaration', 'ImportEqualsDeclaration',
  'ExportDeclaration', 'ExportAssignment', 'NamespaceExportDeclaration', 'TypeAliasDeclaration',
  'PropertyDeclaration',
].map(name => ts.SyntaxKind[name]));
const fileSeparators = [
  ['bare-cr', /\r(?!\n)/u], ['line-separator', /\u2028/u], ['paragraph-separator', /\u2029/u],
];
const decoder = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
function mods(node) { return ts.canHaveModifiers(node) ? ts.getModifiers(node) || [] : []; }

function jsDiagnostics(sf) {
  const options = { allowJs: true, noResolve: true, noLib: true,
    jsx: ts.JsxEmit.Preserve, target: ts.ScriptTarget.Latest };
  const host = {
    getSourceFile: name => name === sf.fileName ? sf : undefined,
    fileExists: name => name === sf.fileName,
    readFile: name => name === sf.fileName ? sf.text : undefined,
    getDefaultLibFileName: () => '',
    getCurrentDirectory: () => '/',
    getDirectories: () => [],
    getCanonicalFileName: file => file,
    useCaseSensitiveFileNames: () => true,
    getNewLine: () => '\n',
    writeFile: () => { throw Error('read-only native oracle'); },
  };
  return ts.createProgram([sf.fileName],options,host).getSyntacticDiagnostics(sf);
}

const javascript = filename => /\.(?:cjs|mjs|js|jsx)$/.test(filename);

function scriptComment(sf) {
  const matches = [...sf.text.matchAll(/<!--|^[ \t]*-->/gm)];
  if (!matches.length) return false;
  const protectedKinds = new Set(['template','jsx-text',ts.SyntaxKind.StringLiteral,ts.SyntaxKind.RegularExpressionLiteral]);
  const leaves = tokens(sf,sf,true,false);
  const atoms = leaves.filter(t=>protectedKinds.has(t.kind));
  let cursor = 0;
  for (const t of [...leaves,{start:sf.text.length,end:sf.text.length}]) {
    if (t.start>cursor) {
      for (const comment of sf.text.slice(cursor,t.start).matchAll(/\/\/[^\r\n]*|\/\*[\s\S]*?\*\//g)) {
        const start = cursor+comment.index;
        atoms.push({start,end:start+comment[0].length});
      }
    }
    cursor = Math.max(cursor,t.end);
  }
  return matches.some(m=>!atoms.some(t=>t.start<=m.index+(m[0].length-m[0].trimStart().length) &&
    m.index+m[0].length<=t.end));
}

function parse(file, raw) {
  let text;
  try { text = typeof raw === 'string' ? raw : decoder.decode(raw); }
  catch { return { reason: 'invalid-utf8' }; }
  if (text.charCodeAt(0) === 0xfeff) return { reason:'byte-order-mark' };
  const js = javascript(file);
  const kind = js ? (file.endsWith('.jsx') ? ts.ScriptKind.JSX : ts.ScriptKind.JS) : ts.ScriptKind.TSX;
  const sf = ts.createSourceFile(file,text,ts.ScriptTarget.Latest,true,kind);
  const diagnostics = js ? jsDiagnostics(sf) : sf.parseDiagnostics;
  const separators = fileSeparators.filter(([,pattern])=>pattern.test(text)).map(([kind])=>kind);
  const legacy = js && scriptComment(sf);
  if (diagnostics.length) return {reason:'native-parse-refusal',diagnostics:diagnostics.map(d=>d.code),separators,legacy};
  if (separators.length) return {reason:'file-line-separator',separators,legacy};
  if (legacy) return {reason:'legacy-script-comment',legacy};
  return {sf};
}

function tokens(node, sf, protectTemplates = true, markers = true, out = []) {
  if (ts.isJsxText(node)) {
    const start = node.getFullStart();
    if (node.end>start) out.push({kind:'jsx-text',text:sf.text.slice(start,node.end),start,end:node.end});
    return out;
  }
  if (node.kind === ts.SyntaxKind.EndOfFileToken || ts.isJSDoc(node)) return out;
  const start = node.getStart(sf);
  if (node.end <= start) return out;
  if (protectTemplates && templateKinds.has(node.kind)) {
    out.push({ kind: 'template', text: sf.text.slice(start, node.end), start, end: node.end });
    return out;
  }
  if (ts.isJsxOpeningFragment(node) || ts.isJsxClosingFragment(node)) {
    const from = node.getStart(sf), end = node.end;
    if (ts.isJsxOpeningFragment(node)) {
      out.push({ kind: ts.SyntaxKind.LessThanToken, text: '<', start: from, end: from + 1 });
    } else {
      out.push({ kind: ts.SyntaxKind.LessThanSlashToken, text: '</', start: from, end: from + 2 });
    }
    out.push({ kind: ts.SyntaxKind.GreaterThanToken, text: '>', start: end - 1, end });
    return out;
  }
  const children = [];
  if (ts.isJsxElement(node) || ts.isJsxFragment(node)) ts.forEachChild(node, child => { children.push(child); });
  else children.push(...node.getChildren(sf));
  if (ts.isToken(node) || children.length === 0) {
    out.push({ kind: node.kind, text: sf.text.slice(start, node.end), start, end: node.end });
    return out;
  }
  for (const child of children) tokens(child, sf, protectTemplates, markers, out);
  const bodyless = (ts.isFunctionDeclaration(node) || ts.isMethodDeclaration(node) || ts.isConstructorDeclaration(node)) && !node.body;
  const memberSeparator = ts.isMethodSignature(node) || ts.isPropertySignature(node) || ts.isCallSignatureDeclaration(node) ||
    ts.isConstructSignatureDeclaration(node) || ts.isIndexSignatureDeclaration(node);
  if (markers && (terminatedKinds.has(node.kind) || bodyless || memberSeparator)) {
    const last = out.at(-1);
    if (last?.kind !== ts.SyntaxKind.SemicolonToken && !(memberSeparator && last?.kind === ts.SyntaxKind.CommaToken)) {
      out.push({ kind: 'statement-end', text: '', start: node.end, end: node.end });
    }
  }
  return out;
}

function bridgeComments(sf) {
  const ranges = [];
  const templateRanges = [];
  function collectTemplateSpans(n) {
    if (ts.isTemplateExpression(n)) templateRanges.push([n.getStart(sf), n.end, n]);
    ts.forEachChild(n, collectTemplateSpans);
  }
  collectTemplateSpans(sf);
  const leaves = tokens(sf, sf, false, false);
  const line = offset => sf.getLineAndCharacterOfPosition(offset).line;
  for (let i = 1; i < leaves.length; i++) {
    const lo = leaves[i - 1].end, hi = leaves[i].start;
    if (lo >= hi || line(lo) === line(hi)) continue;
    const gap = sf.text.slice(lo, hi);
    for (const match of gap.matchAll(/\/\/[^\r\n]*|\/\*[\s\S]*?\*\//g)) {
      if (!match[0].startsWith('/*')) continue;
      const start = lo + match.index, end = start + match[0].length;
      if (line(lo) !== line(start) || line(hi) !== line(end) || line(start) === line(end)) continue;
      const enclosing = templateRanges.findLast(([from,to]) => from <= start && end <= to);
      ranges.push([start, end, enclosing?.[2]]);
    }
  }
  return ranges;
}

function enclosingTemplate(node) {
  for (let p = node.parent; p; p = p.parent) {
    if (ts.isTemplateExpression(p)) return p;
  }
  return undefined;
}

function ownerLabels(node, sf, forIdentity) {
  const names = [];
  for (let p = node.parent; p && p !== sf; p = p.parent) {
    const contextOwner = ts.isClassLike(p) || ts.isModuleDeclaration(p);
    if (contextOwner || forIdentity && (ts.isFunctionLike(p) || ts.isInterfaceDeclaration(p) || ts.isTypeAliasDeclaration(p))) {
      names.push(p.name?.getText(sf) || (ts.isVariableDeclaration(p.parent) ? p.parent.name.getText(sf) : '<anonymous>'));
    }
  }
  return names.reverse();
}
function isAmbient(node, sf) {
  for (let p = node; p && p !== sf; p = p.parent) {
    if (p.flags & ts.NodeFlags.Ambient || mods(p).some(m => m.kind === ts.SyntaxKind.DeclareKeyword)) return true;
  }
  return false;
}
function classMemberBody(node, sf) {
  const children = node.getChildren(sf);
  const open = children.find(t => t.kind === ts.SyntaxKind.OpenBraceToken);
  const close = children.findLast(t => t.kind === ts.SyntaxKind.CloseBraceToken);
  if (!open || !close) throw new Error('missing native class/interface/enum braces');
  return [open.getStart(sf), close.end];
}

const callable = n => ts.isArrowFunction(n) || ts.isFunctionExpression(n);

function assignment(node,sf) {
  if (!javascript(sf.fileName) || !ts.isBinaryExpression(node) ||
      node.operatorToken.kind!==ts.SyntaxKind.EqualsToken ||
      !ts.isPropertyAccessExpression(node.left) || !ts.isIdentifier(node.left.name)) return null;
  const lhs = node.left.expression;
  const owner = lhs.getText(sf), name = node.left.name;
  const commons = owner==='exports' || owner==='module.exports';
  const prototype = ts.isPropertyAccessExpression(lhs) && ts.isIdentifier(lhs.expression) && lhs.name.getText(sf)==='prototype';
  const direct = ts.isExpressionStatement(node.parent) && ts.isSourceFile(node.parent.parent);
  const rhs = node.right;
  const bound = callable(rhs);
  const wrapped = commons && ts.isCallExpression(rhs) && rhs.arguments.some(callable);
  let reason = null;
  if (!direct) reason = ts.isBinaryExpression(node.parent) ? 'assignment-chain' : 'assignment-not-direct';
  else if (node.left.getText(sf)==='module.exports') reason = 'whole-module-export';
  else if (!(commons || prototype || ts.isIdentifier(lhs))) reason = 'assignment-unproved-target';
  else if (ts.isBinaryExpression(rhs) && rhs.operatorToken.kind===ts.SyntaxKind.EqualsToken) reason = 'assignment-chain';
  else if (wrapped) reason = 'assignment-call-wrapper';
  else if (!commons && !bound) reason = 'assignment-not-admitted';
  return {name,body:bound ? rhs.body : rhs,binding:owner,
    shape:bound || wrapped ? (prototype ? 'prototype-method':'assignment-function') : 'assignment-value',reason};
}

function pragmas(sf) {
  const supported = new Set(['jsx','jsxfrag','jsxruntime','jsximportsource']);
  const ranges = new Map();
  for (const [name,items] of sf.pragmas || []) {
    if (!supported.has(name)) continue;
    for (const {range} of Array.isArray(items)?items:[items]) ranges.set(range.pos,range.end);
  }
  const marks = [];
  for (const [start,end] of [...ranges].sort((a,b)=>a[0]-b[0])) {
    for (const m of sf.text.slice(start,end).matchAll(/@(jsxRuntime|jsxImportSource|jsxFrag|jsx)[ \t]+([^\s*]+)(?=\s|\*|$)/gi)) {
      marks.push([m[1],m[2]]);
    }
  }
  return marks;
}

function list(sf, splitMembers = []) {
  const entries = [];
  const bridges = bridgeComments(sf);
  function visit(node) {
    let shape, reason, name = node.name, body, statement, binding;
    const assignmentNode = assignment(node,sf);
    if (assignmentNode) {
      ({shape,reason,name,body,binding} = assignmentNode);
    } else if (ts.isFunctionDeclaration(node)) {
      shape = 'function';
      body = node.body;
    } else if (ts.isMethodDeclaration(node) || ts.isGetAccessor(node) || ts.isSetAccessor(node) ||
               ts.isConstructorDeclaration(node) || ts.isMethodSignature(node)) {
      shape = 'method';
      body = node.body;
      if (ts.isConstructorDeclaration(node)) name = node.getChildren(sf).find(t => t.kind === ts.SyntaxKind.ConstructorKeyword);
      if (!ts.isClassLike(node.parent) && !(ts.isMethodSignature(node) && ts.isInterfaceDeclaration(node.parent))) reason = 'method-outside-class-or-interface';
      if (ts.isClassExpression(node.parent) || ts.isClassDeclaration(node.parent) && !node.parent.name) reason = 'anonymous-or-expression-class-owner';
    } else if (ts.isClassLike(node)) {
      shape = 'class';
      if (ts.isClassExpression(node)) reason = 'class-expression';
    } else if (ts.isInterfaceDeclaration(node)) shape = 'interface';
    else if (ts.isTypeAliasDeclaration(node)) { shape = 'type'; body = node.type; }
    else if (ts.isEnumDeclaration(node)) shape = 'enum';
    else if (ts.isVariableDeclaration(node)) {
      const callable = node.initializer && (ts.isArrowFunction(node.initializer) || ts.isFunctionExpression(node.initializer));
      shape = callable ? 'function-variable' : 'variable';
      body = callable ? node.initializer.body : node.initializer;
      statement = node.parent.parent;
      if (ts.isBindingPattern(node.name)) reason = 'shared-spec';
      else if (!ts.isVariableStatement(statement) || !(ts.isSourceFile(statement.parent) || ts.isModuleBlock(statement.parent))) reason = 'declarator-outside-module';
      else if (!node.initializer) reason = 'no-initializer';
    } else if (ts.isPropertyDeclaration(node) || ts.isPropertySignature(node) || ts.isEnumMember(node) ||
               (ts.isParameter(node) && ts.isParameterPropertyDeclaration(node, node.parent))) {
      reason = 'field';
      shape = 'member';
    }
    if (shape) {
      const start = node.getStart(sf), end = node.end;
      const bodyless = (shape === 'function' || shape === 'method') && !body;
      if (shape === 'class' || shape === 'interface' || shape === 'enum') body = classMemberBody(node, sf);
      else if (shape === 'type') body = [body.getStart(sf), end];
      else if (body) body = [body.getStart(sf), body.end];
      if (!reason && isAmbient(node, sf)) reason = 'ambient';
      if (!reason && !name) reason = 'anonymous';
      if (!reason && !ts.isIdentifier(name) && !ts.isPrivateIdentifier(name) && name.kind !== ts.SyntaxKind.ConstructorKeyword) reason = 'computed-or-pattern-name';
      if (!reason && shape === 'method' && ts.isClassLike(node.parent) && splitMembers.length > 0) {
        const nameByte = Buffer.byteLength(sf.text.slice(0, name.getStart(sf)));
        if (splitMembers.some(([, , memberStart, memberEnd]) => memberStart <= nameByte && nameByte < memberEnd)) reason = 'split-keyword-boundary';
      }
      if (!reason && bridges.length) {
        const template = enclosingTemplate(node);
        if (bridges.some(([a,b,scope]) => start <= a && b <= end && scope === template)) reason = 'newline-bridging-comment';
      }
      const owner = binding ? [...ownerLabels(node,sf,true),binding] : ownerLabels(node, sf, true);
      const textName = name?.getText(sf);
      const lines = new Set([start, name?.getStart(sf), ...mods(node).map(m => m.getStart(sf))].filter(Number.isInteger)
        .map(offset => sf.getLineAndCharacterOfPosition(offset).line + 1));
      const key = JSON.stringify([owner, shape, node.kind, textName]);
      entries.push({ node, shape, key, name: textName, start, end, lines, reason, owner, body, bodyless, statement, binding });
    }
    ts.forEachChild(node, visit);
  }
  visit(sf);
  return entries;
}

const visible = t => [t.kind, t.text];
function directives(node, sf) {
  const result = [];
  for (const stmt of node.statements || []) {
    if (!ts.isExpressionStatement(stmt) || !ts.isStringLiteral(stmt.expression)) break;
    result.push(...tokens(stmt, sf).map(visible));
  }
  return result;
}
function streams(entry, sf) {
  const { node, body, statement } = entry;
  const region = { body: body ? [] : null, signature: [], context: [] };
  const decoration = (ts.canHaveDecorators(node) ? ts.getDecorators(node) || [] : []).map(d => [d.getStart(sf), d.end]);
  const modifiers = new Set(mods(node).filter(m => m.kind === ts.SyntaxKind.ExportKeyword || m.kind === ts.SyntaxKind.DefaultKeyword)
    .map(m => m.getStart(sf)));
  for (const t of tokens(node, sf)) {
    const owned = (r) => r[0] <= t.start && t.end <= r[1];
    if (modifiers.has(t.start) || decoration.some(owned)) region.context.push(visible(t));
    else if (body && owned(body)) region.body.push(visible(t));
    else region.signature.push(visible(t));
  }
  if (statement && ts.isVariableStatement(statement)) {
    region.context.push(['binding', statement.declarationList.getFirstToken(sf).getText(sf)]);
    for (const m of mods(statement)) {
      if (m.kind === ts.SyntaxKind.ExportKeyword || m.kind === ts.SyntaxKind.DefaultKeyword) region.context.push(['statement-modifier', m.getText(sf)]);
    }
  }
  const enclosing = [];
  for (let p = node.parent; p && p !== sf; p = p.parent) {
    if (ts.isFunctionLike(p) && p.body && ts.isBlock(p.body)) enclosing.push(directives(p.body, sf));
  }
  if (entry.binding) region.context.push(['assignment-target',entry.binding]);
  region.context.push(['extension', sf.fileName.split('.').at(-1)], ['module', !!sf.externalModuleIndicator],
    ['owners', ownerLabels(node, sf, false)], ['prologues', [directives(sf, sf), ...enclosing.reverse()]], ['jsx-pragmas',pragmas(sf)]);
  return region;
}
function groups(entries) {
  const out = new Map();
  for (const entry of entries) {
    if (!out.has(entry.key)) out.set(entry.key, []);
    out.get(entry.key).push(entry);
  }
  return out;
}
module.exports = { ts, kindSets, parse, list, tokens, streams, same, groups, visible, javascript, pragmas };
