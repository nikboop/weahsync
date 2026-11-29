#!/bin/sh
# Сборка Weahsync для читалки (PocketBook PB618: Linux, ARMv7).
# Запуск из Git Bash:  sh tools/build.sh
#
# Результат в build/dist:
#   Weahsync.app, weahsync/weahsync.bin, weahsync/icon*.bmp  — копируются в applications на читалке;
#   weahsync-<версия>.wup — подписанное обновление, его можно отправить на читалку как книгу.
set -e
cd "$(dirname "$0")/.."
ROOT=$PWD

export GOROOT="$ROOT/.tools/go"
export GOPATH="$ROOT/.tools/gopath"
export GOCACHE="$ROOT/.tools/gocache"
export GOTOOLCHAIN=local
export GOTELEMETRY=off
GO="$GOROOT/bin/go.exe"

VERSION=$(tr -d ' \r\n' <VERSION)
KEY="$ROOT/.keys/update_ed25519"
DIST="$ROOT/build/dist"

rm -rf "$DIST"
mkdir -p "$DIST/weahsync"

# Ключ подписи обновлений создаётся один раз и остаётся только на этом компьютере.
(cd tools/wup && "$GO" run . keygen "$KEY" "$ROOT/app/update_key.go")

# Иконки вшиваются в программу: PNG для телефона, BMP для меню читалки.
# BMP кладётся и в комплект установки, чтобы значок был виден до первого запуска.
(cd tools/icongen && "$GO" run . "$ROOT/app/static" "$ROOT/build/icons" >/dev/null)
cp build/icons/weahsync.bmp app/static/weahsync.bmp
cp build/icons/weahsync.bmp "$DIST/weahsync/weahsync.bmp"
cp build/icons/weahsync.bmp "$DIST/weahsync/weahsync_f.bmp"

(cd app && "$GO" vet ./... && "$GO" test ./...)
(cd app && GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 "$GO" build -trimpath \
  -ldflags "-s -w -X main.version=$VERSION" -o "$DIST/weahsync/weahsync.bin" .)

# Скрипт запуска: только LF, без BOM.
tr -d '\r' <app/Weahsync.app >"$DIST/Weahsync.app"

(cd tools/wup && "$GO" run . pack "$KEY" "$VERSION" "$DIST/weahsync/weahsync.bin" "$DIST/weahsync-$VERSION.wup")

# Файлы для страницы выпусков GitHub: архив для первой установки и пара для автообновления.
REL="$ROOT/build/release"
rm -rf "$REL"
mkdir -p "$REL"
cp "$DIST/weahsync-$VERSION.wup" "$REL/weahsync.wup"
printf '%s\n' "$VERSION" >"$REL/version.txt"
(cd tools/wup && "$GO" run . zip "$REL/weahsync.zip" "$DIST" Weahsync.app weahsync)
ls -la "$REL"

ls -la "$DIST" "$DIST/weahsync"
