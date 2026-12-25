// Prints, for each path read from stdin, the byte ranges of the identifiers
// that proc-macro2 finds, without keywords and lifetimes.
use proc_macro2::{Spacing, TokenStream, TokenTree};
use std::io::BufRead;

const KEYWORDS: &str = "_ abstract as async await become box break const continue crate do dyn else enum extern \
false final fn for if impl in let loop macro match mod move mut override priv pub ref return self Self static \
struct super trait true try type typeof unsafe unsized use virtual where while yield";

fn walk(stream: TokenStream, src: &str, base: usize, out: &mut Vec<(usize, usize)>) {
    let mut lifetime = false;
    for tree in stream {
        let quote = matches!(&tree, TokenTree::Punct(p) if p.as_char() == '\'' && p.spacing() == Spacing::Joint);
        match tree {
            TokenTree::Group(group) => walk(group.stream(), src, base, out),
            TokenTree::Ident(ident) if !lifetime => {
                let range = ident.span().byte_range();
                let (start, end) = (range.start + base, range.end + base);
                let text = ident.to_string();
                // A doc comment becomes a `doc` identifier that was never written.
                if src.get(start..end) == Some(text.as_str()) && !KEYWORDS.split(' ').any(|k| k == text) {
                    out.push((start, end));
                }
            }
            _ => {}
        }
        lifetime = quote;
    }
}

fn main() {
    for path in std::io::stdin().lock().lines() {
        let path = path.unwrap();
        let src = String::from_utf8(std::fs::read(&path).unwrap());
        let mut names = Vec::new();
        let readable = match &src {
            Ok(src) => {
                let base = if src.starts_with('\u{feff}') { 3 } else { 0 };
                let mut body = src[base..].to_string();
                // A shebang is not a token. Blank it and keep the offsets.
                if body.starts_with("#!") && !body[2..].trim_start().starts_with('[') {
                    let end = body.find('\n').unwrap_or(body.len());
                    body.replace_range(..end, &" ".repeat(end));
                }
                match body.parse::<TokenStream>() {
                    Ok(stream) => {
                        walk(stream, src, base, &mut names);
                        true
                    }
                    Err(_) => false,
                }
            }
            Err(_) => false,
        };
        let list: Vec<String> = names.iter().map(|(a, b)| format!("[{a}, {b}]")).collect();
        println!("{readable}\t[{}]", list.join(", "));
    }
}
