### Fixed

- Pipeline construction avoids regex scratch and capture allocations when compiling document selectors, preserving existing key/index grammar and refusal messages.
