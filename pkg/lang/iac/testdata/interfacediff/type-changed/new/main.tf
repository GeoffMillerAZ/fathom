variable "a" {
  type    = string
  default = "x"
}

variable "b" {
  type = object({ x = number })
}

output "o" {
  value = var.a
}
