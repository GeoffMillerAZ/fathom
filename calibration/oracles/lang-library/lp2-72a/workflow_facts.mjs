// workflow_facts prints the action references and permission grants of each
// workflow as GitHub's workflow parser reads them.
//
//	node workflow_facts.mjs <dir holding node_modules> FILE...
import { readFileSync } from "node:fs";
import path from "node:path";
import { loadWorkflowParser } from "../../github-actions/workflow_parser_oracle.mjs";

const [tools, ...files] = process.argv.slice(2);
const P = await loadWorkflowParser(path.resolve(tools));
const trace = { info() {}, verbose() {}, error() {} };

const pairs = (token) => (token && typeof token.get === "function" && token.count !== undefined && token.templateTokenType === 2
  ? Array.from({ length: token.count }, (_, i) => token.get(i)) : []);
const items = (token) => (token && token.templateTokenType === 1
  ? Array.from({ length: token.count }, (_, i) => token.get(i)) : []);
const find = (token, name) => pairs(token).find((kv) => String(kv.key.value) === name)?.value;
const text = (token) => (token && typeof token.value === "string" ? token.value : "");

const out = {};
for (const file of files) {
  const parsed = P.parseWorkflow({ name: ".github/workflows/w.yml", content: readFileSync(file, "utf8") }, trace);
  if (!parsed.value || parsed.context.errors.count > 0) continue;
  const facts = [];
  const add = (family, unit, key, value, token) =>
    facts.push({ family, unit, key, value, line: token.range.start.line });
  const permissions = (unit, token) => {
    if (!token) return;
    if (text(token)) return add("permission", unit, "", text(token), token);
    add("permission", unit, "", "map", token);
    for (const kv of pairs(token)) add("permission", unit, String(kv.key.value), text(kv.value), kv.value);
  };
  const uses = (unit, token) => {
    const value = text(token);
    if (/^[^./$][^@]*\/[^@]*@.+$/.test(value) && !value.startsWith("docker://") && !value.includes("${{")) {
      add("reference", unit, "", value, token);
    }
  };
  permissions("", find(parsed.value, "permissions"));
  for (const job of pairs(find(parsed.value, "jobs"))) {
    const id = String(job.key.value);
    permissions(id, find(job.value, "permissions"));
    uses(id, find(job.value, "uses"));
    for (const step of items(find(job.value, "steps"))) uses(id, find(step, "uses"));
  }
  out[file] = facts;
}
process.stdout.write(JSON.stringify(out));
