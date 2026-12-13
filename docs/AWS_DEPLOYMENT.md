# AWS deployment (synthetic demo) and Amazon Bedrock

> This stack runs the **evaluation demo** (`FRONT_DESK_DEMO=1`, fixed synthetic accounts). For a real facility use [`compose.yaml`](../compose.yaml) (first-run setup, no demo data) and put Caddy in front of it for HTTPS.

Status: **deployed once on 13 December 2026 (see Observed below); Bedrock not verified.** Keep all data synthetic: the demo sign-in does not verify identity.

## Architecture

One EC2 instance (t3.small or larger, Amazon Linux 2023) running Docker Compose: Caddy (HTTPS, automatic certificate) → Go app (`FRONT_DESK_LISTEN=0.0.0.0:8080`) → PostgreSQL volume. The app calls Amazon Bedrock Converse for the AI intake assistant using the instance role. No AWS secret is stored on the server.

## One-time AWS setup (needs the owner's AWS account)

1. **Bedrock model access.** In the Bedrock console (chosen region), enable access to the Anthropic model you want. Copy its exact model ID or inference profile ID into `BEDROCK_MODEL`. The code does not guess an ID.
2. **IAM role for the instance.** Trust `ec2.amazonaws.com`. Policy: `bedrock:InvokeModel` on the model ARN (and on the inference profile and its underlying foundation-model ARNs if you use a profile). Nothing else.
3. **EC2 instance.** Attach the role. Security group: inbound 80 and 443 from anywhere, 22 only from your IP. Set the instance metadata **hop limit to 2** (containers reach the role through IMDSv2): `aws ec2 modify-instance-metadata-options --instance-id <id> --http-put-response-hop-limit 2 --http-tokens required`.
4. **DNS.** Point a name at the instance's Elastic IP and set it as `PUBLIC_HOST`. Without a name, set `PUBLIC_HOST=:80` and use the IP over plain HTTP (not for anything shared).
5. **Budget.** Create an AWS Budget alert. `AI_PER_MINUTE` caps model calls for all visitors; beyond it the safety rules answer without the model.

## Deploy

```
ssh ec2-user@<ip>
curl -fsSL https://raw.githubusercontent.com/Raktim94/Vaidyantra/main/deploy/aws/bootstrap.sh | bash
cd Vaidyantra/deploy/aws && nano .env      # DB_PASSWORD, PUBLIC_HOST, BEDROCK_MODEL
sudo docker compose up -d --build
curl https://<PUBLIC_HOST>/healthz         # {"status":"ok"}
```

Open `https://<PUBLIC_HOST>/staff/`, sign in with a demo account, and run an AI intake suggestion. The result's badge shows `AI · <model>` when Bedrock answered and `Safety rules only` otherwise.

## Credentials order (api/bedrock.go)

`AWS_BEARER_TOKEN_BEDROCK` (Bedrock API key) → `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY` → ECS container credentials → EC2 instance role. Use the instance role on AWS. Use a Bedrock API key only for a quick local test.

## Public-host safety

`FRONT_DESK_PUBLIC_HOSTS` widens only the loopback host check (HTTPS origins are accepted for listed hosts only). Anyone who can reach the site can sign in as any demo role, so: synthetic data only, no real patient names or numbers, and tear the stack down after judging (`sudo docker compose down -v`).

## Observed (13 December 2026, ap-south-1, t3.small, Amazon Linux 2023)

- Docker Compose build and start worked after installing the `buildx` plugin (Compose needs buildx 0.17 or later; `bootstrap.sh` now installs it).
- Caddy obtained a Let's Encrypt certificate for a `<ip-with-dashes>.sslip.io` name. `GET /healthz` returned `{"status":"ok"}` over HTTPS.
- Demo sign-in works only over HTTPS: the staff cookie is `__Host-` prefixed and `Secure`, so plain HTTP on an IP cannot sign in.
- AI intake answered from the safety rules (`source: rules`): routine for a sore throat, emergency for chest pain with trouble breathing.
- Remote access used AWS Systems Manager with an instance role. Attach the role before the instance first boots, or reboot the instance so the agent picks it up.

## Update: Cloudflare Tunnel instead of a public IP (13 December 2026)

The demo now runs at `https://hospital.raktimranjit.in` through a named Cloudflare Tunnel. The Elastic IP was released and the security group has **no inbound rules**: `cloudflared` makes an outbound connection, Cloudflare terminates HTTPS, and Caddy serves plain HTTP on port 80 inside the instance (`PUBLIC_HOST=:80`). `FRONT_DESK_PUBLIC_HOSTS` is set to the tunnel hostname in `docker-compose.override.yml`. The tunnel token is stored in AWS Systems Manager Parameter Store (SecureString) and read by the instance role. Observed over HTTPS: `/healthz` ok, demo sign-in, and rule-backed intake (routine, then emergency). The instance still uses an ordinary public IPv4 address for outbound traffic.

## Unverified

Real Bedrock call (not yet made: the account had no Bedrock model access when tested; including the hand-written SigV4 signer: if instance-role calls return 403, try `AWS_BEARER_TOKEN_BEDROCK` first to separate signing from IAM problems), model ID, IAM policy sufficiency, Docker image build, Compose startup, Caddy certificate issuance. Record the results in the Evidence Pack once run.
