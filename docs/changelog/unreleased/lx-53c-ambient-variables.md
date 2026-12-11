TypeScript and TSX extraction now reads direct-identifier program-level ambient
`const`, `let` and `var` declarations with the same kind as their ordinary
module-level forms. Ambient binding patterns and namespaces remain unread.
