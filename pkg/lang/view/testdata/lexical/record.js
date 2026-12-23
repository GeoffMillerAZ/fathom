// Records what the TypeScript compiler scans in each .ts and .tsx file:
// node record.js PATH/TO/typescript > typescript.json
const fs = require("fs");
const ts = require(require("path").resolve(process.argv[2]));
const out = {};
for (const name of fs.readdirSync(".").filter((n) => /\.tsx?$/.test(n)).sort()) {
  const text = fs.readFileSync(name, "utf8");
  const sf = ts.createSourceFile(name, text, ts.ScriptTarget.Latest, true);
  const cls = new Array(text.length).fill("code");
  const paint = (a, b, c) => cls.fill(c, a, b);
  const shebang = ts.getShebang(text);
  if (shebang) paint(0, shebang.length, "comment");
  const comments = [];
  const strings = [];
  const walk = (node) => {
    if (node.kind >= ts.SyntaxKind.FirstJSDocNode && node.kind <= ts.SyntaxKind.LastJSDocNode) return;
    const children = node.getChildren(sf);
    if (children.length) return children.forEach(walk);
    if (node.kind !== ts.SyntaxKind.JsxText) {
      comments.push(...(ts.getLeadingCommentRanges(text, node.pos) || []), ...(ts.getTrailingCommentRanges(text, node.end) || []));
    }
    const k = node.kind;
    if (k === ts.SyntaxKind.StringLiteral || (k >= ts.SyntaxKind.FirstTemplateToken && k <= ts.SyntaxKind.LastTemplateToken)) {
      strings.push([node.getStart(sf), node.end]);
    }
  };
  walk(sf);
  strings.forEach(([a, b]) => paint(a, b, "string"));
  comments.forEach((c) => paint(c.pos, c.end, "comment"));
  const spans = [];
  let at = 0;
  let i = 0;
  for (const ch of text) {
    const n = Buffer.byteLength(ch);
    const last = spans[spans.length - 1];
    if (last && last[0] === cls[i]) last[2] = at + n;
    else spans.push([cls[i], at, at + n]);
    at += n;
    i += ch.length;
  }
  out[name] = spans;
}
console.log(JSON.stringify(out));
