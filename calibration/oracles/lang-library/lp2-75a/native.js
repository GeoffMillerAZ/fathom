// The two native parsers Node holds. Reads one request on stdin and prints one answer.
// NODE_PATH holds jsonc-parser and npm-package-arg.
const jsonc = require("jsonc-parser");
const npa = require("npm-package-arg");

const request = JSON.parse(require("fs").readFileSync(0));

function json({ text, comments }) {
  const errors = [];
  const tree = jsonc.parseTree(text, errors, { disallowComments: !comments, allowTrailingComma: comments });
  if (errors.length || !tree) return { error: true };
  let duplicate = false;
  const walk = (node) => {
    if (node.type === "object") {
      const keys = node.children.map((p) => p.children[0].value);
      if (new Set(keys).size !== keys.length) duplicate = true;
    }
    (node.children || []).forEach(walk);
  };
  walk(tree);
  const lines = {};
  if (tree.type === "object") {
    for (const prop of tree.children) {
      const [key, value] = prop.children;
      if (!["mcpServers", "servers"].includes(key.value) || value.type !== "object") continue;
      lines[key.value] = {};
      for (const server of value.children) {
        lines[key.value][server.children[0].value] = text.slice(0, server.children[0].offset).split("\n").length;
      }
    }
  }
  return { duplicate, lines, value: jsonc.getNodeValue(tree) };
}

const commit = (s) => ({ class: /^[0-9a-f]{40}$/i.test(s || "") ? "exact" : "floating" });

function spec(parsed) {
  switch (parsed.type) {
    case "version":
      return { class: "exact" };
    case "range":
    case "tag":
      return { class: "floating" };
    case "git":
      return commit(parsed.gitCommittish);
    case "alias":
      return spec(parsed.subSpec);
    default:
      return { class: "unknown" };
  }
}

function npm(text) {
  try {
    return spec(npa(text));
  } catch {
    return { class: "unknown" };
  }
}

console.log(JSON.stringify(request.json ? json(request.json) : npm(request.npm)));
