import type { usedType, usedInterface, usedEnum } from "./types";
import { type usedConstEnum, usedNamespace, usedDeclared, usedDeclaredFn } from "./types.js";
import type * as types from "./types";
import * as more from "./more";
let a: types.usedDeclaredClass;
let b: more.usedQualified;
let c: typeof more.usedQueried;
class K implements more.usedImplemented {}
export type { usedAbstract, usedClass as usedRenamed } from "./types";
import { usedOverload, usedMerged, usedConst, usedGeneric, usedRenamed, usedAbstract } from "./typeuse";
import { usedA, usedB, usedC, usedFunction } from "./more";
