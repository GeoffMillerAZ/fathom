// Native record of the script rows of a caller table, from the compiler's checker.
//
// usage: NODE_PATH=TOOLS/node_modules node oracle.js TABLES.json SUBJECT_DIR
//
// TOOLS holds typescript and @types/node. A callee is native when the checker gives its type the
// symbol of the table function that @types/node declares. A receiver named posix or win32 is
// another callee. A call without the key argument is classed omitted. Prints the sites as JSON,
// sorted, with the files that do not parse on stderr.
"use strict";
const fs = require("fs");
const path = require("path");
const ts = require("typescript");

const rows = JSON.parse(fs.readFileSync(process.argv[2])).filter((r) => r.dialect === "script");
const root = fs.realpathSync(process.argv[3]);
const extensions = /\.(ts|tsx|mts|cts|js|jsx|mjs|cjs)$/;
const skipped = new Set([".git", "node_modules", "vendor"]);
const files = [];
(function walk(dir) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (!skipped.has(entry.name)) walk(full);
    } else if (entry.isFile() && extensions.test(entry.name)) files.push(full);
  }
})(root);
files.sort();

const types = path.dirname(path.dirname(require.resolve("@types/node/package.json")));
const program = ts.createProgram(files, {
  allowJs: true,
  checkJs: false,
  noEmit: true,
  skipLibCheck: true,
  target: ts.ScriptTarget.ESNext,
  module: ts.ModuleKind.ESNext,
  moduleResolution: ts.ModuleResolutionKind.Bundler,
  moduleDetection: ts.ModuleDetectionKind.Force,
  jsx: ts.JsxEmit.Preserve,
  typeRoots: [types],
  types: ["node"],
});
const checker = program.getTypeChecker();

function bare(node) {
  while (
    ts.isParenthesizedExpression(node) || ts.isNonNullExpression(node) || ts.isAsExpression(node) ||
    ts.isSatisfiesExpression(node) || ts.isTypeAssertionExpression(node)
  ) node = node.expression;
  return node;
}

// rowOf gives the table row whose function the checker says the expression is.
function rowOf(node) {
  const symbol = checker.getTypeAtLocation(node).getSymbol();
  for (const d of (symbol && symbol.declarations) || []) {
    const file = d.getSourceFile().fileName;
    for (const row of rows) {
      if (file.includes("/@types/node/") && path.basename(file) === row.module + ".d.ts" && symbol.name === row.member) {
        return row;
      }
    }
  }
}

// The posix and win32 entry points declare the same symbol and are other callees.
const fromVariant = (node) =>
  ts.isIdentifier(node) && ((checker.getSymbolAtLocation(node) || {}).declarations || []).some((d) => {
    while (d && !ts.isImportDeclaration(d)) d = d.parent;
    return d && /path\/(posix|win32)$/.test(d.moduleSpecifier.text);
  });

const otherReceiver = (node) => {
  if (fromVariant(node)) return true;
  if (!ts.isPropertyAccessExpression(node) && !ts.isElementAccessExpression(node)) return false;
  const object = bare(node.expression);
  const name = ts.isPropertyAccessExpression(object) ? object.name.text : object.getText();
  return name === "posix" || name === "win32";
};

// isUse reports an expression that reads a value, not a name that declares or labels one.
function isUse(node) {
  const p = node.parent;
  if (ts.isPropertyAccessExpression(node) || ts.isElementAccessExpression(node)) return true;
  if (!ts.isIdentifier(node)) return false;
  if (ts.isShorthandPropertyAssignment(p)) return true;
  if (ts.isImportSpecifier(p) || ts.isExportSpecifier(p) || ts.isImportClause(p)) return false;
  return p.name !== node && p.propertyName !== node;
}

const out = [];
const broken = [];
for (const full of files) {
  const source = program.getSourceFile(full);
  if (!source) continue;
  const name = path.relative(root, full).split(path.sep).join("/");
  if (source.parseDiagnostics.length) broken.push(name);
  const bom = fs.readFileSync(source.fileName).subarray(0, 3).equals(Buffer.from([0xef, 0xbb, 0xbf])) ? 3 : 0;
  const offset = (at) => bom + Buffer.byteLength(source.text.slice(0, at));
  const site = (node, row, cls, key) => {
    const record = { path: name, row: row.id, start: offset(node.getStart(source)), end: offset(node.end), class: cls };
    if (key !== undefined) record.key = key;
    out.push(record);
  };
  const classify = (call, row) => {
    const before = call.arguments.slice(0, row.key_arg + 1);
    if (before.some(ts.isSpreadElement)) return ["computed"];
    if (before.length <= row.key_arg) return ["omitted"];
    const arg = bare(before[row.key_arg]);
    if (ts.isStringLiteralLike(arg) || ts.isNumericLiteral(arg)) return ["literal", arg.text];
    return ["computed"];
  };
  const visit = (node) => {
    if (ts.isTypeNode(node) && !ts.isExpressionWithTypeArguments(node)) return;
    if (ts.isInterfaceDeclaration(node) || ts.isTypeAliasDeclaration(node) || ts.isImportDeclaration(node)) return;
    if (ts.isCallExpression(node)) {
      const callee = bare(node.expression);
      const row = rowOf(callee);
      if (row && !otherReceiver(callee)) {
        site(node, row, ...classify(node, row));
        node.arguments.forEach(visit);
        return;
      }
    }
    if (isUse(node)) {
      const row = rowOf(node);
      if (row) {
        if (!otherReceiver(node)) site(node, row, "computed");
        return;
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
}
out.sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : a.start - b.start));
for (const name of broken) console.error("unparsed " + name);
console.log('{"files": null, "sites": [\n' + out.map((r) => " " + JSON.stringify(r)).join(",\n") + "\n]}");
