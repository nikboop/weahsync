package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Самоустановка: при каждом запуске программа проверяет, что её значок и запись
// в меню приложений читалки на месте и актуальны. Поэтому новый значок приходит
// вместе с обновлением программы, а при первой установке достаточно скопировать
// файлы в папку applications.

//go:embed static/weahsync.bmp
var readerIcon []byte

// Экран «Приём книг открыт»: программа для читалки и картинки на двух языках.
//
//go:embed static/wscreen.bin
var screenBin []byte

//go:embed static/screen-ru.png
var screenRU []byte

//go:embed static/screen-en.png
var screenEN []byte

const (
	desktopDir   = "/mnt/ext1/system/config/desktop"
	menuKey      = "U_Weahsync"
	launcherPath = "/mnt/ext1/applications/Weahsync.app"
)

func selfInstall(appDir string) {
	for _, name := range []string{"weahsync.bmp", "weahsync_f.bmp"} {
		if err := writeIfChanged(filepath.Join(appDir, name), readerIcon); err != nil {
			log.Printf("install: icon %s: %v", name, err)
		}
	}
	for name, data := range map[string][]byte{"wscreen.bin": screenBin, "screen-ru.png": screenRU, "screen-en.png": screenEN} {
		if err := writeIfChanged(filepath.Join(appDir, name), data); err != nil {
			log.Printf("install: %s: %v", name, err)
		}
	}
	if err := ensureMenuEntry(filepath.Join(desktopDir, "view.json"), appDir); err != nil {
		log.Printf("install: menu: %v", err)
	}
}

// keepLog сохраняет журнал завершающегося запуска под именем weahsync.last.log.
func keepLog(appDir string) {
	data, err := os.ReadFile(filepath.Join(appDir, "weahsync.log"))
	if err != nil {
		return
	}
	os.WriteFile(filepath.Join(appDir, "weahsync.last.log"), data, 0o644)
}

func writeIfChanged(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	log.Printf("install: writing %s", path)
	return os.WriteFile(path, data, 0o644)
}

// backupOnce сохраняет исходный системный файл рядом с приложением (один раз).
func backupOnce(appDir, name string, data []byte) {
	path := filepath.Join(appDir, name)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		os.WriteFile(path, data, 0o644)
	}
}

var settingsTail = regexp.MustCompile(`"PB_Settings"(\s*\])`)

// ensureMenuEntry добавляет Weahsync в меню приложений (view.json) с названием и значком.
// Файл правится как текст, чтобы не менять остальное содержимое и его порядок.
func ensureMenuEntry(viewPath, appDir string) error {
	raw, err := os.ReadFile(viewPath)
	if err != nil {
		return err
	}
	text := string(raw)
	out := text
	if strings.Contains(text, `"`+menuKey+`"`) {
		// Запись уже есть. С относительным путём приложение из меню не запускается.
		out = strings.Replace(text, `"path": "applications/Weahsync.app"`, `"path": "`+launcherPath+`"`, 1)
	} else {
		if !json.Valid(raw) {
			return errors.New("view.json повреждён, не трогаю")
		}
		nl := "\n"
		if strings.Contains(text, "\r\n") {
			nl = "\r\n"
		}
		entry := strings.Join([]string{
			`        "` + menuKey + `": {`,
			`            "path": "` + launcherPath + `",`,
			`            "title": "Weahsync",`,
			`            "icon": { "path": "applications/weahsync/weahsync.bmp" },`,
			`            "focused_icon": { "path": "applications/weahsync/weahsync_f.bmp" }`,
			`        },`,
		}, nl)
		appsAt := strings.Index(text, `"applications"`)
		if appsAt < 0 {
			return errors.New("в view.json нет раздела applications")
		}
		brace := strings.Index(text[appsAt:], "{")
		if brace < 0 {
			return errors.New("в view.json нет раздела applications")
		}
		at := appsAt + brace + 1
		out = text[:at] + nl + entry + text[at:]
		if !settingsTail.MatchString(out) {
			return errors.New("в view.json не нашёл основную группу приложений")
		}
		out = settingsTail.ReplaceAllString(out, `"PB_Settings",`+nl+`                    "`+menuKey+`"$1`)
	}
	if out == text {
		return nil
	}
	if !json.Valid([]byte(out)) {
		return errors.New("после правки view.json получился неверным, не записываю")
	}
	backupOnce(appDir, "view.json.before-weahsync", raw)
	log.Print("install: updating view.json")
	return os.WriteFile(viewPath, []byte(out), 0o644)
}

// setHomeSlot ставит Weahsync на главный экран читалки вместо приложения replaceID
// (например PB_Browser). Исходный apps.json сохраняется рядом с приложением.
func setHomeSlot(appsPath, appDir, replaceID string) error {
	raw, err := os.ReadFile(appsPath)
	if err != nil {
		return err
	}
	text := string(raw)
	if strings.Contains(text, `"`+menuKey+`"`) {
		return nil
	}
	re := regexp.MustCompile(`("id"\s*:\s*")` + regexp.QuoteMeta(replaceID) + `(")`)
	if !re.MatchString(text) {
		return errors.New("на главном экране нет " + replaceID)
	}
	out := re.ReplaceAllString(text, "${1}"+menuKey+"${2}")
	if !json.Valid([]byte(out)) {
		return errors.New("после правки apps.json получился неверным, не записываю")
	}
	backupOnce(appDir, "apps.json.before-weahsync", raw)
	log.Printf("install: home screen: %s -> %s", replaceID, menuKey)
	return os.WriteFile(appsPath, []byte(out), 0o644)
}

// restoreHomeSlot возвращает главный экран, каким он был до setHomeSlot.
func restoreHomeSlot(appsPath, appDir string) error {
	raw, err := os.ReadFile(filepath.Join(appDir, "apps.json.before-weahsync"))
	if err != nil {
		return err
	}
	return os.WriteFile(appsPath, raw, 0o644)
}
