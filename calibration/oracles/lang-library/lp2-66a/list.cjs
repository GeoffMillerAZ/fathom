"use strict";
// The pinned compiler's file listing of one target at a time.
// usage: node list.cjs typescript.js ROOT TARGETS.json
// prints {target: {"source": [...], "config": [...]}}: the tree files the
// program of that target lists, and the tsconfig.json, jsconfig.json and
// package.json files in scope of them. Paths only. null means no listing.
const fs = require("node:fs");
const path = require("node:path");
const [compiler, rootArg, targetsFile] = process.argv.slice(2);
const ts = require(path.resolve(compiler));
if (ts.version !== "6.0.3") throw new Error("unexpected compiler version");
const root = fs.realpathSync(rootArg);
const relative = (file) => path.relative(root, file).split(path.sep).join("/");
const inside = (file) => {
  const rel = relative(file);
  return !rel.startsWith("../") && !rel.split("/").includes("node_modules");
};
function nearest(file, names) {
  for (let dir = path.dirname(file); ; dir = path.dirname(dir)) {
    for (const name of names) {
      const found = path.join(dir, name);
      if (fs.existsSync(found)) return found;
    }
    if (dir === root || dir === path.dirname(dir)) return undefined;
  }
}
const parsed = new Map();
function config(file) {
  if (!parsed.has(file)) {
    const source = ts.readJsonConfigFile(file, ts.sys.readFile);
    const result = ts.parseJsonSourceFileConfigFileContent(source, ts.sys, path.dirname(file), undefined, file);
    parsed.set(file, { options: result.options, chain: [file, ...(source.extendedSourceFiles || [])] });
  }
  return parsed.get(file);
}
const cache = new Map();
const out = {};
for (const target of JSON.parse(fs.readFileSync(targetsFile, "utf8"))) {
  const file = path.join(root, target);
  const own = nearest(file, ["tsconfig.json", "jsconfig.json"]);
  const options = {
    ...(own ? config(own).options : { module: ts.ModuleKind.Node16, moduleResolution: ts.ModuleResolutionKind.Node16 }),
    types: [], noLib: true, allowJs: true, noEmit: true,
  };
  const key = own || "";
  if (!cache.has(key)) cache.set(key, new Map());
  const host = ts.createCompilerHost(options);
  const read = host.getSourceFile;
  host.getSourceFile = (name, version, ...rest) => {
    const id = name + " " + JSON.stringify(version);
    if (!cache.get(key).has(id)) cache.get(key).set(id, read(name, version, ...rest));
    return cache.get(key).get(id);
  };
  const program = ts.createProgram({ rootNames: [file], options, host });
  const listed = program.getSourceFiles().map((f) => path.resolve(f.fileName));
  if (!listed.includes(file)) {
    out[target] = null;
    continue;
  }
  const configs = new Set();
  for (const source of listed.filter(inside)) {
    const project = nearest(source, ["tsconfig.json", "jsconfig.json"]);
    if (project) for (const item of config(project).chain) configs.add(path.resolve(item));
    const manifest = nearest(source, ["package.json"]);
    if (manifest) configs.add(manifest);
  }
  out[target] = {
    source: listed.filter((f) => f !== file && inside(f)).map(relative).sort(),
    config: [...configs].filter(inside).map(relative).sort(),
  };
}
process.stdout.write(JSON.stringify(out) + "\n");
