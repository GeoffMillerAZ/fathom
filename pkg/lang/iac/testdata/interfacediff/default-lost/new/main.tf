variable "a" {
  type = string
}

variable "b" {
  type = list(number)
}

output "o" {
  value = var.a
}
