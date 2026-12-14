#!/bin/bash
# Sunucu ilk açılışta root olarak bir kez çalıştırır. Log: /var/log/cloud-init-output.log
set -euxo pipefail

# Kendi public IP'sini AWS metadata servisinden (IMDSv2) öğren.
TOKEN=$(curl -sfX PUT "http://169.254.169.254/latest/api/token" -H "X-aws-ec2-metadata-token-ttl-seconds: 300")
PUBLIC_IP=$(curl -sf -H "X-aws-ec2-metadata-token: $TOKEN" http://169.254.169.254/latest/meta-data/public-ipv4)

# k3s = hafif Kubernetes. --tls-san: sertifika public IP için de geçerli olsun (dışarıdan kubectl).
curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="server --tls-san $PUBLIC_IP" sh -
