#!/bin/bash
# runs once as root on first boot. Log: /var/log/cloud-init-output.log
set -euxo pipefail

# get the public IP from the metadata service (IMDSv2)
TOKEN=$(curl -sfX PUT "http://169.254.169.254/latest/api/token" -H "X-aws-ec2-metadata-token-ttl-seconds: 300")
PUBLIC_IP=$(curl -sf -H "X-aws-ec2-metadata-token: $TOKEN" http://169.254.169.254/latest/meta-data/public-ipv4)

# k3s = small Kubernetes. --tls-san: the certificate is also valid for the public IP
curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="server --tls-san $PUBLIC_IP" sh -
