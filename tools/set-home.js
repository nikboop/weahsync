// Ставит Weahsync на главный экран читалки PocketBook вместо другого приложения.
// Правит system/config/desktop/apps.json на подключённой читалке; исходный файл
// сохраняется рядом с приложением как apps.json.before-weahsync.
//
// Запуск: node tools/set-home.js E: PB_Browser
const fs = require('fs');
const path = require('path');

const [drive, replaceId] = process.argv.slice(2);
if (!drive || !replaceId) {
  console.error('usage: node set-home.js <буква диска читалки, например E:> <что заменить, например PB_Browser>');
  process.exit(2);
}
const appsPath = path.join(drive + path.sep, 'system', 'config', 'desktop', 'apps.json');
const backupPath = path.join(drive + path.sep, 'applications', 'weahsync', 'apps.json.before-weahsync');

const KEY = 'U_Weahsync';
const text = fs.readFileSync(appsPath, 'utf8');
const data = JSON.parse(text);
const ids = data.applications.map((a) => a.id);
if (ids.includes(KEY)) {
  console.log('Weahsync уже на главном экране:', ids.join(', '));
  process.exit(0);
}
if (!ids.includes(replaceId)) {
  console.error(`на главном экране нет ${replaceId}; там: ${ids.join(', ')}`);
  process.exit(1);
}

// Меняем только идентификатор, остальной текст файла остаётся как был.
const out = text.replace(new RegExp(`("id"\\s*:\\s*")${replaceId}(")`), `$1${KEY}$2`);
JSON.parse(out);
if (!fs.existsSync(backupPath)) fs.writeFileSync(backupPath, text);
fs.writeFileSync(appsPath, out);
console.log('главный экран:', JSON.parse(out).applications.map((a) => a.id).join(', '));
console.log('исходный файл сохранён как', backupPath);
