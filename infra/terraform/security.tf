# Security group = sunucunun güvenlik duvarı: "hangi kapıya (port) kim gelebilir?"
# Yazılmayan her şey KAPALIDIR.
#   var.my_ip     -> sadece senin adresin
#   "0.0.0.0/0"   -> internetteki herkes

resource "aws_security_group" "k3s" {
  name        = "installment-k3s"
  description = "k3s server"
  vpc_id      = data.aws_vpc.default.id
}

# Kapı 22 (SSH): sunucuya terminalden girmek. Kim girebilmeli?
resource "aws_vpc_security_group_ingress_rule" "ssh" {
  security_group_id = aws_security_group.k3s.id
  ip_protocol       = "tcp"
  from_port         = 22
  to_port           = 22
  cidr_ipv4         = var.my_ip # TODO(Mehmet) #1
}

# Kapı 6443 (Kubernetes API): kubectl ile cluster'ı yönetmek. Kim yönetebilmeli?
resource "aws_vpc_security_group_ingress_rule" "k8s_api" {
  security_group_id = aws_security_group.k3s.id
  ip_protocol       = "tcp"
  from_port         = 6443
  to_port           = 6443
  cidr_ipv4         = var.my_ip # TODO(Mehmet) #2
}

# Kapı 80 (HTTP): uygulamamız. Kim ulaşabilmeli?
resource "aws_vpc_security_group_ingress_rule" "http" {
  security_group_id = aws_security_group.k3s.id
  ip_protocol       = "tcp"
  from_port         = 80
  to_port           = 80
  cidr_ipv4         = "0.0.0.0/0" # TODO(Mehmet) #3
}

# Dışarı çıkış serbest: sunucu paket ve imaj indirebilsin.
resource "aws_vpc_security_group_egress_rule" "all" {
  security_group_id = aws_security_group.k3s.id
  ip_protocol       = "-1"
  cidr_ipv4         = "0.0.0.0/0"
}
