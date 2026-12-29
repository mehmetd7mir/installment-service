variable "region" {
  type    = string
  default = "eu-north-1" # Stockholm
}

variable "instance_type" {
  type    = string
  default = "t4g.small" # 2 vCPU, 2 GB, arm64
}

variable "ssh_public_key_path" {
  type    = string
  default = "~/.ssh/installment.pub"
}

# my IP; lives in terraform.tfvars (git-ignored)
variable "my_ip" {
  type        = string
  description = "Example: 203.0.113.7/32 (/32 means exactly one address)"
}
