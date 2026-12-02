"use strict";
// LX-40 native closure for TypeScript and JavaScript. New instrument: it does not
// edit or import deps-tsjs/trace.cjs. Per selected file, ts.createProgram with
// rootNames [file] under the same options as the DEP-M1 oracle (nearest
// tsconfig/jsconfig, else Node16; allowJs, noLib, types []). The closure is the
// program's source files filtered to tracked files outside node_modules and lib.
const fs = require("node:fs");
const path = require("node:path");
const crypto = require("node:crypto");
const [compilerArg, rootArg, inputFile, outFile, compilerSHA, tsVersion, nodeVersion] = process.argv.slice(2);
if (process.version !== nodeVersion) throw new Error("unexpected node");
if (crypto.createHash("sha256").update(fs.readFileSync(compilerArg)).digest("hex") !== compilerSHA) throw new Error("unexpected compiler digest");
const ts = require(path.resolve(compilerArg));
if (ts.version !== tsVersion) throw new Error("unexpected compiler version");
const root = fs.realpathSync(rootArg);
const { selected, tracked } = JSON.parse(fs.readFileSync(inputFile, "utf8"));
const trackedSet = new Set(tracked);
function rel(full) {
  const r = path.relative(root, full);
  if (r === ".." || r.startsWith(".." + path.sep) || path.isAbsolute(r)) return undefined;
  return r.split(path.sep).join("/");
}
function physicallyWithin(full) {
  if (rel(full) === undefined) return false;
  try { return rel(fs.realpathSync(full)) !== undefined; } catch { return false; }
}
const disk = {
  useCaseSensitiveFileNames: true,
  fileExists: (f) => physicallyWithin(f) && ts.sys.fileExists(f),
  readFile: (f) => physicallyWithin(f) ? ts.sys.readFile(f) : undefined,
  directoryExists: (d) => physicallyWithin(d) && ts.sys.directoryExists(d),
  getDirectories: (d) => physicallyWithin(d) ? ts.sys.getDirectories(d).filter(physicallyWithin) : [],
  readDirectory: (d, ...a) => physicallyWithin(d) ? ts.sys.readDirectory(d, ...a).filter(physicallyWithin) : [],
  realpath: (f) => physicallyWithin(f) ? ts.sys.realpath(f) : f,
  getCurrentDirectory: () => root,
};
function configFor(file) {
  for (let dir = path.dirname(file); ; dir = path.dirname(dir)) {
    for (const name of ["tsconfig.json", "jsconfig.json"]) {
      const c = path.join(dir, name);
      if (disk.fileExists(c)) return c;
    }
    if (dir === root) return "";
  }
}
const groups = new Map();
for (const r of selected) {
  const full = path.resolve(root, r);
  const c = configFor(full);
  if (!groups.has(c)) groups.set(c, []);
  groups.get(c).push(full);
}
const files = {}, gaps = {};
const sourceCache = new Map();
for (const [configFile, members] of groups) {
  let parsed;
  if (configFile) {
    parsed = ts.getParsedCommandLineOfConfigFile(configFile, {}, { ...disk, onUnRecoverableConfigFileDiagnostic: () => {} });
    const errs = parsed?.errors.filter((d) => d.code !== 18002 && d.code !== 18003);
    if (!parsed || errs.length) {
      for (const m of members) gaps[rel(m)] = "native-config-unavailable";
      continue;
    }
  }
  const options = {
    ...(parsed?.options || { module: ts.ModuleKind.Node16, moduleResolution: ts.ModuleResolutionKind.Node16 }),
    allowJs: true, noEmit: true, noLib: true, types: [],
  };
  const host = {
    ...ts.createCompilerHost(options), ...disk,
    useCaseSensitiveFileNames: () => true,
    writeFile: () => { throw new Error("emit attempted"); },
  };
  host.getSourceFile = (file, lv, onError) => {
    const key = file + "\0" + lv + "\0" + (configFile || "");
    if (sourceCache.has(key)) return sourceCache.get(key);
    const text = disk.readFile(file);
    const sf = text === undefined ? undefined : ts.createSourceFile(file, text, lv, true);
    sourceCache.set(key, sf);
    return sf;
  };
  for (const m of members) {
    const r = rel(m);
    try {
      const program = ts.createProgram({ rootNames: [m], options, host, projectReferences: parsed?.projectReferences });
      const names = program.getSourceFiles().map((s) => rel(s.fileName));
      if (!names.includes(r)) { gaps[r] = "native-not-in-program"; continue; }
      const items = new Set();
      for (const n of names) {
        if (n === undefined || n === r || !trackedSet.has(n)) continue;
        if (n.split("/").includes("node_modules")) continue;
        if (/(^|\/)lib\.[^/]*\.d\.ts$/.test(n)) continue;
        items.add("file:" + n);
      }
      files[r] = { items: [...items].sort() };
    } catch (e) {
      gaps[r] = "native-failure:" + String(e.message).slice(0, 80);
    }
  }
}
fs.writeFileSync(outFile, JSON.stringify({ files, gaps }));
