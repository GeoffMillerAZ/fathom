// Prints the module specifiers of each file named on stdin, read from TypeScript's syntax tree. JSDoc import
// types and @import tags count, as TypeScript resolves them in JavaScript files. Argument: the typescript module.
const fs = require("fs");
const ts = require(process.argv[2]);
const out = {};
for (const file of fs.readFileSync(0, "utf8").split("\n").filter(Boolean)) {
  const source = ts.createSourceFile(file, fs.readFileSync(file, "utf8"), ts.ScriptTarget.Latest, true);
  const found = [];
  const add = (node) => node && ts.isStringLiteralLike(node) && found.push(node.text);
  const seen = new Set();
  const walk = (node) => {
    if (seen.has(node)) return;
    seen.add(node);
    if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node) || node.kind === ts.SyntaxKind.JSDocImportTag) {
      add(node.moduleSpecifier);
    } else if (ts.isExternalModuleReference(node)) {
      add(node.expression);
    } else if (ts.isImportTypeNode(node)) {
      add(node.argument.literal);
    } else if (ts.isCallExpression(node)) {
      const callee = node.expression;
      if (callee.kind === ts.SyntaxKind.ImportKeyword || (ts.isIdentifier(callee) && callee.text === "require")) {
        add(node.arguments[0]);
      }
    }
    (node.jsDoc || []).forEach(walk);
    ts.forEachChild(node, walk);
  };
  walk(source);
  out[file] = found;
}
process.stdout.write(JSON.stringify(out));
