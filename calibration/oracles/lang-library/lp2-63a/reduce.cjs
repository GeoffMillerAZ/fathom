// reduce.cjs reads [{id, text}] workflow files on stdin and prints {id: text}: the same jobs with only the values that
// name an action or an image. NODE_PATH holds the "yaml" package that @actions/workflow-parser depends on.
const fs = require("fs");
const path = require("path");
const YAML = require(path.join(process.env.NODE_PATH, "yaml"));

const object = (value) => value !== null && typeof value === "object" && !Array.isArray(value);
const image = (value) => (object(value) ? { image: value.image } : value);

function job(body) {
  if (!object(body)) return body;
  if (body.uses !== undefined) return { uses: body.uses };
  const out = { "runs-on": "x" };
  if (body.container !== undefined) out.container = image(body.container);
  if (object(body.services)) {
    out.services = Object.fromEntries(Object.entries(body.services).map(([name, s]) => [name, image(s)]));
  }
  const steps = (body.steps || []).filter((s) => s && s.uses !== undefined).map((s) => ({ uses: s.uses }));
  out.steps = steps.length > 0 ? steps : [{ run: "x" }];
  return out;
}

const out = {};
for (const file of JSON.parse(fs.readFileSync(0, "utf8"))) {
  try {
    const jobs = Object.entries(YAML.parse(file.text).jobs).map(([name, body]) => [name, job(body)]);
    out[file.id] = YAML.stringify({ on: "push", jobs: Object.fromEntries(jobs) }, { lineWidth: 0 });
  } catch {
    out[file.id] = "jobs: [\n";
  }
}
process.stdout.write(JSON.stringify(out));
