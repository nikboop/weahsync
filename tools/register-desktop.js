// Добавляет Weahsync в меню приложений читалки PocketBook (название и иконка).
// Правит system/config/desktop/view.json на подключённой читалке; исходный файл
// сохраняется рядом с приложением как view.json.before-weahsync.
//
// Запуск: node tools/register-desktop.js E:
const fs = require('fs');
const path = require('path');

const drive = process.argv[2];
if (!drive) {
  console.error('usage: node register-desktop.js <буква диска читалки, например E:>');
  process.exit(2);
}
const viewPath = path.join(drive + path.sep, 'system', 'config', 'desktop', 'view.json');
const backupPath = path.join(drive + path.sep, 'applications', 'weahsync', 'view.json.before-weahsync');

const KEY = 'U_Weahsync';
let text = fs.readFileSync(viewPath, 'utf8');
if (text.includes(`"${KEY}"`)) {
  // Запись уже есть: приводим путь к полному (с относительным путём приложение на прошивке 6.9 не запустилось).
  const fixed = text.replace('"path": "applications/Weahsync.app"', '"path": "/mnt/ext1/applications/Weahsync.app"');
  if (fixed !== text) {
    JSON.parse(fixed);
    fs.writeFileSync(viewPath, fixed);
    console.log('путь к приложению исправлен на полный');
  } else {
    console.log('уже зарегистрировано, ничего не меняю');
  }
  process.exit(0);
}
JSON.parse(text); // если файл уже повреждён, не трогаем его

const nl = text.includes('\r\n') ? '\r\n' : '\n';
const entry = [
  `        "${KEY}": {`,
  `            "path": "/mnt/ext1/applications/Weahsync.app",`,
  `            "title": "Weahsync",`,
  `            "icon": { "path": "applications/weahsync/weahsync.bmp" },`,
  `            "focused_icon": { "path": "applications/weahsync/weahsync_f.bmp" }`,
  `        },`,
].join(nl);

const appsAt = text.indexOf('"applications"');
const braceAt = text.indexOf('{', appsAt);
if (appsAt < 0 || braceAt < 0) throw new Error('не нашёл раздел "applications"');
let out = text.slice(0, braceAt + 1) + nl + entry + text.slice(braceAt + 1);

// Добавляем в первую группу (основные приложения), сразу после «Настроек».
const anchor = /"PB_Settings"(\s*\])/;
if (!anchor.test(out)) throw new Error('не нашёл конец списка основной группы');
out = out.replace(anchor, `"PB_Settings",${nl}                    "${KEY}"$1`);

const parsed = JSON.parse(out); // проверка, что получился правильный JSON
if (!parsed.applications[KEY] || !parsed.view.groups.some((g) => (g.apps || []).includes(KEY))) {
  throw new Error('проверка результата не прошла');
}

if (!fs.existsSync(backupPath)) fs.writeFileSync(backupPath, text);
fs.writeFileSync(viewPath, out);
console.log('готово: Weahsync добавлен в', viewPath);
console.log('исходный файл сохранён как', backupPath);
