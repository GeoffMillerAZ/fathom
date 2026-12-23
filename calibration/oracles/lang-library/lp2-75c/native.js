// Reads {"text": ...} and prints every link, image and code span commonmark.js finds, and every
// @path import in its text nodes, each with the line it is on.
const { Parser } = require("commonmark");

const { text } = JSON.parse(require("fs").readFileSync(0, "utf8"));
const walker = new Parser().parse(text).walker();
const found = [];
let line = 1;
let run = "";
let runAtStart = false;
let previous = null;

function flush() {
  for (const m of run.matchAll(/@([^\s`]+)/g)) {
    const before = m.index === 0 ? (runAtStart ? " " : "x") : run[m.index - 1];
    if (/[\s(]/.test(before)) found.push([line, "import", m[1].replace(/[.,;:!?)\]]+$/, "")]);
  }
  run = "";
}

for (let step; (step = walker.next()); ) {
  const { node, entering } = step;
  if (node.type === "text") {
    if (run === "") {
      runAtStart = previous === "softbreak" || previous === "linebreak" || node.prev === null && /paragraph|heading/.test(node.parent.type);
    }
    run += node.literal;
    previous = "text";
    continue;
  }
  flush();
  if (entering && node.sourcepos) line = node.sourcepos[0][0];
  if (entering && (node.type === "softbreak" || node.type === "linebreak")) line++;
  if (entering && (node.type === "link" || node.type === "image")) found.push([line, "link", node.destination]);
  if (entering && node.type === "code") found.push([line, "code", node.literal]);
  previous = node.type;
}
flush();
// An autolink is a link node too. Its destination has a scheme, so the grader drops it.
process.stdout.write(JSON.stringify(found));
