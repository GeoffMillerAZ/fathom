// Asks graphql-js what broke between consecutive revisions of pinned schema files. Bench only.
//
//   node oracle.mjs -tools <dir with node_modules/graphql> -subjects subjects.tsv -corpus <new folder>
//   node oracle.mjs -tools <dir> -pairs <folder of NAME.old.graphql and NAME.new.graphql> -out native.json
import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { createRequire } from "node:module";

const args = Object.fromEntries(process.argv.slice(2).reduce((a, v, i, all) => (i % 2 ? a : [...a, [v.slice(1), all[i + 1]]]), []));
const gql = createRequire(path.resolve(args.tools, "package.json"))("graphql");

// Each rule reads the key of a change from its description: t type, f field, a argument, m member.
const rules = {
  TYPE_REMOVED: [/^(?:Standard scalar )?(?<t>\w+) was removed/],
  TYPE_CHANGED_KIND: [/^(?<t>\w+) changed from/],
  TYPE_REMOVED_FROM_UNION: [/^(?<m>\w+) was removed from union type (?<t>\w+)\./],
  TYPE_ADDED_TO_UNION: [/^(?<m>\w+) was added to union type (?<t>\w+)\./],
  VALUE_REMOVED_FROM_ENUM: [/^(?<m>\w+) was removed from enum type (?<t>\w+)\./],
  VALUE_ADDED_TO_ENUM: [/^(?<m>\w+) was added to enum type (?<t>\w+)\./],
  REQUIRED_INPUT_FIELD_ADDED: [/^A required field (?<f>\w+) on input type (?<t>\w+) was added/],
  OPTIONAL_INPUT_FIELD_ADDED: [/^An optional field (?<f>\w+) on input type (?<t>\w+) was added/],
  IMPLEMENTED_INTERFACE_REMOVED: [/^(?<t>\w+) no longer implements interface (?<m>\w+)\./],
  IMPLEMENTED_INTERFACE_ADDED: [/^(?<m>\w+) added to interfaces implemented by (?<t>\w+)\./],
  FIELD_REMOVED: [/^(?<t>\w+)\.(?<f>\w+) was removed/],
  FIELD_CHANGED_KIND: [/^(?<t>\w+)\.(?<f>\w+) changed type/],
  REQUIRED_ARG_ADDED: [/^A required arg (?<a>\w+) on (?<t>\w+)\.(?<f>\w+) was added/],
  OPTIONAL_ARG_ADDED: [/^An optional arg (?<a>\w+) on (?<t>\w+)\.(?<f>\w+) was added/],
  ARG_REMOVED: [/^(?<t>\w+)\.(?<f>\w+) arg (?<a>\w+) was removed/],
  ARG_CHANGED_KIND: [/^(?<t>\w+)\.(?<f>\w+) arg (?<a>\w+) has changed type/],
  ARG_DEFAULT_VALUE_CHANGE: [/^(?<t>\w+)\.(?<f>\w+) arg (?<a>\w+) (?:has changed )?defaultValue/],
  DIRECTIVE_REMOVED: [/^(?<d>\w+) was removed\./],
  REQUIRED_DIRECTIVE_ARG_ADDED: [/^A required arg (?<a>\w+) on directive (?<d>\w+) was added/],
  DIRECTIVE_ARG_REMOVED: [/^(?<a>\w+) was removed from (?<d>\w+)\./],
  DIRECTIVE_REPEATABLE_REMOVED: [/^Repeatable flag was removed from (?<d>\w+)\./],
  DIRECTIVE_LOCATION_REMOVED: [/^(?<m>\w+) was removed from (?<d>\w+)\./],
};

function key({ type, description }) {
  for (const re of rules[type] || []) {
    const g = re.exec(description)?.groups;
    if (g) return [type, g.d ? "@" + g.d : g.t, g.f || "", g.a || "", g.m || ""].join("|");
  }
  throw new Error("unread change: " + type + " " + description);
}

// A document builds alone when buildSchema takes it and every extension has its type.
function build(src) {
  const doc = gql.parse(src);
  const defined = new Set(doc.definitions.filter((d) => d.kind.endsWith("TypeDefinition")).map((d) => d.name.value));
  if (doc.definitions.some((d) => d.kind.endsWith("TypeExtension") && !defined.has(d.name.value))) throw new Error("orphan extension");
  return gql.buildSchema(src, { assumeValidSDL: true, assumeValid: true });
}

// native is null when either side does not build alone.
function native(before, after) {
  try {
    const a = build(before), b = build(after);
    return [...gql.findBreakingChanges(a, b), ...gql.findDangerousChanges(a, b)].map(key).sort();
  } catch (e) {
    if (e.message.startsWith("unread change")) throw e;
    return null;
  }
}

if (args.pairs) {
  const out = {};
  for (const file of fs.readdirSync(args.pairs).sort()) {
    if (!file.endsWith(".old.graphql")) continue;
    const name = file.slice(0, -".old.graphql".length);
    const read = (side) => fs.readFileSync(path.join(args.pairs, `${name}.${side}.graphql`), "utf8");
    out[name] = native(read("old"), read("new"));
  }
  fs.writeFileSync(args.out, JSON.stringify(out, null, 1) + "\n");
} else {
  fs.mkdirSync(args.corpus);
  const pairs = [];
  for (const line of fs.readFileSync(args.subjects, "utf8").split("\n")) {
    if (!line || line.startsWith("#")) continue;
    const [name, url, commit, file, revisions] = line.split("\t");
    const repo = path.join(args.corpus, name + ".git");
    const git = (...a) => execFileSync("git", a, { maxBuffer: 1 << 28, encoding: "utf8" });
    git("clone", "--quiet", "--filter=blob:none", "--no-checkout", url, repo);
    const commits = git("-C", repo, "log", "--first-parent", "--format=%H", "-n", revisions, commit, "--", file).trim().split("\n").reverse();
    fs.mkdirSync(path.join(args.corpus, name));
    let last;
    for (const [i, c] of commits.entries()) {
      let src;
      try {
        src = git("-C", repo, "show", `${c}:${file}`);
      } catch {
        last = undefined;
        continue;
      }
      const at = `${name}/${String(i).padStart(4, "0")}-${c.slice(0, 12)}.graphql`;
      fs.writeFileSync(path.join(args.corpus, at), src);
      if (last) pairs.push({ subject: name, before: last.at, after: at, native: native(last.src, src) });
      last = { at, src };
    }
    console.error(name, commits.length);
  }
  fs.writeFileSync(path.join(args.corpus, "pairs.json"), JSON.stringify(pairs) + "\n");
  const n = { pairs: pairs.length, alone: 0, byKind: {}, bySubject: {} };
  for (const p of pairs) {
    if (p.native === null) continue;
    n.alone++;
    for (const k of p.native) {
      const kind = k.split("|")[0];
      n.byKind[kind] = (n.byKind[kind] || 0) + 1;
      (n.bySubject[p.subject] ||= {})[kind] = (n.bySubject[p.subject][kind] || 0) + 1;
    }
  }
  console.error(JSON.stringify(n));
}
