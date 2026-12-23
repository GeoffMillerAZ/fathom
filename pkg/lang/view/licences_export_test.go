package view

// ReadLicenceValue lets the reuse comparison treat a native written value as the reader treats a header's.
func ReadLicenceValue(value string) string {
	expression, _ := readLicenceValue(value)
	return expression
}
