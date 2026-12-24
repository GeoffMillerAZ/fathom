import { join } from "path";
import { join as glue, resolve } from "node:path";
import * as ns from "node:path";
import def from "path";

declare const dir: string;

join(dir, "package.json");
join(dir, dir);
join(dir, `static`, "x");
join(dir);
join(...[dir, "spread"]);
glue(dir, "node_modules/.bin");
ns.join(dir, "ns");
def.join(dir, "def");
ns.posix.join(dir, "posix");
resolve(dir, "other");
[dir].join("/");
export const indirect = [dir].map(join);

export function shadowed(join: (a: string, b: string) => string) {
  return join(dir, "not-this");
}
