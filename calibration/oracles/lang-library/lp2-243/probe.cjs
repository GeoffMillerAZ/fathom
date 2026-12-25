// node probe.cjs TREE
// Writes one probe file beside each tracked manifest that imports each of its
// dependencies, and prints their paths. The paths of the manifests come on stdin.
const fs = require('fs');
const path = require('path');
const [tree] = process.argv.slice(2);
for (const file of fs.readFileSync(0, 'utf8').split('\n').filter(Boolean)) {
  let manifest;
  try { manifest = JSON.parse(fs.readFileSync(path.join(tree, file), 'utf8')); } catch { continue; }
  const names = new Set(['optionalDependencies', 'dependencies', 'devDependencies', 'peerDependencies']
    .flatMap((s) => Object.keys(manifest[s] || {})));
  if (!names.size) continue;
  const probe = path.join(path.dirname(file), '__lp2243__.ts');
  fs.writeFileSync(path.join(tree, probe), [...names].sort().map((n) => `import '${n}';\n`).join(''));
  console.log(probe);
}
