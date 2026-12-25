// Lists the declarations of one TypeScript file with the TypeScript compiler: the name, the first and last line, and
// flags. It never uses fathom's code. Run: NODE_PATH=DIR/node_modules node natives.cjs FILE
//
// The mapping, fixed before the first run:
//   Function, class, interface, type alias and enum declarations at any depth, by their own name.
//   Members of a class, an interface or a type alias literal, and enum members: "Owner.name". A constructor
//   parameter with a modifier is a member. Index, call and construct signatures are none, and neither is a property
//   with a computed or quoted name.
//   A type alias that is a union, an intersection or in parentheses gives its method signatures only. A method
//   signature of any other type literal is "name".
//   Each name a variable statement of the file binds, or an exported one of a namespace.
//   Methods and function values of an object literal such a variable holds: "variable.name".
//   describe, it and test called with a title and a function: the titles from the outermost call, each quoted with
//   its quotes escaped.
//   A declaration runs from getStart, so from its first decorator, to getEnd. Leading comments are not part.
const ts = require("typescript");
const fs = require("fs");

const file = process.argv[2];
const text = fs.readFileSync(file, "utf8");
const kind = file.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS;
const sf = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, kind);
if (sf.parseDiagnostics.length) process.exit(3);

const feeds = [];
for (let i = text.indexOf("\n"); i >= 0; i = text.indexOf("\n", i + 1)) feeds.push(i);
const line = (pos) => {
  let lo = 0, hi = feeds.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (feeds[mid] < pos) lo = mid + 1;
    else hi = mid;
  }
  return lo + 1;
};
const out = [];
const add = (name, node, flags, from) =>
  out.push({ name, first: line((from || node).getStart(sf)), last: line(Math.max(node.getEnd() - 1, 0)), flags });
const isFn = (e) => e && (ts.isArrowFunction(e) || ts.isFunctionExpression(e));
const nameOf = (n) => n && (ts.isIdentifier(n) || ts.isPrivateIdentifier(n) ? n.text : n.getText(sf));
const decorated = (n) => (ts.canHaveDecorators(n) && (ts.getDecorators(n) || []).length ? ["decorator"] : []);
const overloaded = (n, siblings) =>
  !n.body && siblings.filter((s) => s.kind === n.kind && nameOf(s.name) === nameOf(n.name)).length > 1 ? ["overload"] : [];

const listed = new Set();

function members(owner, list, inClass) {
  const flags = inClass ? ["member"] : [];
  for (const m of list) {
    listed.add(m);
    if ((ts.isPropertyDeclaration(m) || ts.isPropertySignature(m)) && !ts.isIdentifier(m.name) && !ts.isPrivateIdentifier(m.name))
      continue;
    if (ts.isConstructorDeclaration(m)) {
      add(owner + ".constructor", m, [...flags, ...overloaded(m, list)]);
      for (const p of m.parameters)
        if (ts.isIdentifier(p.name) && ts.getModifiers(p)?.length) add(owner + "." + p.name.text, p, [...flags, ...decorated(p)]);
    } else if (
      ts.isMethodDeclaration(m) || ts.isGetAccessorDeclaration(m) || ts.isSetAccessorDeclaration(m) ||
      ts.isMethodSignature(m) || ts.isPropertyDeclaration(m) || ts.isPropertySignature(m)
    ) {
      const extra = [...decorated(m)];
      if (ts.isMethodDeclaration(m)) extra.push(...overloaded(m, list));
      if (ts.isMethodSignature(m) && list.filter((s) => ts.isMethodSignature(s) && nameOf(s.name) === nameOf(m.name)).length > 1)
        extra.push("overload");
      if (ts.isPropertyDeclaration(m) && isFn(m.initializer)) extra.push("arrow");
      add(owner + "." + nameOf(m.name), m, [...flags, ...extra]);
    }
  }
}

function literals(owner, type, direct) {
  if (ts.isTypeLiteralNode(type)) members(owner, direct ? type.members : type.members.filter(ts.isMethodSignature), false);
  else if (ts.isUnionTypeNode(type) || ts.isIntersectionTypeNode(type)) type.types.forEach((t) => literals(owner, t));
  else if (ts.isParenthesizedTypeNode(type)) literals(owner, type.type);
}

