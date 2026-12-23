resource "null_resource" "a" {
  lifecycle {
    precondition {
      condition     = var.on
      error_message = "off"
    }
  }
}
