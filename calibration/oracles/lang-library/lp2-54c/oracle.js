// Native record of TypeScript and JavaScript environment reads, from the compiler's checker.
//
// usage: NODE_PATH=TOOLS/node_modules node oracle.js SUBJECT_DIR
//
// TOOLS holds typescript and @types/node. An environment is what the checker resolves to the env
// property of Node's Process interface. A name `process` that the checker resolves to anything
// else is recorded as unresolved. Prints the sites as JSON, sorted, with the files that do not
// parse on stderr.
"use strict";
const fs = require("fs");
const path = require("path");
const ts = require("typescript");

const root = fs.realpathSync(process.argv[2]);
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

const fromNode = (d) => d.getSourceFile().fileName.includes("/@types/node/");
const inProcess = (symbol) =>
  (symbol.declarations || []).some(
    (d) => fromNode(d) && ts.isInterfaceDeclaration(d.parent) && d.parent.name.text === "Process",
  );

function bare(node) {
  while (
    ts.isParenthesizedExpression(node) || ts.isNonNullExpression(node) || ts.isAsExpression(node) ||
    ts.isSatisfiesExpression(node) || ts.isTypeAssertionExpression(node)
  ) node = node.expression;
  return node;
}
function outer(node) {
  while (node.parent && !ts.isSourceFile(node.parent) && node.parent.expression === node && bare(node.parent) !== node.parent) {
    node = node.parent;
  }
  return node;
}
const accessName = (node) => {
  if (ts.isPropertyAccessExpression(node)) return node.name.text;
  if (ts.isElementAccessExpression(node) && ts.isStringLiteralLike(node.argumentExpression)) {
    return node.argumentExpression.text;
  }
};
const loadsProcess = (node) => {
  if (!node) return false;
  node = bare(node);
  if (ts.isAwaitExpression(node)) node = bare(node.expression);
  return (
    ts.isCallExpression(node) && node.arguments.length === 1 && ts.isStringLiteralLike(node.arguments[0]) &&
    /^(node:)?process$/.test(node.arguments[0].text) &&
    (node.expression.kind === ts.SyntaxKind.ImportKeyword || node.expression.getText() === "require")
  );
};
const importOf = (d) => {
  for (; d; d = d.parent) {
    if (ts.isImportDeclaration(d)) return /^(node:)?process$/.test(d.moduleSpecifier.text);
    if (ts.isImportEqualsDeclaration(d)) {
      return /['"](node:)?process['"]/.test(d.moduleReference.getText());
    }
  }
  return false;
};

// processKind is "proc" when the checker proves the expression is the process, "unbound" when the
// name says so and the checker does not.
function processKind(node) {
  node = bare(node);
  if (ts.isIdentifier(node)) {
    const symbol = checker.getSymbolAtLocation(node);
    const declarations = (symbol && symbol.declarations) || [];
    if (!symbol || declarations.some(fromNode)) return node.text === "process" ? "proc" : undefined;
    for (const d of declarations) {
      if (importOf(d) && (ts.isImportClause(d) || ts.isNamespaceImport(d) || ts.isImportEqualsDeclaration(d) ||
        (ts.isImportSpecifier(d) && (d.propertyName || d.name).text === "default"))) return "proc";
      if (ts.isVariableDeclaration(d) && loadsProcess(d.initializer)) return "proc";
    }
    return node.text === "process" ? "unbound" : undefined;
  }
  if (accessName(node) === "process") {
    const object = bare(node.expression);
    if (ts.isIdentifier(object) && /^(globalThis|global)$/.test(object.text)) return "unbound";
  }
}

// envKind is the same for the whole environment.
function envKind(node) {
  node = bare(node);
  if (accessName(node) === "env") {
    const kind = processKind(node.expression);
    if (kind !== "proc") return kind;
    const at = ts.isPropertyAccessExpression(node) ? node.name : node.argumentExpression;
    const symbol = checker.getSymbolAtLocation(at);
    return !symbol || inProcess(symbol) ? "proc" : undefined;
  }
  if (!ts.isIdentifier(node)) return;
  let symbol = ts.isShorthandPropertyAssignment(node.parent)
    ? checker.getShorthandAssignmentValueSymbol(node.parent)
    : checker.getSymbolAtLocation(node);
  if (!symbol) return;
  for (const d of symbol.declarations || []) {
    if (ts.isImportSpecifier(d)) {
      return importOf(d) && (d.propertyName || d.name).text === "env" ? "proc" : undefined;
    }
    if (ts.isBindingElement(d) && ts.isObjectBindingPattern(d.parent) && !d.dotDotDotToken) {
      const declaration = d.parent.parent;
      if ((d.propertyName || d.name).text !== "env" || !ts.isVariableDeclaration(declaration)) continue;
      if (loadsProcess(declaration.initializer)) return "proc";
      if (declaration.initializer && ts.isIdentifier(bare(declaration.initializer))) {
        return processKind(declaration.initializer);
      }
    }
  }
}

const isName = (node) => {
  const p = node.parent;
  return (
    ((ts.isVariableDeclaration(p) || ts.isParameter(p) || ts.isFunctionDeclaration(p)) && p.name === node) ||
    (ts.isBindingElement(p) && (p.name === node || p.propertyName === node)) ||
    ts.isImportSpecifier(p) || ts.isImportClause(p) || ts.isNamespaceImport(p) || ts.isExportSpecifier(p) ||
    (ts.isPropertyAccessExpression(p) && p.name === node) ||
    (ts.isPropertyAssignment(p) && p.name === node) || ts.isPropertySignature(p) || ts.isJsxAttribute(p)
  );
};

// stored reports an assignment or deletion target.
function stored(node) {
  for (;;) {
    node = outer(node);
    const p = node.parent;
    if (ts.isDeleteExpression(p)) return true;
    if (ts.isBinaryExpression(p) && p.left === node) {
      if (p.operatorToken.kind === ts.SyntaxKind.EqualsToken) return true;
      return false;
    }
    if ((ts.isForInStatement(p) || ts.isForOfStatement(p)) && p.initializer === node) return true;
    if (ts.isArrayLiteralExpression(p) || ts.isObjectLiteralExpression(p) || ts.isSpreadElement(p) ||
      ts.isSpreadAssignment(p)) node = p;
    else if (ts.isPropertyAssignment(p) && p.initializer === node) node = p.parent;
    else return false;
  }
}

const literalOf = (node) => {
  if (!node) return;
  if (ts.isComputedPropertyName(node)) node = node.expression;
  node = bare(node);
  if (ts.isStringLiteralLike(node) || ts.isNumericLiteral(node) || ts.isIdentifier(node)) return node.text;
};

const out = [];
const broken = [];
for (const source of program.getSourceFiles()) {
  if (!files.includes(source.fileName)) continue;
  const name = path.relative(root, source.fileName);
  if (source.parseDiagnostics.length) broken.push(name);
  const bom = fs.readFileSync(source.fileName).subarray(0, 3).equals(Buffer.from([0xef, 0xbb, 0xbf])) ? 3 : 0;
  const offset = (at) => bom + Buffer.byteLength(source.text.slice(0, at));
  const site = (node, row, kind, key, literal) => {
    const record = {
      path: name,
      row,
      start: offset(node.getStart(source)),
      end: offset(node.end),
      class: row === "js-process-env" ? "whole" : "computed",
    };
    if (kind === "unbound") record.class = "unresolved";
    else if (row === "js-process-env-item" && literal) {
      record.class = "literal";
      if (/^[A-Za-z_][A-Za-z0-9_]*$/.test(key)) record.key = key;
    }
    out.push(record);
  };
  // elements records one site for each property a destructuring takes from env.
  const elements = (pattern, kind) => {
    for (const e of ts.isObjectBindingPattern(pattern) ? pattern.elements : pattern.properties) {
      if (e.dotDotDotToken || ts.isSpreadAssignment(e)) {
        site(e, "js-process-env", kind);
        continue;
      }
      const at = e.propertyName || e.name;
      const computed = ts.isComputedPropertyName(at) && !ts.isStringLiteralLike(at.expression);
      site(e, "js-process-env-item", kind, literalOf(at), !computed);
    }
  };
  // sourceOf is the expression a binding or assignment pattern takes its values from.
  const sourceOf = (node) => {
    if ((ts.isVariableDeclaration(node) || ts.isParameter(node) || ts.isBindingElement(node)) &&
      ts.isObjectBindingPattern(node.name)) return [node.name, node.initializer];
    if (ts.isBinaryExpression(node) && node.operatorToken.kind === ts.SyntaxKind.EqualsToken &&
      ts.isObjectLiteralExpression(node.left)) return [node.left, node.right];
    return [];
  };
  const pulled = new Set();
  const visit = (node) => {
    if (ts.isTypeNode(node) && !ts.isExpressionWithTypeArguments(node)) return;
    if (ts.isInterfaceDeclaration(node) || ts.isTypeAliasDeclaration(node)) return;
    const [pattern, from] = sourceOf(node);
    if (from && envKind(from)) {
      elements(pattern, envKind(from));
      pulled.add(bare(from));
    } else if (from && processKind(from)) {
      for (const e of pattern.elements || []) {
        if ((e.propertyName || e.name).text === "env" && ts.isObjectBindingPattern(e.name)) {
          elements(e.name, processKind(from));
        }
      }
    }
    const kind = (ts.isIdentifier(node) && isName(node)) ? undefined :
      (ts.isIdentifier(node) || ts.isPropertyAccessExpression(node) || ts.isElementAccessExpression(node)) &&
      envKind(node);
    if (kind && !pulled.has(node)) {
      const at = outer(node);
      const p = at.parent;
      const access = (ts.isPropertyAccessExpression(p) || ts.isElementAccessExpression(p)) && p.expression === at;
      const method = access && ts.isPropertyAccessExpression(p) && ts.isCallExpression(outer(p).parent) &&
        outer(p).parent.expression === outer(p);
      if (access && !method) {
        if (!stored(p)) {
          const argument = p.argumentExpression;
          const text = argument ? bare(argument) : p.name;
          const literal = !argument || ts.isStringLiteralLike(text) || ts.isNumericLiteral(text);
          site(p, "js-process-env-item", kind, literalOf(text), literal);
        }
      } else if (!stored(node)) site(node, "js-process-env", kind);
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
}
out.sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : a.start - b.start));
for (const name of broken) console.error("unparsed " + name);
console.log("[\n" + out.map((r) => " " + JSON.stringify(r)).join(",\n") + "\n]");
