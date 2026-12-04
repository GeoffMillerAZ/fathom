/*
 * License header with no gap: a plain block comment is not a doc form in
 * JavaScript, so it binds to nothing.
 */
import { helper } from "./helper.js";

/** plainBlock is a plain JSDoc block above a function. */
function plainBlock() { return 0; }

/** gap is separated from its function by a blank line. */

function gap() { return 0; }

/**
 * multiLine is documented by a JSDoc block
 * over several lines.
 */
function multiLine() { return 0; }

/* plainForm is under a plain block comment, which is not a doc form. */
function plainForm() { return 0; }

// lineForm is under a line comment, which is not a doc form.
function lineForm() { return 0; }

/** exported has export in its lead. */
export function exported() { return helper(); }

/** arrow is a const arrow function: const is in the lead. */
const arrow = () => 0;

/** Widget is a documented class. */
export class Widget {
  /** size is a documented method. */
  size() { return 0; }

  /** count is a documented field. */
  count = 0;

  /** static helper method. */
  static make() { return new Widget(); }
}

const aboveTrailing = 1; /** a trailing doc-form comment on the line above */
function afterTrailing() { return 0; }

function declTrailing() { return 0; } /** trailing on the declaration line */

/** onLine ends on the declaration line */ function onLine() { return 0; }

/** twoA is the doc of the first of two declarations on one line. */
function twoA() {} function twoB() {}

/** docThenLine has a line comment between its doc and itself. */
// a line comment directly above
function docThenLine() { return 0; }

/** LIMIT is a documented constant. */
export const LIMIT = 10;

/** defaultFn is the default export. */
export default function defaultFn() { return 0; }

function undocumented() { return 0; }

/** Dangling comment at the end of the file binds to nothing. */
