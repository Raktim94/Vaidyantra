#!/usr/bin/env bash
# Run once on a fresh Amazon Linux 2023 EC2 instance as ec2-user.
set -euo pipefail
sudo dnf install -y docker git
sudo systemctl enable --now docker
sudo mkdir -p /usr/local/lib/docker/cli-plugins
sudo curl -fsSL https://github.com/docker/compose/releases/latest/download/docker-compose-linux-x86_64 -o /usr/local/lib/docker/cli-plugins/docker-compose
sudo chmod +x /usr/local/lib/docker/cli-plugins/docker-compose
sudo curl -fsSL https://github.com/docker/buildx/releases/download/v0.19.3/buildx-v0.19.3.linux-amd64 -o /usr/local/lib/docker/cli-plugins/docker-buildx
sudo chmod +x /usr/local/lib/docker/cli-plugins/docker-buildx
[ -d Vaidyantra ] || git clone https://github.com/Raktim94/Vaidyantra
cd Vaidyantra/deploy/aws
[ -f .env ] || { cp .env.example .env; echo "Edit deploy/aws/.env, then run: sudo docker compose up -d --build"; exit 0; }
sudo docker compose up -d --build
