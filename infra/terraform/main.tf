terraform {
  required_version = ">= 1.9"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

# provider: plugin that talks to AWS
provider "aws" {
  region = var.region

  # tag on every resource, easy to find in the console
  default_tags {
    tags = { Project = "installment-service" }
  }
}

# data: read something that already exists
data "aws_vpc" "default" {
  default = true
}

# latest Ubuntu 24.04 (arm64); 099720109477 is Canonical
data "aws_ami" "ubuntu" {
  most_recent = true
  owners      = ["099720109477"]

  filter {
    name   = "name"
    values = ["ubuntu/images/hvm-ssd-gp3/ubuntu-noble-24.04-arm64-server-*"]
  }
}

# resource: something Terraform creates
resource "aws_key_pair" "ssh" {
  key_name   = "installment-key"
  public_key = file(pathexpand(var.ssh_public_key_path))
}

resource "aws_instance" "k3s" {
  ami                    = data.aws_ami.ubuntu.id
  instance_type          = var.instance_type
  key_name               = aws_key_pair.ssh.key_name
  vpc_security_group_ids = [aws_security_group.k3s.id]

  # runs once on first boot: installs k3s
  user_data = file("${path.module}/user_data.sh")

  # IMDSv2 required (token for instance metadata)
  metadata_options {
    http_tokens = "required"
  }

  # "standard": slows down when credits run out, no extra cost
  credit_specification {
    cpu_credits = "standard"
  }

  root_block_device {
    volume_size = 20
    volume_type = "gp3"
  }

  lifecycle {
    ignore_changes = [ami] # do not rebuild the server for a new image
  }

  tags = { Name = "installment-k3s" }
}

output "public_ip" {
  value = aws_instance.k3s.public_ip
}
