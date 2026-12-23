// workflow_nodes prints every leaf of each workflow as GitHub's workflow parser
// reads it, and the commit pins and read grants among them.
//
//	node workflow_nodes.mjs <dir holding node_modules> FILE...
import { readFileSync } from "node:fs";
import path from "node:path";
import { loadWorkflowParser } from "../../github-actions/workflow_parser_oracle.mjs";

const [tools, ...files] = process.argv.slice(2);
const P = await loadWorkflowParser(path.resolve(tools));
const trace = { info() {}, verbose() {}, error() {} };

const count = (token) => (token && typeof token.get === "function" && token.count !== undefined ? token.count : 0);
const isMap = (token) => token?.templateTokenType === 2;
const isSequence = (token) => token?.templateTokenType === 1;

const out = {};
for (const file of files) {
  const parsed = P.parseWorkflow({ name: ".github/workflows/w.yml", content: readFileSync(file, "utf8") }, trace);
  if (!parsed.value || parsed.context.errors.count > 0) continue;
  const nodes = [];
  const sites = [];
  const walk = (token, at, keyLine) => {
    if (isMap(token)) {
      nodes.push([at, "{" + count(token) + "}", 0]);
      for (let i = 0; i < count(token); i++) {
        const { key, value } = token.get(i);
        walk(value, [...at, String(key.value)], key.range?.start.line);
      }
    } else if (isSequence(token)) {
      nodes.push([at, "[" + count(token) + "]", 0]);
      for (let i = 0; i < count(token); i++) walk(token.get(i), [...at, i], token.get(i).range?.start.line);
    } else {
      const value = String(token.value ?? token.expression ?? token.toString());
      const line = token.range?.start.line ?? 0;
      nodes.push([at, value, line]);
      const job = at[0] === "jobs" ? 2 : 0;
      if (at.length === job + 2 && at[job] === "permissions" && value === "read") {
        sites.push({ operator: "raise-grant", line: keyLine, path: at.join("/") });
      }
      const use = at[0] === "jobs" && at.at(-1) === "uses" && (at.length === 3 || (at.length === 5 && at[2] === "steps"));
      if (use && /^[^./$][^@]*\/[^@]*@[0-9a-fA-F]{40}$/.test(value) && !value.startsWith("docker://")) {
        sites.push({ operator: "pin-to-branch", line, path: at.join("/") });
      }
    }
  };
  walk(parsed.value, [], 0);
  out[file] = { nodes: nodes.map(([at, value, line]) => ({ path: at.join("/"), value, line })), sites };
}
process.stdout.write(JSON.stringify(out));
