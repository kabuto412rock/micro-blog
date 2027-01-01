#!/usr/bin/env bash
# 建立可以直接登入的帳號。關閉註冊時也能使用。
set -euo pipefail
cd "$(dirname "$0")"

if [[ $# -ne 3 ]]; then
	echo "usage: deploy/create-user.sh <ID> <name> <email>" >&2
	exit 1
fi
if [[ -t 0 ]]; then
	read -rsp "Password (at least 10 characters): " password
	echo
	read -rsp "Repeat the password: " repeated
	echo
	if [[ $password != "$repeated" ]]; then
		echo "The passwords do not match" >&2
		exit 1
	fi
else
	read -r password
fi
printf '%s\n' "$password" | docker compose exec -T app ./micro-blog create-user "$@"
