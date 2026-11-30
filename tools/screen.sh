#!/bin/sh
# Пересобирает экран читалки: картинки и программу wscreen.
# Результат кладётся в app/static и хранится в репозитории, поэтому обычной
# сборке (tools/build.sh) ни браузер, ни компилятор C не нужны.
#
# Нужны: Microsoft Edge (рисует картинку из app/screen/screen.html) и
# Zig в .tools/zig (собирает wscreen.c для ARM). Запуск: sh tools/screen.sh
set -e
cd "$(dirname "$0")/.."
ROOT=$PWD

export GOROOT="$ROOT/.tools/go"
export GOPATH="$ROOT/.tools/gopath"
export GOCACHE="$ROOT/.tools/gocache"
export GOTOOLCHAIN=local
export GOTELEMETRY=off
GO="$GOROOT/bin/go.exe"
ZIG="$ROOT/.tools/zig/zig.exe"
SDK="$ROOT/.tools/sdk"

EDGE="/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"
[ -f "$EDGE" ] || EDGE="/c/Program Files/Microsoft/Edge/Application/msedge.exe"

mkdir -p build/screen app/static "$SDK"

# 1. Картинки 758×1024 для двух языков.
PAGE="file:///$(cygpath -m "$ROOT/app/screen/screen.html")"
for lang in ru en; do
  "$EDGE" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=1 \
    --window-size=758,1024 --virtual-time-budget=2000 \
    --screenshot="$(cygpath -w "$ROOT/build/screen/$lang.png")" "$PAGE?lang=$lang" 2>/dev/null
  (cd tools/gray && "$GO" run . "$ROOT/build/screen/$lang.png" "$ROOT/app/static/screen-$lang.png" 758 1024)
done

# 2. Программа экрана. Библиотека InkView для линковки берётся из открытого SDK PocketBook.
if [ ! -f "$SDK/libinkview.so" ]; then
  curl -sSL -o "$SDK/libinkview.so" \
    "https://raw.githubusercontent.com/pocketbook/SDK_6.3.0/6.5/SDK-B288/usr/arm-obreey-linux-gnueabi/sysroot/usr/local/lib/libinkview.so"
fi
# Библиотека передаётся файлом: так компоновщик не требует остальных библиотек прошивки.
"$ZIG" cc -target arm-linux-gnueabi.2.23 -mcpu=cortex_a7 -Os -Wl,--strip-all \
  -o "$ROOT/app/static/wscreen.bin" app/screen/wscreen.c "$SDK/libinkview.so"
ls -la app/static
