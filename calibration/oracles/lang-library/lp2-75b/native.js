// jsonc-parser, as VS Code reads these files. Reads {"text": ...} on stdin and prints one answer.
// NODE_PATH holds jsonc-parser.
const jsonc = require("jsonc-parser");

const { text } = JSON.parse(require("fs").readFileSync(0));
const errors = [];
const tree = jsonc.parseTree(text, errors, { disallowComments: false, allowTrailingComma: true });
const line = (node) => text.slice(0, node.offset).split("\n").length;
let duplicate = false;

// A node is {line, value} or, for an object, {line, keys: {name: [keyLine, node]}} and for an array {line, items}.
function walk(node) {
  if (node.type === "object") {
    const keys = {};
    for (const prop of node.children) {
      const [key, value] = prop.children;
      if (Object.hasOwn(keys, key.value)) duplicate = true;
      Object.defineProperty(keys, key.value, { value: [line(key), walk(value)], enumerable: true, writable: true });
    }
    return { line: line(node), keys };
  }
  if (node.type === "array") return { line: line(node), items: node.children.map(walk) };
  return { line: line(node), value: node.value };
}

if (errors.length || !tree) console.log(JSON.stringify({ error: true }));
else {
  const root = walk(tree);
  console.log(JSON.stringify({ duplicate, root }));
}
