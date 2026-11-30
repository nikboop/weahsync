package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleView = `{
    "version": "6",
    "applications": {
        "_comment": ["x"]
    },
    "view": {
        "groups": [
            { "title": "@General", "sort": "title", "apps": [
                    "PB_Library",
                    "PB_Settings"
                ] },
            { "title": "@Games", "apps": ["PB_Chess"] }
        ]
    }
}
`

func TestEnsureMenuEntry(t *testing.T) {
	dir := t.TempDir()
	view := filepath.Join(dir, "view.json")
	os.WriteFile(view, []byte(sampleView), 0o644)

	if err := ensureMenuEntry(view, dir); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(view)
	var parsed struct {
		Applications map[string]json.RawMessage `json:"applications"`
		View         struct {
			Groups []struct {
				Apps []string `json:"apps"`
			} `json:"groups"`
		} `json:"view"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("результат не JSON: %v", err)
	}
	if _, ok := parsed.Applications[menuKey]; !ok {
		t.Error("запись приложения не добавлена")
	}
	if apps := parsed.View.Groups[0].Apps; apps[len(apps)-1] != menuKey {
		t.Errorf("в первой группе: %v", apps)
	}
	if !strings.Contains(string(raw), launcherPath) {
		t.Error("нет полного пути к приложению")
	}
	if backup, _ := os.ReadFile(filepath.Join(dir, "view.json.before-weahsync")); string(backup) != sampleView {
		t.Error("исходный файл не сохранён")
	}

	// Повторный запуск ничего не меняет.
	if err := ensureMenuEntry(view, dir); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(view)
	if string(again) != string(raw) {
		t.Error("повторный запуск изменил файл")
	}

	// Старая запись с относительным путём исправляется.
	old := strings.Replace(string(raw), launcherPath, "applications/Weahsync.app", 1)
	os.WriteFile(view, []byte(old), 0o644)
	if err := ensureMenuEntry(view, dir); err != nil {
		t.Fatal(err)
	}
	fixed, _ := os.ReadFile(view)
	if string(fixed) != string(raw) {
		t.Error("относительный путь не исправлен")
	}
}

func TestShelfSQL(t *testing.T) {
	sql := shelfSQL("/mnt/ext1/Downloads", []string{"O'Brien.epub", "книга.fb2"}, "uuid-1")
	for _, want := range []string{
		"VALUES('Weahsync', 0,",
		"fo.name = '/mnt/ext1/Downloads'",
		"f.filename IN ('O''Brien.epub', 'книга.fb2')",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("в запросе нет %q:\n%s", want, sql)
		}
	}
	if all := shelfSQL("/mnt/ext1/Downloads", nil, "u"); strings.Contains(all, "filename IN") {
		t.Error("запрос «все книги папки» не должен фильтровать по именам")
	}
}

func TestSetHomeSlot(t *testing.T) {
	dir := t.TempDir()
	apps := filepath.Join(dir, "apps.json")
	orig := `{"applications":[{"id":"PB_Library"},{"id":"PB_Notes"},{"id":"PB_Bookstore"},{"id":"PB_Browser"},{"id":"SYS_Apps"}],"partner":"bookland","version":1}`
	os.WriteFile(apps, []byte(orig), 0o644)

	if err := setHomeSlot(apps, dir, "PB_Browser"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(apps)
	want := strings.Replace(orig, "PB_Browser", menuKey, 1)
	if string(got) != want {
		t.Errorf("получилось %s", got)
	}
	if err := setHomeSlot(apps, dir, "PB_Notes"); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(apps); string(again) != want {
		t.Error("повторный вызов изменил файл")
	}
	if err := restoreHomeSlot(apps, dir); err != nil {
		t.Fatal(err)
	}
	if back, _ := os.ReadFile(apps); string(back) != orig {
		t.Error("главный экран не восстановлен")
	}
	if err := setHomeSlot(apps, dir, "PB_Missing"); err == nil {
		t.Error("нет ошибки для отсутствующего приложения")
	}
}
