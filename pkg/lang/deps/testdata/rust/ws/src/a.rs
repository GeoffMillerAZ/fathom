use super::b::inner;

#[derive(Debug, Clone)]
pub struct Thing;

pub fn g() -> Vec<u8> {
    inner::f();
    Vec::new()
}
