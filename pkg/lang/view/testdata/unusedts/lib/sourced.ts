export type usedSourced = 1;
export type usedSourced2 = 1;
export type deadSourced = 1;
const local = 1;
export { local as deadAliased, local as deadChained };
export type { deadLocalType, deadLocalType as deadLocalAlias };
type deadLocalType = 1;
export * as deadSpaceAll from "./queried";
