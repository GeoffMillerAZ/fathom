export type usedQualified = 1;
export const usedQueried = 1;
export interface usedImplemented {}
export type deadQualified = 1;
export const deadQueried = 1;
export interface deadImplemented {}
export default interface DefaultOnly {}
export const deadA = 1, deadB = 1, deadC = 1;
export function deadFunction() {}
export function* deadGenerator() {}
export let deadLet: number, deadOptional: string;
export const { deadKey, other: deadRenamedKey } = {} as any, [deadElement] = [1];
export default class {}
export const usedA = 1, usedB = 1, usedC = 1;
export function usedFunction() {}
