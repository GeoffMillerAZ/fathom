// Prints, for every .json file Git tracks under each checkout, the top-level
// keys that the JSON parse of the TypeScript compiler finds and the first and
// last line of each. It never uses fathom's code. Names and lines only.
//
//   NODE_PATH=DIR/node_modules node positions.cjs [--compiler-lines] CHECKOUT... > positions.jsonl
const ts = require("typescript");
const fs = require("fs");
const path = require("path");
const { execFileSync } = require("child_process");

const compilerLines = process.argv.includes("--compiler-lines");
for (const root of process.argv.slice(2).filter((a) => a !== "--compiler-lines")) {
  const names = execFileSync("git", ["-C", root, "ls-files", "-z", "--", "*.json"], { encoding: "utf8", maxBuffer: 1 << 28 });
  for (const name of names.split("\0").filter(Boolean).sort()) {
    const file = path.join(root, name);
    if (!fs.lstatSync(file).isFile()) continue;
    const text = fs.readFileSync(file, "utf8");
    const sf = ts.parseJsonText(file, text);
    const value = sf.statements[0] && sf.statements[0].expression;
    // A node gives offsets. A line is counted by its line feeds, as Git and
    // fathom count it. TypeScript's own line map also breaks at U+2028 and
    // U+2029, which a JSON string may hold. --compiler-lines uses that map.
    const feeds = [];
    for (let i = text.indexOf("\n"); i >= 0; i = text.indexOf("\n", i + 1)) feeds.push(i);
    const line = (pos) => {
      if (compilerLines) return sf.getLineAndCharacterOfPosition(pos).line + 1;
      let lo = 0, hi = feeds.length;
      while (lo < hi) {
        const mid = (lo + hi) >> 1;
        if (feeds[mid] < pos) lo = mid + 1;
        else hi = mid;
      }
      return lo + 1;
    };
    const object = !!value && ts.isObjectLiteralExpression(value);
    const keys = [];
    if (object) {
      for (const p of value.properties) {
        if (p.name && p.initializer) keys.push([p.name.text, line(p.name.getStart(sf)), line(p.initializer.end - 1)]);
      }
    }
    console.log(JSON.stringify({ project: path.basename(root), path: name, errors: sf.parseDiagnostics.length, object, keys }));
  }
}