function variables(statement) {
  const list = statement.declarationList.declarations;
  list.forEach((d, i) => {
    const node = list.length === 1 ? statement : d;
    const from = i === 0 ? statement : d;
    const bind = (n) => {
      if (ts.isIdentifier(n)) add(n.text, node, isFn(d.initializer) ? ["arrow"] : [], from);
      else n.elements.forEach((e) => ts.isBindingElement(e) && bind(e.name));
    };
    bind(d.name);
    let value = d.initializer;
    while (value && (ts.isAsExpression(value) || ts.isParenthesizedExpression(value) || ts.isSatisfiesExpression?.(value)))
      value = value.expression;
    if (value && ts.isIdentifier(d.name) && ts.isObjectLiteralExpression(value))
      for (const p of value.properties) {
        if (ts.isMethodDeclaration(p)) add(d.name.text + "." + nameOf(p.name), p, []);
        else if (ts.isPropertyAssignment(p) && isFn(p.initializer))
          add(d.name.text + "." + nameOf(p.name), p, ["arrow"]);
      }
  });
}

const exported = (n) => ts.getModifiers(n)?.some((m) => m.kind === ts.SyntaxKind.ExportKeyword);

function walk(node, titles) {
  if (ts.isFunctionDeclaration(node) && node.name) {
    add(node.name.text, node, overloaded(node, [...node.parent.statements || []].filter(ts.isFunctionDeclaration)));
  } else if ((ts.isClassDeclaration(node) || ts.isClassExpression(node)) && node.name) {
    add(node.name.text, node, decorated(node));
    members(node.name.text, node.members, true);
  } else if (ts.isInterfaceDeclaration(node)) {
    add(node.name.text, node, []);
    members(node.name.text, node.members, false);
  } else if (ts.isTypeAliasDeclaration(node)) {
    add(node.name.text, node, []);
    literals(node.name.text, node.type, true);
  } else if (ts.isEnumDeclaration(node)) {
    add(node.name.text, node, []);
    for (const m of node.members) add(node.name.text + "." + nameOf(m.name), m, []);
  } else if (ts.isVariableStatement(node) && (ts.isSourceFile(node.parent) || exported(node))) {
    if (ts.isSourceFile(node.parent) || ts.isModuleBlock(node.parent)) variables(node);
  } else if (ts.isMethodSignature(node) && !listed.has(node)) {
    add(nameOf(node.name), node, []);
  } else if (ts.isCallExpression(node)) {
    let callee = node.expression;
    const step = ts.isPropertyAccessExpression(callee) && callee.name.text === "step";
    if (ts.isPropertyAccessExpression(callee)) callee = callee.expression;
    const [title, body] = node.arguments;
    if (!step && ts.isIdentifier(callee) && /^(describe|it|test)$/.test(callee.text) && title &&
        ts.isStringLiteral(title) && !title.getText(sf).includes("\\") && isFn(body)) {
      titles = [...titles, JSON.stringify(title.text)];
      add(titles.join(" "), node, []);
    }
  }
  ts.forEachChild(node, (child) => walk(child, titles));
}
walk(sf, []);

// A line is trivia when nothing but white space and comments stands on it.
const comment = new Uint8Array(text.length);
const mark = (ranges) => (ranges || []).forEach((r) => comment.fill(1, r.pos, r.end));
(function visit(node) {
  mark(ts.getLeadingCommentRanges(text, node.pos));
  mark(ts.getTrailingCommentRanges(text, node.end));
  node.getChildren(sf).forEach(visit);
})(sf);
const trivia = [];
let number = 1, only = true;
for (let i = 0; i <= text.length; i++) {
  if (i === text.length || text[i] === "\n") {
    if (only) trivia.push(number);
    number++;
    only = true;
  } else if (!comment[i] && !/\s/.test(text[i])) only = false;
}
process.stdout.write(JSON.stringify({ decls: out, trivia }));
