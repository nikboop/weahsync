#!/bin/sh
# pbsync, этап 0, тест 2.
# Вопросы: каким способом заставить библиотеку увидеть книгу, записанную приложением;
# запускается ли бинарник Go. Заодно копирует несколько системных программ
# в applications/pbsync/fw для разбора на ПК (файлы настроек и учётные данные не трогает).

D=/mnt/ext1/applications/pbsync
BOOKS=/mnt/ext1/Downloads
DB=/mnt/ext1/system/explorer-3/explorer-3.db
T=pbsync_t2.epub
DIALOG=/ebrmain/bin/dialog
SCANNER=/ebrmain/bin/scanner.app

PATH=$PATH:/ebrmain/bin:/ebrmain/cramfs/bin:/sbin:/usr/sbin:/bin:/usr/bin
export PATH

mkdir -p "$D/fw"

dlg() {
  "$DIALOG" 1 "" "$1" "OK" >/dev/null 2>&1
}

# защита от повторного запуска
if [ -f "$D/running" ] && kill -0 "$(cat "$D/running")" 2>/dev/null; then
  dlg "Тест уже идёт. Подождите окно «Готово»."
  exit 0
fi
echo $$ >"$D/running"

L=$D/test2-$(date +%H%M%S).log
exec >>"$L" 2>&1

sec() {
  sync
  echo
  echo "===== $* ===== $(date +%H:%M:%S)"
}

# run_to СЕКУНДЫ команда... : запускает команду и убивает её, если зависла
run_to() {
  t=$1
  shift
  "$@" &
  p=$!
  ( sleep "$t"; kill "$p" 2>/dev/null ) >/dev/null 2>&1 &
  w=$!
  wait "$p"
  r=$?
  kill "$w" 2>/dev/null
  return $r
}

indb() {
  run_to 15 sqlite3 "$DB" "select id, book_id, folder_id, filename, size from files where filename like 'pbsync%';"
  echo "sqlite rc=$?"
}

found() {
  n=$(run_to 15 sqlite3 "$DB" "select count(*) from files where filename='$T';" 2>/dev/null)
  [ "$n" = "1" ]
}

WIN=""
try() {
  if [ -n "$WIN" ]; then
    return 0
  fi
  sec "TRY: $*"
  run_to 60 "$@"
  echo "rc=$?"
  sleep 5
  indb
  if found; then
    WIN="$*"
    echo "RESULT: indexed after: $*"
  fi
}

grab() {
  pre=$1
  shift
  for f in "$@"; do
    if [ -f "$f" ]; then
      s=$(($(wc -c <"$f")))
      if [ "$s" -lt 8000000 ]; then
        cp "$f" "$D/fw/$pre$(basename "$f").bin"
        echo "copied $f $s rc=$?"
      else
        echo "skip big $f $s"
      fi
    else
      echo "missing $f"
    fi
  done
}

sec "START"
date
id
dlg "Тест 2. Нажмите OK и подождите до 4 минут, ничего не нажимая. В конце появится окно «Готово»."

sec "GO HELLO"
if [ -f "$D/hello.bin" ]; then
  run_to 20 "$D/hello.bin"
  echo "hello rc=$?"
else
  echo "нет hello.bin"
fi

sec "WAIT SYSTEM SCANNER"
i=0
while pidof scanner.app >/dev/null 2>&1 && [ $i -lt 40 ]; do
  sleep 3
  i=$((i + 1))
done
echo "waited: $((i * 3)) s"
ps w | grep -i -e scan -e explorer | grep -v grep
ls -la "$SCANNER" /ebrmain/cramfs/bin/scanner.app
ls -la /mnt/ext1/system/explorer-3/
indb

sec "WRITE BOOK"
# как в будущем приложении: временный .part, потом переименование
cp "$D/test2.bin" "$BOOKS/$T.part"
echo "cp rc=$?"
mv "$BOOKS/$T.part" "$BOOKS/$T"
echo "mv rc=$?"
sync
ls -la "$BOOKS"

sec "AUTO-INDEX CHECK (20 s)"
sleep 20
indb
if found; then
  WIN="auto (ничего не делали)"
  echo "RESULT: auto-indexed"
fi

try "$SCANNER"
try "$SCANNER" "$BOOKS/$T"
try "$SCANNER" "$BOOKS"

sec "AFTER TRIES"
echo "WIN=$WIN"
indb
run_to 15 sqlite3 "$DB" "select id, title, author from books_impl where title like 'PBSYNC%';"
ps w | grep -i -e scan -e explorer | grep -v grep

sec "IV2SH PROBE"
run_to 5 /ebrmain/bin/iv2sh
echo "iv2sh rc=$?"
run_to 5 /ebrmain/bin/iv2sh --help
echo "iv2sh --help rc=$?"

sec "COPY FOR ANALYSIS"
B=/ebrmain/cramfs/bin
grab "" $B/scanner.app $B/iv2sh $B/dialog $B/netagent $B/run_script $B/new_task.app $B/openbook $B/book_info.app $B/bookinfo.app $B/cloud_book_loader.app $B/send_to_pb.app $B/input_dialog.app $B/netscript.sh $B/webbrowser.sh $B/backup.sh $B/json2cfg.sh $B/gen_cover_cache.sh $B/mediaexplorer.app
grab "apps_" /ebrmain/applications/*
grab "lib_" /ebrmain/lib/libinkview.so /ebrmain/cramfs/lib/libinkview.so
cat /ebrmain/.version
ls -la "$D/fw"

sec "END"
date
rm -f "$D/running"
sync

if [ -n "$WIN" ]; then
  dlg "Готово. Библиотека увидела книгу. Откройте Библиотеку и проверьте, есть ли книга PBSYNC TEST 2. Потом подключите читалку к компьютеру."
else
  dlg "Готово. Откройте Библиотеку и проверьте, есть ли книга PBSYNC TEST 2 (скорее всего, пока нет). Потом подключите читалку к компьютеру."
fi
sync
