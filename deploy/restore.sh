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
previous=$(./backup.sh)
echo "$previous"
docker compose stop app
if ! gzip -dc "$file" | docker compose exec -T db sh -c \
	'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -uroot "$MYSQL_DATABASE"'; then
	echo "The restore failed and the site is still stopped. To return to the previous data, run:" >&2
	echo "  deploy/restore.sh $previous" >&2
	exit 1
fi
docker compose up -d --wait app
echo "Restored $file"
