export function removed(a: string, b: number) {}
export function added(a: string) {}
export function moved(a: string, b = 1) {}
export function optional(a: string) {}
export function required(a?: string) {}
export function values(a: number = 1, b = "x", c = [1, 2]) {}
export function absorbed(a: string, b: string) {}
export function restGone(...a: string[]) {}
export function toRest(a: string) {}
export function renamed(before: string) {}
export function rewritten(a = "x", b = [1, 2]) {}
export function typedThis(this: Window, a: string) {}
export const arrow = async (a: string, b: string) => a;
export const expression = function (a: string) {};
export default function (a: string) {}
export namespace Space {
  export function inside(a: string, b: string) {}
}
export function gone(a: string) {}
