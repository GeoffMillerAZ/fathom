package view

// ReadLicenceValue lets the reuse comparison treat a native written value as the reader treats a header's.
func ReadLicenceValue(value string) string {
	expression, _ := readLicenceValue(value)
	return expression
}

// ListedLicenceIDs lets the native-field check use the pinned names
// independently of the manifest reader and its expression parser.
const ListedLicenceIDs = spdxLicenceIDs
