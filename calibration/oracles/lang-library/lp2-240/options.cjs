// node options.cjs TYPESCRIPT_DIR
// Says for each compiler option the reader stops on whether a resolution of the pinned compiler changes with it.
const ts = require(process.argv[2]);
const files = {
  '/p/a.ts': '', '/p/a.ios.ts': '', '/p/other/b.ts': '', '/p/s.d.css.ts': '', '/p/s.css': '',
  '/p/roots/x/index.d.ts': '',
  '/p/node_modules/q/package.json': '{"name":"q","exports":{".":{"mine":"./mine.d.ts","default":"./main.d.ts"}},"types":"./legacy.d.ts","imports":{}}',
  '/p/node_modules/q/mine.d.ts': '', '/p/node_modules/q/main.d.ts': '', '/p/node_modules/q/legacy.d.ts': '',
  '/p/package.json': '{"name":"p","imports":{"#a":"./a.ts"}}',
};
const host = {
  fileExists: (f) => f in files, readFile: (f) => files[f],
  directoryExists: (d) => Object.keys(files).some((f) => f.startsWith(d.replace(/\/$/, '') + '/')),
  getCurrentDirectory: () => '/p', realpath: (f) => f,
};
const base = { moduleResolution: ts.ModuleResolutionKind.Bundler, module: ts.ModuleKind.ESNext };
const names = ['./a', './other/b', './b', './s.css', './a.js', 'q', 'x', '#a', 'tslib'];
const resolve = (extra) => names.map((n) => {
  const m = ts.resolveModuleName(n, '/p/main.ts', { ...base, ...extra }, host).resolvedModule;
  return m ? m.resolvedFileName : '';
}).join(' ');
const cases = {
  moduleDetection: [1, 2, 3].map((v) => ({ moduleDetection: v })),
  rootDirs: [{ rootDirs: ['/p', '/p/other'] }],
  moduleSuffixes: [{ moduleSuffixes: ['.ios', ''] }],
  customConditions: [{ customConditions: ['mine'] }],
  resolvePackageJsonExports: [{ resolvePackageJsonExports: false }],
  resolvePackageJsonImports: [{ resolvePackageJsonImports: false }],
  allowArbitraryExtensions: [{ allowArbitraryExtensions: true }],
  typeRoots: [{ typeRoots: ['/p/roots'] }],
  noResolve: [{ noResolve: true }],
};
const without = resolve({});
for (const [name, values] of Object.entries(cases)) {
  console.log(name, values.some((v) => resolve(v) !== without) ? 'changes' : 'same');
}
