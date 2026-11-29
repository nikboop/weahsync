#!/bin/sh
# pbsync, этап 0: разведка на читалке.
# Читает общие сведения о системе (без файлов настроек и учётных данных).
# Пишет: лог в applications/pbsync/recon.log и одну тестовую книгу в Downloads.

D=/mnt/ext1/applications/pbsync
L=$D/recon.log
BOOKS=/mnt/ext1/Downloads
mkdir -p "$D"
exec >"$L" 2>&1

PATH=$PATH:/ebrmain/bin:/ebrmain/cramfs/bin:/sbin:/usr/sbin:/bin:/usr/bin
export PATH

sec() {
  sync
  echo
  echo "===== $* ====="
}

# run_to СЕКУНДЫ команда... : запускает команду и убивает её, если зависла
run_to() {
  t=$1
  shift
  "$@" &
  p=$!
  ( sleep "$t"; kill "$p" 2>/dev/null ) &
  w=$!
  wait "$p"
  r=$?
  kill "$w" 2>/dev/null
  return $r
}

find_bin() {
  for d in /ebrmain/bin /ebrmain/cramfs/bin; do
    if [ -x "$d/$1" ]; then
      echo "$d/$1"
      return
    fi
  done
  command -v "$1" 2>/dev/null
}

get_ip() {
  a=$(ifconfig 2>/dev/null | sed -n 's/.*inet addr:\([0-9.]*\).*/\1/p' | grep -v '^127\.' | head -n 1)
  if [ -z "$a" ]; then
    a=$(ip -4 addr 2>/dev/null | sed -n 's/.*inet \([0-9.]*\)\/.*/\1/p' | grep -v '^127\.' | head -n 1)
  fi
  echo "$a"
}

DIALOG=$(find_bin dialog)
NETAGENT=$(find_bin netagent)

sec "START"
date
echo "script: $0  args: $*"
echo "DIALOG=$DIALOG"
echo "NETAGENT=$NETAGENT"
uname -a
cat /proc/version
id
pwd

sec "CPU / MEM"
cat /proc/cpuinfo
head -n 6 /proc/meminfo

sec "DISK"
df
mount

sec "ENV"
env

sec "PS"
ps w 2>/dev/null || ps

sec "TOOLS"
for t in sh ash bash busybox curl wget nc netcat httpd python python3 lua luajit openssl sqlite3 iv2sh dialog netagent ifconfig ip iptables ping timeout killall pkill sha256sum md5sum unzip tar dd; do
  echo "$t -> $(command -v $t 2>/dev/null)"
done

sec "BUSYBOX APPLETS"
busybox --list 2>&1 | tr '\n' ' '
echo

sec "LS /"
ls -la /
ls -la /ebrmain
ls -la /mnt

sec "LS /ebrmain/bin"
ls -la /ebrmain/bin

sec "LS /ebrmain/cramfs/bin"
ls -la /ebrmain/cramfs/bin

sec "LS system bins"
ls /bin /sbin /usr/bin /usr/sbin

sec "LS libs"
ls /ebrmain/lib
ls /ebrmain/cramfs/lib
ls /lib
ls /usr/lib

sec "LS share / certs"
ls /ebrmain/share
ls /ebrmain/cramfs/share
ls -d /etc/ssl /etc/ssl/certs /ebrmain/share/ca-certificates /ebrmain/cramfs/etc 2>&1
ls /etc/ssl/certs 2>/dev/null | head -n 5

sec "APPLICATIONS"
ls -la /mnt/ext1/applications
ls -la /ebrmain/cramfs/applications 2>/dev/null
ls -la /ebrmain/applications 2>/dev/null

sec "BOOK WRITE TEST"
# Как в будущем приложении: пишем во временный .part, потом переименовываем.
if [ -f "$D/test.bin" ]; then
  cp "$D/test.bin" "$BOOKS/pbsync_test.epub.part"
  echo "cp rc=$?"
  mv "$BOOKS/pbsync_test.epub.part" "$BOOKS/pbsync_test.epub"
  echo "mv rc=$?"
  sync
  ls -la "$BOOKS"
else
  echo "нет $D/test.bin"
fi

sec "NET BEFORE"
ifconfig 2>&1
if [ -n "$NETAGENT" ]; then
  run_to 10 "$NETAGENT" status
  echo "netagent status rc=$?"
fi

sec "NET CONNECT"
if [ -n "$NETAGENT" ]; then
  run_to 60 "$NETAGENT" connect
  echo "netagent connect rc=$?"
  run_to 10 "$NETAGENT" status
  echo "netagent status rc=$?"
fi
i=0
IP=$(get_ip)
while [ -z "$IP" ] && [ $i -lt 10 ]; do
  sleep 2
  i=$((i + 1))
  IP=$(get_ip)
done
echo "IP=$IP"
ifconfig 2>&1
route -n 2>&1
date

sec "HTTPS"
if command -v curl >/dev/null 2>&1; then
  curl --version
  for u in https://example.com https://vercel.com; do
    echo "--- curl $u"
    run_to 30 curl -sS -m 25 -o /dev/null -D - "$u"
    echo "curl rc=$?"
  done
fi
if command -v wget >/dev/null 2>&1; then
  echo "--- wget https://example.com"
  run_to 30 wget -O /dev/null https://example.com
  echo "wget rc=$?"
  echo "--- wget http://example.com"
  run_to 30 wget -O /dev/null http://example.com
  echo "wget rc=$?"
fi

sec "INBOUND TEST"
# Проверка главной идеи: может ли телефон открыть страницу, которую отдаёт читалка.
rm -f "$D/stop"
if [ -n "$IP" ] && [ -n "$DIALOG" ] && command -v nc >/dev/null 2>&1; then
  (
    while [ ! -f "$D/stop" ]; do
      printf 'HTTP/1.0 200 OK\r\nContent-Type: text/plain\r\nConnection: close\r\n\r\nPBSYNC OK\r\n' | nc -l -p 8080
      echo "[nc rc=$? $(date)]"
      sleep 1
    done
  ) &
  LP=$!
  "$DIALOG" 1 "" "Проверка связи. Телефон должен быть в той же сети Wi-Fi, что и читалка. Откройте на iPhone в Safari адрес:  http://$IP:8080  Должна появиться надпись PBSYNC OK. После этого нажмите OK здесь." "OK"
  echo "dialog rc=$?"
  touch "$D/stop"
  nc 127.0.0.1 8080 </dev/null >/dev/null 2>&1
  kill "$LP" 2>/dev/null
  rm -f "$D/stop"
else
  echo "пропущено: IP='$IP' DIALOG='$DIALOG' nc='$(command -v nc 2>/dev/null)'"
fi

sec "NET DISCONNECT"
if [ -n "$NETAGENT" ]; then
  run_to 20 "$NETAGENT" disconnect
  echo "netagent disconnect rc=$?"
fi
ifconfig 2>&1

sec "END"
date
sync

if [ -n "$DIALOG" ]; then
  "$DIALOG" 1 "" "Разведка завершена. 1) Откройте Библиотеку и посмотрите, появилась ли книга PBSYNC TEST. 2) Потом подключите читалку к компьютеру кабелем (Связь с ПК)." "OK"
fi
sync
