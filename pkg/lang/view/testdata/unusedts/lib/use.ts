import { usedStarred, usedAliased, usedSourced, usedSpace } from "./hub";
import usedRequired = require("./required");
export import usedReexported = require("./required2");
let a: typeof import("./queried");
let b: import("./member").usedMember;
let c: import("./generic").usedBox<string>;
let d: Array<import("./array.js").usedElement>;
declare module "./augmented" { interface usedAugmented { b: number } }
export const deadInUse = 1;
export const deadSelf = 1;
console.log(deadSelf);
