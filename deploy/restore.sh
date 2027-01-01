#!/usr/bin/env bash
# 以備份取代目前的資料。還原前會先備份目前的資料，還原期間網站會暫停。
set -euo pipefail

if [[ $# -lt 1 || ! -f $1 ]]; then
	echo "usage: deploy/restore.sh <backup.sql.gz> [--yes]" >&2
	exit 1
fi
file=$(realpath "$1")
cd "$(dirname "$0")"
if ! gzip -dc "$file" | tail -n 1 | grep -q 'Dump completed'; then
	echo "$file is not a complete backup" >&2
	exit 1
fi
if [[ ${2:-} != --yes ]]; then
	read -rp "This replaces the current articles and accounts. Type restore to continue: " answer
	[[ $answer == restore ]] || exit 1
fi

echo "Backing up the current data first:"
./backup.sh
docker compose stop app
gzip -dc "$file" | docker compose exec -T db sh -c \
	'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -uroot "$MYSQL_DATABASE"'
docker compose up -d --wait app
echo "Restored $file"
