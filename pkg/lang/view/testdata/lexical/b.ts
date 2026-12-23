#!/usr/bin/env node
// line "comment"
/** Doc é. */
import { join } from "node:path";

const a = 'x // y', b = "q\"/*r*/", re = /\/\/ "no"/g;
const t = `head ${a + `in ${b /* c */} out`} mid ${join("p", `q`)} tail`;
const u = `plain`, v = `${a}${b}`, w = `{ } $ ${{ k: "}" }.k}`;
type Route = `/api/${string}/x` | "lit";
type Empty = "";
export function f(x: number = 1 /* why */): string {
  return x > 0 ? "" : `é${x}é`; // done
}
declare module "virtual:mod" {}
