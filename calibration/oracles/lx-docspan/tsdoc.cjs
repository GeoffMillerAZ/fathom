#!/usr/bin/env node
// LX-6 doc span truth for JavaScript and TypeScript: the TypeScript compiler's own JSDoc attachment.
//
//   node tsdoc.cjs TYPESCRIPT_JS FILE                    one JSON document
//   node tsdoc.cjs TYPESCRIPT_JS -root DIR -list PATHS   JSON lines, one per listed path
//
// TYPESCRIPT_JS is the pinned compiler's lib/typescript.js. The file is parsed alone (no program, no
// type check) with the script kind its extension names. Each named declaration (a variable only at file or
// namespace scope) is
// {kind, name, line, col, end_line, lead_line, lead_col, doc_line, doc_end_line, doc_text}: kind is the
// SyntaxKind name, line and col the name's, lead the first non-trivia character of the declaration's
// statement (export, default, decorators and the const/let/var keyword included: the host whose jsDoc
// the compiler fills), doc the LAST entry of the host's jsDoc (the comment nearest the declaration),
// 0 when the host has none. Positions are 1-based. Nothing here imports pkg/lang or any reader code.
"use strict";
const fs = require("fs");
const path = require("path");

const ts = require(path.resolve(process.argv[2]));

const KINDS = new Set([
  "FunctionDeclaration", "ClassDeclaration", "InterfaceDeclaration", "TypeAliasDeclaration", "EnumDeclaration",
  "ModuleDeclaration", "MethodDeclaration", "MethodSignature", "PropertyDeclaration", "PropertySignature",
  "Constructor", "GetAccessor", "SetAccessor", "EnumMember", "VariableDeclaration",
]);

function scriptKind(file) {
  const ext = path.extname(file).toLowerCase();
  return { ".ts": ts.ScriptKind.TS, ".mts": ts.ScriptKind.TS, ".cts": ts.ScriptKind.TS, ".tsx": ts.ScriptKind.TSX,
    ".js": ts.ScriptKind.JS, ".mjs": ts.ScriptKind.JS, ".cjs": ts.ScriptKind.JS, ".jsx": ts.ScriptKind.JSX }[ext]
    || ts.ScriptKind.TS;
}

// host is the node the compiler hangs a declaration's JSDoc on: a variable declaration's statement.
function host(node) {
  if (ts.isVariableDeclaration(node) && node.parent && ts.isVariableDeclarationList(node.parent)
      && node.parent.parent && ts.isVariableStatement(node.parent.parent)) {
    return node.parent.parent;
  }
  return node;
}

function doc(file, rel) {
  const out = { tool: "typescript", version: ts.version, path: rel, decls: [], error: "" };
  let text;
  try {
    text = fs.readFileSync(file, "utf8");
  } catch (e) {
    out.error = String(e);
    return out;
  }
  const sf = ts.createSourceFile(rel, text, ts.ScriptTarget.Latest, true, scriptKind(file));
  out.parse_diagnostics = sf.parseDiagnostics.length;
  const pos = (p) => {
    const lc = sf.getLineAndCharacterOfPosition(p);
    return [lc.line + 1, lc.character + 1];
  };
  const visit = (node) => {
    const kind = ts.SyntaxKind[node.kind];
    const local = ts.isVariableDeclaration(node) && !(host(node) !== node && host(node).parent
      && (ts.isSourceFile(host(node).parent) || ts.isModuleBlock(host(node).parent)));
    if (KINDS.has(kind) && !local && node.name && (ts.isIdentifier(node.name) || ts.isPrivateIdentifier(node.name)
        || ts.isStringLiteral(node.name) || ts.isNumericLiteral(node.name))) {
      const h = host(node);
      const [line, col] = pos(node.name.getStart(sf));
      const [lead_line, lead_col] = pos(h.getStart(sf));
      const jsDoc = (h.jsDoc || []).filter((d) => d.kind === ts.SyntaxKind.JSDoc);
      const d = { kind, name: node.name.text, line, col, end_line: pos(node.getEnd())[0], lead_line, lead_col,
        doc_line: 0, doc_end_line: 0, doc_text: null };
      if (jsDoc.length) {
        const last = jsDoc[jsDoc.length - 1];
        d.doc_line = pos(last.getStart(sf))[0];
        d.doc_end_line = pos(last.getEnd() - 1)[0];
        d.doc_text = text.slice(last.getStart(sf), last.getEnd());
      }
      out.decls.push(d);
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  out.decls.sort((a, b) => a.line - b.line || a.col - b.col || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  return out;
}

const args = process.argv.slice(3);
if (args.length === 1) {
  process.stdout.write(JSON.stringify(doc(args[0], args[0]), null, 1) + "\n");
} else if (args.length === 4 && args[0] === "-root" && args[2] === "-list") {
  for (const rel of fs.readFileSync(args[3], "utf8").split("\n")) {
    if (rel) process.stdout.write(JSON.stringify(doc(path.join(args[1], rel), rel)) + "\n");
  }
} else {
  process.stderr.write("usage: node tsdoc.cjs TYPESCRIPT_JS FILE | -root DIR -list PATHS\n");
  process.exit(2);
}
