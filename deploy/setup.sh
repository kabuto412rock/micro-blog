#!/usr/bin/env bash
# 建立正式環境的 deploy/.env，密碼與金鑰都重新隨機產生。已存在時不會覆寫。
set -euo pipefail
cd "$(dirname "$0")"

site=${1:-}
if [[ ! $site =~ ^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$ ]]; then
	echo "usage: deploy/setup.sh <domain>    (for example blog.example.com, without https://)" >&2
	exit 1
fi
if [[ -e .env || -L .env ]]; then
	echo "deploy/.env already exists; keeping it" >&2
	exit 1
fi

umask 077
temporary=$(mktemp .env.XXXXXX)
trap 'rm -f "$temporary"' EXIT
secret() { openssl rand -hex 32; }
cat >"$temporary" <<EOF
# 正式環境的設定，含密碼與金鑰，請勿 commit 或傳給別人
SITE_ADDRESS=$site
MYSQL_ROOT_PASSWORD=$(secret)
MYSQL_PASSWORD=$(secret)
SESSION_SECRET=$(secret)
CSRF_SECRET=$(secret)

# 改為 true 會開放任何人註冊，需要先設定下方的寄信服務
REGISTRATION_ENABLED=false

# 寄信服務(需支援 STARTTLS)。沒有設定時無法寄出驗證信和重設密碼信。
SMTP_HOST=
SMTP_PORT=587
SMTP_USERNAME=
SMTP_PASSWORD=
SMTP_FROM=
EOF
mv "$temporary" .env
trap - EXIT
echo "Created deploy/.env for $site"
