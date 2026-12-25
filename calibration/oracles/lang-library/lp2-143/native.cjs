// Write the TypeScript compiler's declaration lines, one JSON object per file.
//
// Run as: node native.cjs TYPESCRIPT_DIR CORPUS_DIR PROJECT > rows.jsonl
// TYPESCRIPT_DIR is the installed typescript@6.0.3 package and CORPUS_DIR
// holds one git checkout per project. Every tracked .ts, .tsx, .mts and .cts
// file is read. A file with a parse diagnostic has no declarations.
"use strict";
const fs = require("fs");
const path = require("path");
const { execFileSync } = require("child_process");

const [compiler, corpus, project] = process.argv.slice(2);
const ts = require(path.resolve(compiler));
if (ts.version !== "6.0.3") throw new Error("wrong compiler version");

function declarations(name, text) {
  const file = ts.createSourceFile(name, text, ts.ScriptTarget.Latest, true);
  if (file.parseDiagnostics.length) return null;
  const line = (at) => file.getLineAndCharacterOfPosition(at).line + 1;
  const found = [];
  const add = (kind, named, node) => {
    if (named && ts.isIdentifier(named)) {
      found.push({ kind, name: named.text, line: line(node.getStart(file)), end: line(node.end) });
    }
  };
  const visit = (node) => {
    if (ts.isClassDeclaration(node)) add("class", node.name, node);
    else if (ts.isInterfaceDeclaration(node)) add("interface", node.name, node);
    else if (ts.isEnumDeclaration(node)) add("enum", node.name, node);
    else if (ts.isFunctionDeclaration(node)) add("function", node.name, node);
    else if (ts.isMethodDeclaration(node) || ts.isMethodSignature(node)) add("method", node.name, node);
    else if (ts.isVariableDeclaration(node) && node.initializer &&
      (ts.isArrowFunction(node.initializer) || ts.isFunctionExpression(node.initializer))) {
      add("function", node.name, node.parent.parent);
    }
    ts.forEachChild(node, visit);
  };
  visit(file);
  return found;
}

const root = path.join(corpus, project);
const tracked = execFileSync("git", ["-C", root, "ls-files", "-s", "-z"], { maxBuffer: 1 << 28 })
  .toString()
  .split("\0")
  .filter((entry) => entry.startsWith("100"))
  .map((entry) => entry.slice(entry.indexOf("\t") + 1))
  .filter((n) => /\.(ts|tsx|mts|cts)$/.test(n))
  .sort();
for (const name of tracked) {
  const found = declarations(name, fs.readFileSync(path.join(root, name), "utf8"));
  process.stdout.write(JSON.stringify({ path: name, accepted: found !== null, declarations: found || [] }) + "\n");
}
