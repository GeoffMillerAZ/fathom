check "a" {
  assert {
    condition     = var.on
    error_message = "off"
  }
}
