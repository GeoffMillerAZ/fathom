package deps

// GoConditionalName exposes the sibling scan's target-name rule to the
// external K643 count without adding it to the package's API.
func GoConditionalName(name string) bool { return goConditionalName(name) }
