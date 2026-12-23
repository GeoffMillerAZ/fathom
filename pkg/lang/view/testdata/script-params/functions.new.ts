export function removed(a: string) {}
export function added(a: string, b: number, c?: string, d = 2) {}
export function moved(b: number, a: string) {}
export function optional(a?: string) {}
export function required(a: string) {}
export function values(a: string = 2, b = 'x', c = [
  1, // note
  2,
]) {}
export function absorbed(...rest: string[]) {}
export function restGone(a: string) {}
export function toRest(...a: string) {}
export function renamed(after: string) {}
export function rewritten(
  a = 'x', // note
  b = [1, 2],
) {}
export function typedThis(a: string) {}
export const arrow = async (b: string) => b;
export const expression = (a: string, b: string) => {};
export default function (a: string, b: string) {}
export namespace Space {
  export function inside(a: string) {}
}
