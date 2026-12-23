variable "a" {
  type    = string
  default = "x"
}

variable "b" {
  type = list(number)
}

output "o" {
  value = var.a
}

variable "c" {
  default = 1
}
