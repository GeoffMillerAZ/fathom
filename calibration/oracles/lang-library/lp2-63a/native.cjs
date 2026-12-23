// native.cjs reads [{id, path, text}] on stdin and prints what GitHub's workflow parser reads of each:
// {id: {unread} | {sites: [{entity, name, line, pinned}]}}. NODE_PATH holds @actions/workflow-parser 0.3.62.
const fs = require("fs");
const path = require("path");

// The package imports JSON without the attribute that Node asks for.
require("module").registerHooks({
  load: (url, context, next) =>
    next(url, url.endsWith(".json") ? { ...context, importAttributes: { type: "json" } } : context),
});

async function main() {
  const base = path.join(process.env.NODE_PATH, "@actions/workflow-parser/dist/index.js");
  const { parseWorkflow, NoOperationTraceWriter } = await import(base);
  const get = (token, key) => {
    if (token && token.constructor.name === "MappingToken") {
      for (const pair of token) if (pair.key.value === key) return pair.value;
    }
    return undefined;
  };
  const literal = (token) => token && token.constructor.name === "StringToken";
  const bare = (ref) => {
    const at = ref.split("@")[0];
    const cut = at.lastIndexOf(":");
    return cut > at.lastIndexOf("/") ? at.slice(0, cut) : at;
  };
  const out = {};
  for (const file of JSON.parse(fs.readFileSync(0, "utf8"))) {
    const result = parseWorkflow({ name: file.path, content: file.text }, new NoOperationTraceWriter());
    if (result.context.errors.getErrors().length > 0) {
      out[file.id] = { unread: "parser-error" };
      continue;
    }
    const sites = [];
    const stem = path.basename(file.path).replace(/\.ya?ml$/, "");
    const add = (job, token, image) => {
      if (!token) return;
      const line = token.range.start.line;
      const site = { entity: `${stem}.${job}`, name: "", line, pinned: "unknown" };
      if (literal(token)) {
        let ref = token.value;
        if (ref === "" || ref.startsWith("./")) return;
        if (ref.startsWith("docker://")) [ref, image] = [ref.slice(9), true];
        if (!ref.includes("${{")) {
          if (image) {
            site.name = bare(ref);
            site.pinned = ref.includes("@sha256:") ? "yes" : "no";
          } else {
            const [name, version] = ref.split("@");
            site.name = name.toLowerCase();
            site.pinned = /^[0-9a-f]{40}$/i.test(version) ? "yes" : "no";
          }
        }
      }
      sites.push(site);
    };
    const image = (job, container) => {
      add(job, container && container.constructor.name === "MappingToken" ? get(container, "image") : container, true);
    };
    const jobs = get(result.value, "jobs");
    for (const pair of jobs || []) {
      const job = pair.key.value;
      add(job, get(pair.value, "uses"), false);
      image(job, get(pair.value, "container"));
      for (const service of get(pair.value, "services") || []) image(job, service.value);
      for (const step of get(pair.value, "steps") || []) add(job, get(step, "uses"), false);
    }
    sites.sort((a, b) => a.line - b.line);
    out[file.id] = { sites };
  }
  process.stdout.write(JSON.stringify(out));
}
main();
