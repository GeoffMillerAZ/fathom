variable "a" {
  type    = string
  default = "x"
}

variable "d" {
  type = list(number)
}

output "o" {
  value = var.a
}
