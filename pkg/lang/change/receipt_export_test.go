package change

// AdmitReceiptLanguage lets a recording grade a language the receipt does not answer for. The result restores the
// list.
func AdmitReceiptLanguage(dialect string) func() {
	was := receiptLanguages[dialect]
	receiptLanguages[dialect] = true
	return func() { receiptLanguages[dialect] = was }
}
