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

function parse(file, raw) {
  let text;
  try { text = typeof raw === 'string' ? raw : decoder.decode(raw); }
  catch { return { reason: 'invalid-utf8' }; }
  const sf = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  const separators = fileSeparators.filter(([,pattern]) => pattern.test(text)).map(([kind]) => kind);
  if (sf.parseDiagnostics.length) return { reason: 'native-parse-refusal', diagnostics: sf.parseDiagnostics.map(d => d.code), separators };
  if (separators.length) return { reason: 'file-line-separator', separators, sf };
  return { sf };
}

function tokens(node, sf, protectTemplates = true, markers = true, out = []) {
  if (node.kind === ts.SyntaxKind.EndOfFileToken || ts.isJSDoc(node)) return out;
  const start = node.getStart(sf);
  if (node.end <= start) return out;
  if (protectTemplates && templateKinds.has(node.kind)) {
    out.push({ kind: 'template', text: sf.text.slice(start, node.end), start, end: node.end });
    return out;
  }
  const children = node.getChildren(sf);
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

function list(sf, splitMembers = []) {
  const entries = [];
  const bridges = bridgeComments(sf);
  function visit(node) {
    let shape, reason, name = node.name, body, statement;
    if (ts.isFunctionDeclaration(node)) {
      shape = 'function';
      body = node.body;
    } else if (ts.isMethodDeclaration(node) || ts.isGetAccessor(node) || ts.isSetAccessor(node) ||
               ts.isConstructorDeclaration(node) || ts.isMethodSignature(node)) {
      shape = 'method';
      body = node.body;
      if (ts.isConstructorDeclaration(node)) name = node.getChildren(sf).find(t => t.kind === ts.SyntaxKind.ConstructorKeyword);
      const inInterface = ts.isInterfaceDeclaration(node.parent);
      if (inInterface && (ts.isGetAccessor(node) || ts.isSetAccessor(node))) reason = 'interface-accessor';
      else if (!ts.isClassLike(node.parent) && !(inInterface && ts.isMethodSignature(node))) reason = 'method-outside-class-or-interface';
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
      else if (ts.isModuleBlock(statement.parent) && !mods(statement).some(m => m.kind === ts.SyntaxKind.ExportKeyword)) reason = 'unexported-namespace-variable';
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
      const owner = ownerLabels(node, sf, true);
      const textName = name?.getText(sf);
      const lines = new Set([start, name?.getStart(sf), ...mods(node).map(m => m.getStart(sf))].filter(Number.isInteger)
        .map(offset => sf.getLineAndCharacterOfPosition(offset).line + 1));
      const key = JSON.stringify([owner, shape, node.kind, textName]);
      entries.push({ node, shape, key, name: textName, start, end, lines, reason, owner, body, bodyless, statement });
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
  region.context.push(['extension', sf.fileName.split('.').at(-1)], ['module', !!sf.externalModuleIndicator],
    ['owners', ownerLabels(node, sf, false)], ['prologues', [directives(sf, sf), ...enclosing.reverse()]]);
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
module.exports = { ts, kindSets, parse, list, tokens, streams, same, groups, visible, isAmbient };
