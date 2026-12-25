package a

import "strings"

// Upper says what Upper does with value.
func Upper(value string) string {
	const note = "value of\tresult"
	/* block text
	   result here */
	result := strings.ToUpper(value) // out
	_ = `raw result
	second value`
	return result + note
}
