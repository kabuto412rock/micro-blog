#!/usr/bin/env bash
# 在 CI 啟動整套正式環境並檢查。會刪除該環境的資料，請勿在正式主機執行。
set -euo pipefail
[[ ${CI:-} == true ]] || { echo "This script only runs in CI" >&2; exit 1; }
cd "$(dirname "$0")/../.."
# deploy/ 的腳本也會讀取這個設定
export COMPOSE_FILE="$PWD/deploy/compose.yml:$PWD/.github/compose.ci.yml"
compose=(docker compose)

finish() {
	local result=$?
	if [[ $result -ne 0 ]]; then
		echo "Programs using ports 80 and 443:"
		sudo ss -ltnp '( sport = :80 or sport = :443 )' || true
	fi
	"${compose[@]}" logs --tail 50
	"${compose[@]}" down -v
}
trap finish EXIT

fail() { echo "FAILED: $*" >&2; exit 1; }
expect() { [[ $2 == "$3" ]] || fail "$1: got '$2', want '$3'"; echo "ok: $1"; }
# localhost 使用 Caddy 自己簽發的憑證，所以略過憑證檢查
site() { curl -sk "$@"; }
status() { site -o /dev/null -w '%{http_code}' "$@"; }
login() { printf '{"userID":"%s","password":"%s"}' "$1" "$2"; }

deploy/setup.sh localhost
expect "settings are private" "$(stat -c %a deploy/.env)" 600
if deploy/setup.sh localhost 2>/dev/null; then fail "setup replaced existing settings"; fi
# CI 改用 127.0.0.1，所以另外確認正式環境的設定：只有 Caddy 對外開放
expect "production ports" "$(docker compose -f deploy/compose.yml config --format json |
	jq -r '[.services | to_entries[] | .key as $name | .value.ports[]? | "\($name) \(.host_ip // "*"):\(.published)/\(.protocol)"] | join(" ")')" \
	"caddy *:80/tcp caddy *:443/tcp caddy *:443/udp"
"${compose[@]}" up -d --build --wait --wait-timeout 300

expect "home page" "$(status --retry 10 --retry-delay 1 --retry-all-errors https://localhost/)" 200
expect "HTTP redirects to HTTPS" "$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' http://localhost/)" "308 https://localhost/"
site -D - -o /dev/null https://localhost/login | grep -qi '^strict-transport-security:' || fail "HSTS is missing"
site -D - -o /dev/null https://localhost/login | grep -i '^set-cookie:' | grep -qi 'secure' || fail "the cookie is not Secure"
asset=$("${compose[@]}" exec -T app sh -c 'ls frontend/dist/assets/*.js | head -n 1')
expect "article editor is built" "$(status "https://localhost/assets/${asset##*/}")" 200
expect "registration is closed" "$(status https://localhost/register)" 403
if curl -s -m 3 http://localhost:8080/ >/dev/null; then fail "the app is reachable without Caddy"; fi
if (exec 3<>/dev/tcp/127.0.0.1/3306) 2>/dev/null; then fail "the database is reachable from outside"; fi
if "${compose[@]}" exec -T app env | grep -q MYSQL_ROOT_PASSWORD; then fail "the app has the database root password"; fi

echo 'correct horse battery' | deploy/create-user.sh owner Owner owner@example.com
api=https://localhost/api/v1
signin() { site -H 'Content-Type: application/json' "$@" "$api/login"; }
token=$(signin -d "$(login owner 'correct horse battery')" | jq -r '.token // .access_token // empty')
[[ -n $token ]] || fail "the new account cannot log in"
create() {
	status -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
		-d "{\"title\":\"$1\",\"content\":\"備份測試\",\"public\":true}" "$api/articles"
}
expect "create an article" "$(create before-backup)" 201

backup=$(deploy/backup.sh)
expect "backups are private" "$(stat -c %a "$backup")" 600
first=$(deploy/backup.sh) second=$(deploy/backup.sh)
[[ $first != "$second" && -s $first && -s $second ]] || fail "a backup replaced another one"
expect "create a later article" "$(create after-backup)" 201
deploy/restore.sh "$backup" --yes
page=$(site --retry 10 --retry-delay 1 --retry-all-errors https://localhost/)
grep -q before-backup <<<"$page" || fail "the restored article is missing"
if grep -q after-backup <<<"$page"; then fail "restore kept newer data"; fi
echo "ok: backup and restore"

# 更換 X-Forwarded-For 不能避開登入次數限制
for i in 1 2 3 4 5; do
	signin -o /dev/null -H "X-Forwarded-For: 203.0.113.$i" -d "$(login owner wrong)"
done
expect "forged addresses are still limited" \
	"$(signin -o /dev/null -w '%{http_code}' -H 'X-Forwarded-For: 203.0.113.99' -d "$(login owner wrong)")" 429
# 從另一個位址連線的訪客不受影響
expect "other visitors are not limited" \
	"$(docker run --rm --network micro-blog-production_web curlimages/curl@sha256:7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c \
		-sk -o /dev/null -w '%{http_code}' --connect-to localhost:443:caddy:443 \
		-H 'Content-Type: application/json' -d "$(login owner wrong)" "$api/login")" 401
echo "All deployment checks passed"
