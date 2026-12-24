// Grades the trigger and checkout facts against GitHub's workflow parser,
// zizmor and OpenSSF Scorecard. Run it through grade.sh.
//   fixtures DIR                  write DIR/native.json
//   fetch SUBJECTS WORKDIR SHARD    fetch every third pinned commit
//   record SUBJECTS WORKDIR SHARD   fetch and run the native tools
//   collect SUBJECTS WORKDIR RECORDS   join the native records in one file
//   corpus BIN SUBJECTS WORKDIR RECORDS   grade against the records
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

const [mode, ...args] = process.argv.slice(2);
// Only the modes that read natively need the parser.
const { parseWorkflow, NoOperationTraceWriter } = ["fixtures", "record"].includes(mode) ? await import("@actions/workflow-parser") : {};
const scorecard = process.env.SCORECARD ?? "scorecard";
const zizmorVersion = "1.33.1";
const risky = (events) => events.includes("pull_request_target") || events.includes("workflow_run");

function run(cmd, args, cwd) {
  try {
    return execFileSync(cmd, args, { cwd, encoding: "utf8", maxBuffer: 1 << 28, timeout: 600000, stdio: ["ignore", "pipe", "ignore"] });
  } catch (e) {
    // Both tools exit non-zero when they find something.
    if (e.stdout) return e.stdout;
    throw e;
  }
}

function walk(root, dir = "") {
  return fs.readdirSync(path.join(root, dir), { withFileTypes: true }).flatMap((d) => {
    const rel = dir ? `${dir}/${d.name}` : d.name;
    if (d.isDirectory()) return d.name === ".git" ? [] : walk(root, rel);
    const yml = /\.ya?ml$/.test(d.name);
    const wanted = d.isFile() && yml && (dir === ".github/workflows" || /^action\.ya?ml$/.test(d.name));
    return wanted ? [rel] : [];
  }).sort();
}

const entry = (map, name) => {
  for (let i = 0; map?.count !== undefined && map.get && i < map.count; i++) {
    const { key, value } = map.get(i);
    if (String(key.value).toLowerCase() === name) return value;
  }
};
const items = (token) => (token?.templateTokenType === 1 ? Array.from({ length: token.count }, (_, i) => token.get(i)) : []);
const pairs = (token) => (token?.templateTokenType === 2 ? Array.from({ length: token.count }, (_, i) => token.get(i)) : []);
const text = (t) => (t === undefined ? undefined : t.expression !== undefined ? "${{" + t.expression + "}}" : String(t.value ?? ""));

// github reads one workflow with GitHub's parser.
function github(name, content) {
  const parsed = parseWorkflow({ name, content }, new NoOperationTraceWriter());
  const root = parsed.value;
  if (!root) return undefined;
  const on = entry(root, "on");
  const events = on?.templateTokenType === 2 ? pairs(on).map((p) => String(p.key.value))
    : on?.templateTokenType === 1 ? items(on).map(text) : on ? [text(on)] : [];
  const steps = [];
  for (const job of pairs(entry(root, "jobs"))) {
    items(entry(job.value, "steps")).forEach((step, i) => {
      if (!/^actions\/checkout@/i.test(text(entry(step, "uses")) ?? "")) return;
      const given = entry(step, "with");
      const persist = text(entry(given, "persist-credentials"));
      const ref = text(entry(given, "ref"));
      steps.push({
        entity: `${job.key.value}/steps[${i}]`,
        line: step.range?.start.line,
        inputs: ["persist-credentials", "ref", "repository"].filter((n) => entry(given, n) !== undefined),
        persist: persist === undefined ? "not-set" : persist.includes("${{") ? "expression"
          : { true: "on", false: "off" }[persist.trim().toLowerCase()] ?? "other",
        ref: ref === undefined ? "not-set" : ref.includes("${{") ? "expression" : "literal",
      });
    });
  }
  return { events: events.sort(), steps, errors: parsed.context.errors.getErrors().length };
}

