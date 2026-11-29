#!/bin/sh
# Временная диагностика: достаёт из темы читалки штатные значки меню,
# чтобы на ПК точно узнать их размер и сделать значок Weahsync таким же.
D=/mnt/ext1/applications/weahsync
mkdir -p "$D/theme"
for n in desktop_app_calc.bmp desktop_app_calc_f.bmp desktop_app_library.bmp desktop_app_settings.bmp note.bmp bookstore.bmp; do
  /ebrmain/bin/iv2sh GetResource "$n" "$D/theme/$n.bin"
  echo "GetResource $n rc=$?"
done
ls -la "$D/theme"
ps w | grep -v ' \[.*\]$'
sync
