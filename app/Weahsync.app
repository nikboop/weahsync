#!/bin/sh
# Weahsync: приём книг с телефона.
# Программа — weahsync/weahsync.bin, журнал последнего запуска — weahsync/weahsync.log.
D=/mnt/ext1/applications/weahsync
BIN=$D/weahsync.bin

# Отметка о запуске пишется первой: по ней видно, что скрипт вообще стартовал.
echo "launcher start $(date) args: $*" >"$D/launcher.log" 2>&1

# Необязательная диагностика: выполняется, только если рядом лежит diag.sh.
if [ -f "$D/diag.sh" ]; then
  sh "$D/diag.sh" >"$D/diag.log" 2>&1 &
fi

# Обновление, принятое в прошлый раз, начинает работать с этого запуска.
if [ -f "$BIN.new" ]; then
  [ -f "$BIN" ] && mv -f "$BIN" "$BIN.old"
  mv -f "$BIN.new" "$BIN"
  UPDATED=1
fi

"$BIN" >"$D/weahsync.log" 2>&1
RC=$?
echo "launcher end $(date) rc=$RC" >>"$D/launcher.log" 2>&1

# Если обновлённая программа не запустилась, возвращаем прошлую.
if [ -n "$UPDATED" ] && [ $RC -ge 126 ] && [ -f "$BIN.old" ]; then
  mv -f "$BIN" "$BIN.bad"
  mv -f "$BIN.old" "$BIN"
  /ebrmain/bin/dialog 1 "" "Обновление Weahsync не запустилось, возвращена прошлая версия. Запустите приложение ещё раз." "OK" >/dev/null 2>&1
fi
