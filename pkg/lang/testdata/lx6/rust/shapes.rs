//! Crate-level inner doc: binds nothing in Phase 2.

// License header with no gap: a plain line comment is not a doc form in Rust,
// so it binds to nothing.
use std::fmt;

/// plain_block is a plain outer doc above a function.
pub fn plain_block() -> i32 { 0 }

/// gap is separated from its function by a blank line.

pub fn gap() -> i32 { 0 }

/**
 * multi_line is documented by an outer block doc
 * over several lines.
 */
pub fn multi_line() -> i32 { 0 }

/// attributed has an attribute between the doc and the declaration.
#[inline]
pub fn attributed() -> i32 { 0 }

#[inline]
/// interleaved has its doc between attributes: it reads 0.
#[must_use]
pub fn interleaved() -> i32 { 0 }

#[doc = "doc_attr is documented only by a doc attribute: it reads 0."]
pub fn doc_attr() -> i32 { 0 }

//// quad_slash is under four slashes, which is not a doc form.
pub fn quad_slash() -> i32 { 0 }

/*** triple_star is under a triple-star block, which is not a doc form. */
pub fn triple_star() -> i32 { 0 }

// line_form is under a plain line comment, which is not a doc form.
pub fn line_form() -> i32 { 0 }

pub const ABOVE: i32 = 1; /// a trailing doc-form comment on the line above
pub fn after_trailing() -> i32 { 0 }

pub fn decl_trailing() -> i32 { 0 } /// trailing on the declaration line

/** on_line ends on the declaration line */ pub fn on_line() -> i32 { 0 }

/// two_a is the doc of the first of two declarations on one line.
pub fn two_a() {} pub fn two_b() {}

/// Point is a documented struct.
#[derive(Debug, Clone)]
pub struct Point {
    /// x is a documented field.
    pub x: i32,
    pub y: i32, // only a trailing comment
}

/// Color is a documented enum.
pub enum Color {
    /// Red is a documented variant.
    Red,
    Green,
}

/// Shape is a documented trait.
pub trait Shape {
    /// area is a documented trait method.
    fn area(&self) -> f64;

    /// Unit is a documented associated type.
    type Unit;
}

/// The impl block of Point.
impl Point {
    /// new is a documented method.
    pub fn new(x: i32, y: i32) -> Self { Point { x, y } }

    /// ORIGIN is a documented associated constant.
    pub const ORIGIN: i32 = 0;
}

impl fmt::Display for Point {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result { write!(f, "{}", self.x) }
}

/// inner_mod is a documented module.
pub mod inner_mod {
    //! Module inner doc: binds nothing in Phase 2.

    /// nested is a documented function in a module.
    pub fn nested() -> i32 { 0 }
}

/// Alias is a documented type alias.
pub type Alias = Point;

/// LIMIT is a documented constant.
pub const LIMIT: usize = 10;

/// COUNTER is a documented static.
pub static COUNTER: i32 = 0;

/// square is a documented macro.
macro_rules! square {
    ($x:expr) => { $x * $x };
}

/// doc_then_line has a plain comment between its doc and itself.
// a line comment directly above
pub fn doc_then_line() -> i32 { square!(1) }

pub fn undocumented() -> i32 { 0 }

/// Outer-doc header with a gap below it binds to nothing.

pub fn after_header() -> i32 { 0 }

// Dangling comment at the end of the file binds to nothing.
