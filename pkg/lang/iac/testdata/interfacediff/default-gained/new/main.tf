variable "a" {
  type    = string
  default = "x"
}

variable "b" {
  type    = list(number)
  default = []
}

output "o" {
  value = var.a
}
