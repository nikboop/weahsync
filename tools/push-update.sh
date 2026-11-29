#!/bin/sh
# Отправляет собранное обновление на читалку по Wi-Fi, без кабеля.
# Читалка и компьютер должны быть в одной сети, на читалке открыт Weahsync.
#
#   sh tools/push-update.sh              # адрес по умолчанию: weahsync.local:8080
#   sh tools/push-update.sh 192.168.100.186:8080
set -e
cd "$(dirname "$0")/.."
VERSION=$(tr -d ' \r\n' <VERSION)
FILE="build/dist/weahsync-$VERSION.wup"
HOST=${1:-weahsync.local:8080}

[ -f "$FILE" ] || { echo "нет $FILE — сначала sh tools/build.sh"; exit 1; }
echo "читалка: $(curl -sS -m 8 "http://$HOST/api/info" | head -c 60)…"
curl -sS -m 120 -T "$FILE" "http://$HOST/upload?name=weahsync-$VERSION.wup"
echo
curl -sS -m 8 -X POST "http://$HOST/api/done"
echo
