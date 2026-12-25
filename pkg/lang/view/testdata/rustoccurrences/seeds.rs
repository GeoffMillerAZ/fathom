#![allow(dead_code)]
//! Inner doc naming value.
/** Outer doc naming value. */
/* outer /* nested value */ still a comment value */
#[derive(Clone, Debug)]
pub struct Holder<'a, value: 'static> {
    r#type: &'a str,
}

macro_rules! each {
    ($($value:expr),* $(,)?) => {{ $(print!("{value} {0}", $value);)* $crate::done() }};
}

fn literals<'r#loop>() {
    let value = ['a', '\'', '\u{41}', 'é', '"'];
    let bytes = (b'a', b'\'', b"value\"", br#"value "quoted""#, c"value", cr"value\");
    let raw = r##"value "# still"##;
    let numbers = (1u32, 0x1F_u8, 1e10, 1.0e-5f64, 2E+3, 1., 1..value, 1.max(2), 1usize+value, 0xE+value);
    'outer: loop { break 'outer; }
    println!("{value:?} \
              more {r#type}");
    let union = r#fn.gen(été, _unused, _);
}
