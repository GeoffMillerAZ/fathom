### Fixed

- Cross-root package links now use the workspace rules from `rollup`, including pnpm member lists and nested `**` patterns. A broad npm wildcard keeps an earlier exclusion in force. Unreadable membership stays unresolved, and an unmatched Cargo import reports an unread manifest when one prevents a decision.
