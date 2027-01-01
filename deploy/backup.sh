#!/usr/bin/env bash
# 將資料庫備份到 deploy/backups/。備份含有所有文章、信箱和密碼雜湊，請妥善保管。
set -euo pipefail
cd "$(dirname "$0")"

umask 077
mkdir -p backups
# 加上隨機字串，同一秒的備份也不會互相覆蓋
partial=$(mktemp "backups/microblog-$(date -u +%Y%m%dT%H%M%SZ)-XXXXXX.sql.gz.partial")
file=${partial%.partial}
trap 'rm -f "$partial"' EXIT
# 不記錄 GTID(交易編號)，否則無法還原到同一個資料庫
docker compose exec -T db sh -c \
	'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysqldump -uroot --single-transaction --no-tablespaces --set-gtid-purged=OFF "$MYSQL_DATABASE"' |
	gzip >"$partial"
# mysqldump 完成時會在最後一行寫下 Dump completed，用來確認備份完整
if ! gzip -dc "$partial" | tail -n 1 | grep -q 'Dump completed'; then
	echo "The backup is incomplete" >&2
	exit 1
fi
mv "$partial" "$file"
echo "deploy/$file"
