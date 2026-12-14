variable "region" {
  type    = string
  default = "eu-north-1" # Stockholm
}

variable "instance_type" {
  type    = string
  default = "t4g.small" # 2 vCPU, 2 GB, arm64 (AWS Free planda izinli)
}

variable "ssh_public_key_path" {
  type    = string
  default = "~/.ssh/installment.pub"
}

# Senin ev/ofis IP'n. Repoya girmemesi için terraform.tfvars dosyasında durur (.gitignore'da).
variable "my_ip" {
  type        = string
  description = "Örnek: 203.0.113.7/32  (/32 = tam olarak tek adres)"
}
