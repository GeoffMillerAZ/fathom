variable "a" {
  type = number
}

variable "b" {
  type = list(number)
}

output "o" {
  value = var.a
}
