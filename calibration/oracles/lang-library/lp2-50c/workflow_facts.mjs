// workflow_facts prints each job of a workflow, the permissions blocks and the
// action and image references, as GitHub's own parser reads them.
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
  const read = { workflow: null, jobs: {}, uses: [], images: [] };
  const block = (token) => {
    if (!token) return null;
    const line = token.range.start.line;
    if (text(token)) return { line, all: text(token) };
    return { line, scopes: Object.fromEntries(pairs(token).map((kv) => [String(kv.key.value), text(kv.value)])) };
  };
  const image = (job, token) => {
    const value = text(token).replace(/^docker:\/\//, "");
    if (value) read.images.push({ job, value, line: token.range.start.line });
  };
  const uses = (job, token) => {
    const value = text(token);
    if (!token) return;
    if (value.startsWith("docker://")) return image(job, token);
    if (/^[^./$][^@]*\/[^@]*@.+$/.test(value) && !value.includes("${{")) {
      read.uses.push({ job, value, line: token.range.start.line });
    }
  };
  read.workflow = block(find(parsed.value, "permissions"));
  for (const job of pairs(find(parsed.value, "jobs"))) {
    const id = String(job.key.value);
    read.jobs[id] = block(find(job.value, "permissions"));
    uses(id, find(job.value, "uses"));
    const container = find(job.value, "container");
    image(id, find(container, "image") ?? container);
    for (const service of pairs(find(job.value, "services"))) image(id, find(service.value, "image"));
    for (const step of items(find(job.value, "steps"))) uses(id, find(step, "uses"));
  }
  out[file] = read;
}
process.stdout.write(JSON.stringify(out));
