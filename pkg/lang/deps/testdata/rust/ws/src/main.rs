mod a;
mod b;
#[cfg(test)]
mod t;

use crate::a::Thing;
use serde::Serialize;

fn main() {
    let thing: Option<Thing> = None;
    println!("{}", thing.is_none());
    b::inner::f();
    let _ = u32::MAX;
}
