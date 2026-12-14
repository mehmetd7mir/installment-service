terraform {
  required_version = ">= 1.9"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

# provider: Terraform'un AWS ile konuşmasını sağlayan eklenti.
provider "aws" {
  region = var.region

  # Oluşan her kaynağa etiket: konsolda "bu projeden ne kaldı?" diye kolayca bulunur.
  default_tags {
    tags = { Project = "installment-service" }
  }
}

# data = AWS'de ZATEN var olan bir şeyi oku (bir şey oluşturmaz).
data "aws_vpc" "default" {
  default = true
}

# En güncel resmi Ubuntu 24.04 (arm64) imajı. 099720109477 = Canonical (Ubuntu'nun sahibi).
data "aws_ami" "ubuntu" {
  most_recent = true
  owners      = ["099720109477"]

  filter {
    name   = "name"
    values = ["ubuntu/images/hvm-ssd-gp3/ubuntu-noble-24.04-arm64-server-*"]
  }
}

# resource = Terraform'un OLUŞTURACAĞI şey.
resource "aws_key_pair" "ssh" {
  key_name   = "installment-key"
  public_key = file(pathexpand(var.ssh_public_key_path))
}

resource "aws_instance" "k3s" {
  ami                    = data.aws_ami.ubuntu.id
  instance_type          = var.instance_type
  key_name               = aws_key_pair.ssh.key_name
  vpc_security_group_ids = [aws_security_group.k3s.id]

  # Sunucu ilk açıldığında bu script bir kez çalışır: k3s kurar.
  user_data = file("${path.module}/user_data.sh")

  # IMDSv2 zorunlu (sunucu metadata'sı için token gerekir, güvenlik).
  metadata_options {
    http_tokens = "required"
  }

  # "standard": CPU kredisi bitince yavaşlar ama ekstra ücret YAZMAZ.
  credit_specification {
    cpu_credits = "standard"
  }

  root_block_device {
    volume_size = 20
    volume_type = "gp3"
  }

  lifecycle {
    ignore_changes = [ami] # yeni Ubuntu imajı çıktı diye sunucuyu silip yeniden kurma
  }

  tags = { Name = "installment-k3s" }
}

output "public_ip" {
  value = aws_instance.k3s.public_ip
}
