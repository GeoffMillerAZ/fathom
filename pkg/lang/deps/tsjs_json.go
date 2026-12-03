package deps

import (
	"encoding/json"
	"unicode/utf8"
)

// readJSONDependencies accounts for import and embed in bounded JSON data.
// Configuration readers can interpret the same keys under their own contracts.
func readJSONDependencies(src []byte, out *result) {
	code := UnknownParseError
	if utf8.Valid(src) {
		if json.Valid(src) {
			return
		}

		// Ask the standard parser which error stopped it. Its depth
		// diagnostics differ between the two supported JSON modes.
		var unused json.RawMessage
		if syntax, ok := json.Unmarshal(src, &unused).(*json.SyntaxError); ok {
			switch syntax.Error() {
			case "exceeded max depth",
				"invalid character '[' exceeded max depth",
				"invalid character '{' exceeded max depth":
				code = UnknownReadLimit
			}
		}
	}
	out.addUnknown(Unknown{Code: code, DecidableBy: []DecidableBy{DecideObservation}})
}
