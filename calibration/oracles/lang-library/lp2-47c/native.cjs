// Write the TypeScript compiler's identifier ranges, one JSON object per line.
//
// Run as: node native.cjs TYPESCRIPT_DIR PINS_JSON CORPUS_DIR > rows.jsonl
// TYPESCRIPT_DIR is the installed typescript@6.0.3 package. CORPUS_DIR holds
// one git checkout per subject, named as in the pins. A file with a parse
// diagnostic is not native-accepted and has no ranges. Ranges are byte offsets
// into the authored file.
"use strict";
const fs = require("fs");
const path = require("path");
const { execFileSync } = require("child_process");

const [compiler, pins, corpus] = process.argv.slice(2);
const ts = require(path.resolve(compiler));
if (ts.version !== "6.0.3") throw new Error("wrong compiler version");

function ranges(name, text) {
  const file = ts.createSourceFile(name, text, ts.ScriptTarget.Latest, true);
  if (file.parseDiagnostics.length) return null;
  const found = new Map();
  const visit = (node) => {
    if ((ts.isIdentifier(node) || ts.isPrivateIdentifier(node)) && node.end > node.pos) {
      const start = node.getStart(file);
      if (node.end > start) found.set(start, node.end);
    }
    ts.forEachChild(node, visit);
  };
  visit(file);
  // Convert UTF-16 offsets to bytes in one pass.
  let at = 0;
  let bytes = 0;
  const byte = (offset) => {
    bytes += Buffer.byteLength(text.slice(at, offset));
    at = offset;
    return bytes;
  };
  return [...found].sort((a, b) => a[0] - b[0]).map(([s, e]) => [byte(s), byte(e)]);
}

for (const subject of JSON.parse(fs.readFileSync(pins)).subjects) {
  const root = path.join(corpus, subject.name);
  const tracked = execFileSync("git", ["-C", root, "ls-files", "-s", "-z"], { maxBuffer: 1 << 28 })
    .toString()
    .split("\0")
    .filter((entry) => entry.startsWith("100"))
    .map((entry) => entry.slice(entry.indexOf("\t") + 1))
    .filter((n) => subject.prefixes.some((p) => n.startsWith(p)) && subject.suffixes.some((s) => n.endsWith(s)))
    .sort();
  if (tracked.length !== subject.files) throw new Error(subject.name + ": selection changed");
  for (const name of tracked) {
    const source = fs.readFileSync(path.join(root, name));
    const native = ranges(name, source.toString("utf8"));
    process.stdout.write(
      JSON.stringify({
        path: subject.name + "/" + name,
        dialect: subject.dialect,
        source: source.toString("base64"),
        accepted: native !== null,
        names: native || [],
      }) + "\n",
    );
  }
}