// natives runs the three tools on a tree laid out as a repository.
function natives(root) {
  const files = walk(root);
  const workflows = {};
  const unparsed = [];
  for (const file of files.filter((f) => f.startsWith(".github/workflows/"))) {
    const read = github(file, fs.readFileSync(path.join(root, file), "utf8"));
    if (read) workflows[file] = read;
    else unparsed.push(file);
  }
  const artipacked = new Set();
  const unread = [];
  const zizmor = (target) => JSON.parse(run("uvx", [`zizmor@${zizmorVersion}`, "--persona", "auditor", "--offline", "--no-config", "--format", "json", target], root));
  let findings = [];
  try {
    if (files.length > 0) findings = zizmor(".");
  } catch {
    // One file zizmor cannot load stops the whole run, so go file by file.
    for (const file of files) {
      try {
        findings.push(...zizmor("./" + file));
      } catch {
        unread.push(file);
      }
    }
  }
  for (const finding of findings) {
    if (finding.ident !== "artipacked") continue;
    for (const at of finding.locations.filter((l) => l.symbolic.kind === "Primary")) {
      const file = at.symbolic.key.Local.verbatim_path.replace(/^\.\//, "");
      const route = at.symbolic.route.route.map((r) => r.Key ?? r.Index);
      artipacked.add(route[0] === "jobs" ? `${file} ${route[1]}/steps[${route[3]}]` : `${file} steps[${route[2]}]`);
    }
  }
  const untrusted = new Set();
  const unmatched = [];
  if (files.some((f) => f.startsWith(".github/workflows/"))) {
    const report = JSON.parse(run(scorecard, ["--local", ".", "--checks", "Dangerous-Workflow", "--format", "json", "--show-details"], root));
    if (report.checks[0].score < 0) throw new Error("Scorecard failed: " + report.checks[0].reason);
    for (const detail of report.checks[0].details ?? []) {
      const found = /untrusted code checkout .*: (\.github\/workflows\/[^:]+):(\d+)$/s.exec(detail);
      if (!found) continue;
      const step = workflows[found[1]]?.steps.find((s) => s.line === Number(found[2]));
      if (step) untrusted.add(`${found[1]} ${step.entity}`);
      else unmatched.push(`${found[1]}:${found[2]}`);
    }
  }
  return { files, workflows, unparsed, artipacked: [...artipacked].sort(), unread, untrusted: [...untrusted].sort(), unmatched };
}

function product(bin, root, files) {
  const facts = [];
  const unknowns = [];
  const skipped = [];
  for (let i = 0; i < files.length; i += 100) {
    const report = JSON.parse(run(bin, ["extract", "-root", root, ...files.slice(i, i + 100)]));
    for (const file of report.files) {
      if (!file.result || file.result.skipped) skipped.push(file.path);
      for (const f of file.result?.facts ?? []) if (/^gha\.(workflow\.trigger|checkout\.)/.test(f.key)) facts.push({ file: file.path, ...f });
      for (const u of file.result?.unresolved ?? []) if (/^gha\.(workflow\.trigger|checkout\.)/.test(u.edge)) unknowns.push({ file: file.path, ...u });
    }
  }
  return { facts, unknowns, skipped };
}

function grade(bin, root, n) {
  const p = product(bin, root, walk(root));
  const bad = [];
  const skip = new Set([...p.skipped, ...n.unparsed]);
  const id = (f) => `${f.file} ${f.file.startsWith(".github/workflows/") ? f.entity : f.entity.slice(f.entity.indexOf("/") + 1)}`;
  const of = (key) => new Map(p.facts.filter((f) => f.key === key).map((f) => [id(f), f.value]));
  const persist = of("gha.checkout.persist");
  const ref = of("gha.checkout.ref");
  const count = { workflows: 0, checkouts: 0, off: 0, risky: 0, untrusted: 0, composite: 0, parserErrors: n.errors };
  const extra = [];
  for (const [file, w] of Object.entries(n.workflows)) {
    if (skip.has(file)) continue;
    count.workflows++;
    if (risky(w.events)) count.risky++;
    const events = p.facts.filter((f) => f.file === file && f.key === "gha.workflow.trigger").map((f) => f.value).sort();
    if (events.join() !== w.events.join()) bad.push(`${file}: events differ`);
    for (const step of w.steps) {
      const key = `${file} ${step.entity}`;
      count.checkouts++;
      if (persist.get(key) === "off") count.off++;
      if (persist.get(key) !== step.persist) bad.push(`${key}: persist ${persist.get(key)}, native ${step.persist}`);
      const got = ref.get(key);
      if (got !== step.ref && got !== "fork-head") bad.push(`${key}: ref ${got}, native ${step.ref}`);
      if (got === "fork-head" && risky(w.events) && !n.untrusted.includes(key)) extra.push(key);
    }
    for (const key of persist.keys()) {
      if (key.startsWith(file + " ") && !w.steps.some((s) => `${file} ${s.entity}` === key)) bad.push(`${key}: not a native checkout`);
    }
  }
  count.composite = [...persist.keys()].filter((k) => !k.startsWith(".github/workflows/")).length;
  const compared = (key) => !skip.has(key.split(" ")[0]) && !n.unread.includes(key.split(" ")[0]);
  const kept = [...persist].filter(([key, value]) => value !== "off" && compared(key)).map(([key]) => key);
  const flagged = n.artipacked.filter(compared);
  for (const key of kept) if (!flagged.includes(key)) bad.push(`${key}: not off, no artipacked finding`);
  for (const key of flagged) if (!kept.includes(key)) bad.push(`${key}: artipacked, product reads off or nothing`);
  for (const key of n.untrusted) {
    count.untrusted++;
    if (ref.get(key) !== "fork-head") bad.push(`${key}: Scorecard untrusted, product ${ref.get(key)}`);
  }
  for (const at of n.unmatched) bad.push(`${at}: Scorecard line matches no step`);
  return { count, bad: bad.sort(), extra: extra.sort(), unknowns: p.unknowns.map((u) => `${u.file} ${u.from} ${u.edge} ${u.reason}`).sort(), skipped: [...skip].sort(), unread: n.unread };
}

const load = (file) => JSON.parse(fs.readFileSync(file, "utf8"));
const place = (work, repo) => path.join(work, repo.replace("/", "__"));

function fetchSubject(dir, repo, commit) {
  if (fs.existsSync(dir + ".fetched")) return;
  fs.rmSync(dir, { recursive: true, force: true });
  const git = (...a) => run("git", ["-C", dir, ...a]);
  run("git", ["init", "-q", dir]);
  git("remote", "add", "origin", `https://github.com/${repo}.git`);
  git("sparse-checkout", "set", "--no-cone", "/.github/", "action.yml", "action.yaml");
  git("fetch", "-q", "--depth", "1", "--filter=blob:none", "origin", commit);
  git("checkout", "-q", "FETCH_HEAD");
  // A suppression comment would hide a finding from zizmor, and a
  // byte order mark would hide the whole file.
  for (const f of walk(dir)) {
    const file = path.join(dir, f);
    fs.writeFileSync(file, fs.readFileSync(file, "utf8").replace(/^\uFEFF/, "").replaceAll("zizmor: ignore", "zizmor-off"));
  }
  fs.writeFileSync(dir + ".fetched", commit);
}

// A record keeps only what grade reads: events -> workflow -> job -> steps. A
// step is its index, the persist class, the ref class, then "a" for an
// artipacked finding and "u" for a Scorecard report.
const letters = { persist: { "not-set": "n", on: "t", off: "f", expression: "e", other: "x" }, ref: { "not-set": "n", literal: "l", expression: "e" } };
const flows = ".github/workflows/";

function pack({ repo, commit, workflows, artipacked, untrusted, ...rest }) {
  const on = {};
  let errors = 0;
  const left = new Set(artipacked);
  for (const [file, w] of Object.entries(workflows)) {
    if (w.errors) errors++;
    const jobs = (on[w.events.join(" ")] ??= {})[file.slice(flows.length)] = {};
    for (const s of w.steps) {
      const [, job, index] = /^(.*)\/steps\[(\d+)\]$/.exec(s.entity);
      const key = `${file} ${s.entity}`;
      const code = index + letters.persist[s.persist] + letters.ref[s.ref] + (left.delete(key) ? "a" : "") + (untrusted.includes(key) ? "u" : "");
      jobs[job] = jobs[job] ? `${jobs[job]} ${code}` : code;
    }
  }
  const { unparsed, unread, unmatched } = rest;
  // Artipacked findings that are on no workflow checkout stay by name.
  const lists = Object.entries({ artipacked: [...left], unparsed, unread, unmatched }).filter(([, list]) => list.length);
  return { repo, commit, errors, on, ...Object.fromEntries(lists) };
}

function unpack({ errors, on, artipacked = [], unparsed = [], unread = [], unmatched = [] }) {
  const n = { errors, workflows: {}, artipacked: [...artipacked], untrusted: [], unparsed, unread, unmatched };
  const name = (kind, letter) => Object.entries(letters[kind]).find(([, l]) => l === letter)[0];
  for (const [events, files] of Object.entries(on)) {
    for (const [base, jobs] of Object.entries(files)) {
      const file = flows + base;
      const steps = Object.entries(jobs).flatMap(([job, codes]) => codes.split(" ").map((code) => {
        const [, index, persist, ref, a, u] = /^(\d+)(.)(.)(a?)(u?)$/.exec(code);
        const entity = `${job}/steps[${index}]`;
        if (a) n.artipacked.push(`${file} ${entity}`);
        if (u) n.untrusted.push(`${file} ${entity}`);
        return { entity, persist: name("persist", persist), ref: name("ref", ref) };
      }));
      n.workflows[file] = { events: events ? events.split(" ") : [], steps };
    }
  }
  return n;
}

if (mode === "fixtures") {
  const [dir] = args;
  const record = {};
  for (const name of fs.readdirSync(dir).filter((f) => f.endsWith(".yml")).sort()) {
    const root = fs.mkdtempSync(path.join(process.env.TMPDIR ?? "/tmp", "fixture-"));
    fs.mkdirSync(path.join(root, ".github/workflows"), { recursive: true });
    fs.copyFileSync(path.join(dir, name), path.join(root, ".github/workflows", name));
    const n = natives(root);
    fs.rmSync(root, { recursive: true });
    const w = n.workflows[`.github/workflows/${name}`];
    const bare = (list) => list.map((k) => k.split(" ")[1]);
    record[name] = {
      events: w.events,
      inputs: Object.fromEntries(w.steps.map((s) => [s.entity, s.inputs])),
      artipacked: bare(n.artipacked),
      untrusted: bare(n.untrusted),
    };
  }
  fs.writeFileSync(path.join(dir, "native.json"), JSON.stringify(record, null, 2) + "\n");
} else if (mode === "fetch" || mode === "record") {
  const [subjects, work, shard] = args;
  load(subjects).forEach(({ repo, commit }, i) => {
    if (i % 3 !== Number(shard)) return;
    const dir = place(work, repo);
    fetchSubject(dir, repo, commit);
    if (mode === "record" && !fs.existsSync(dir + ".json")) {
      const native = JSON.stringify({ repo, commit, ...natives(dir) });
      fs.writeFileSync(dir + ".tmp", native);
      fs.renameSync(dir + ".tmp", dir + ".json");
    }
  });
} else if (mode === "collect") {
  const [subjects, work, records] = args;
  const lines = load(subjects).map(({ repo }) => JSON.stringify(pack(load(place(work, repo) + ".json"))));
  fs.writeFileSync(records, "[\n" + lines.join(",\n") + "\n]\n");
} else {
  const [bin, subjects, work, records] = args;
  const native = load(records);
  const total = {};
  for (const { repo, commit } of load(subjects)) {
    const r = grade(bin, place(work, repo), unpack(native.find((n) => n.repo === repo && n.commit === commit)));
    const c = r.count;
    console.log(`| ${repo} | \`${commit.slice(0, 12)}\` | ${c.workflows} | ${c.checkouts} | ${c.off} | ${c.risky} | ${c.untrusted} | ${c.composite} |`);
    for (const [k, v] of Object.entries(c)) total[k] = (total[k] ?? 0) + v;
    for (const kind of ["bad", "extra", "unknowns", "skipped", "unread"]) {
      for (const line of r[kind]) console.log(`${kind} ${repo} ${line}`);
      total[kind] = (total[kind] ?? 0) + r[kind].length;
    }
  }
  console.log(JSON.stringify(total));
  if (total.bad || total.extra) process.exitCode = 1;
}
