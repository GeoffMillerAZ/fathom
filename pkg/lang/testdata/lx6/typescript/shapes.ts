/*
 * License header with no gap: a plain block comment is not a doc form in
 * TypeScript, so it binds to nothing.
 */
import { helper } from "./helper";

/** plainBlock is a plain JSDoc block above a function. */
function plainBlock(): number { return 0; }

/** gap is separated from its function by a blank line. */

function gap(): number { return 0; }

/**
 * multiLine is documented by a JSDoc block
 * over several lines.
 */
function multiLine(): number { return 0; }

/* plainForm is under a plain block comment, which is not a doc form. */
function plainForm(): number { return 0; }

/** exported has export in its lead. */
export function exported(): number { return helper(); }

/** arrow is a const arrow function: const is in the lead. */
export const arrow = (): number => 0;

function sealed(_target: unknown): void {}
function log(_target: unknown, _key: string): void {}

/** Widget is a decorated class: the decorator is in the lead. */
@sealed
export class Widget {
  /** size is a documented method. */
  size(): number { return 0; }

  /** count is a documented field. */
  count = 0;

  /** decorated is a member with a decorator in its lead. */
  @log
  decorated(): void {}

  @log
  /** insidePrefix has its doc inside the declaration prefix. */
  insidePrefix(): void {}
}

/** Shape is a documented interface. */
export interface Shape {
  /** area is a documented member. */
  area(): number;
}

/** Id is a documented type alias. */
export type Id = string;

/** Color is a documented enum. */
export enum Color {
  Red,
  Green,
}

/** Space is a documented namespace. */
export namespace Space {
  /** inner is a documented function in a namespace. */
  export function inner(): number { return 0; }
}

/** overloaded has an overload signature. */
export function overloaded(x: string): string;
/** the second overload. */
export function overloaded(x: number): number;
export function overloaded(x: unknown): unknown { return x; }

const aboveTrailing = 1; /** a trailing doc-form comment on the line above */
function afterTrailing(): number { return aboveTrailing; }

function declTrailing(): number { return 0; } /** trailing on the declaration line */

/** onLine ends on the declaration line */ function onLine(): number { return 0; }

/** twoA is the doc of the first of two declarations on one line. */
function twoA(): void {} function twoB(): void {}

/** defaultFn is the default export. */
export default function defaultFn(): number { return 0; }

function undocumented(): number { return 0; }

/**
 * License-like JSDoc header with a gap below it binds to nothing.
 */

function afterLicense(): number { return 0; }

/** the first of two adjacent JSDoc blocks. */
/** adjacent is documented by two JSDoc blocks in a row: one run. */
export function adjacent(): number { return 0; }

/** shared documents a statement with two declarators: the first binds it. */
export const shared1 = 1, shared2 = 2;

/** Indented is a documented class. */
export class Indented {
  /** outer sits directly above the decorator; the doc below is inside the prefix. */
  @log
  /** insidePrefix has its indented doc inside the declaration prefix. */
  insidePrefix(): void {}
}
