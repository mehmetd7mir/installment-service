# Security group = firewall of the server. Anything not listed is closed.
# var.my_ip = only my address, "0.0.0.0/0" = everyone

resource "aws_security_group" "k3s" {
  name        = "installment-k3s"
  description = "k3s server"
  vpc_id      = data.aws_vpc.default.id
}

# port 22 (SSH)
resource "aws_vpc_security_group_ingress_rule" "ssh" {
  security_group_id = aws_security_group.k3s.id
  ip_protocol       = "tcp"
  from_port         = 22
  to_port           = 22
  cidr_ipv4         = var.my_ip
}

# port 6443 (Kubernetes API, kubectl)
resource "aws_vpc_security_group_ingress_rule" "k8s_api" {
  security_group_id = aws_security_group.k3s.id
  ip_protocol       = "tcp"
  from_port         = 6443
  to_port           = 6443
  cidr_ipv4         = var.my_ip
}

# port 80 (HTTP, the app)
resource "aws_vpc_security_group_ingress_rule" "http" {
  security_group_id = aws_security_group.k3s.id
  ip_protocol       = "tcp"
  from_port         = 80
  to_port           = 80
  cidr_ipv4         = "0.0.0.0/0"
}

# all outgoing traffic allowed (package and image downloads)
resource "aws_vpc_security_group_egress_rule" "all" {
  security_group_id = aws_security_group.k3s.id
  ip_protocol       = "-1"
  cidr_ipv4         = "0.0.0.0/0"
}
