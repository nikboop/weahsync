package main

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

// Отладочные запросы для разработки по Wi-Fi. Включаются, только если в папке
// приложения лежит файл «debug»; в обычной установке их нет.
//
//	/api/debug/log            — журнал текущего запуска
//	/api/debug/theme?name=X   — штатная картинка из темы читалки (чтобы подогнать свои значки)
//	/api/debug/db             — устройство таблиц коллекций в базе библиотеки (без содержимого книг)

var themeNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

func (s *server) debugRoutes(mux *http.ServeMux) {
	if _, err := os.Stat(filepath.Join(s.appDir, "debug")); err != nil {
		return
	}
	mux.HandleFunc("/api/debug/log", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		for _, name := range []string{"weahsync.last.log", "launcher.log", "weahsync.log"} {
			data, _ := os.ReadFile(filepath.Join(s.appDir, name))
			io.WriteString(w, "===== "+name+"\n")
			w.Write(data)
			io.WriteString(w, "\n")
		}
	})
	mux.HandleFunc("/api/debug/theme", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		if !themeNameRe.MatchString(name) {
			http.Error(w, "bad name", http.StatusBadRequest)
			return
		}
		out := filepath.Join(s.appDir, "theme-"+name)
		defer os.Remove(out)
		cmd := exec.Command("/ebrmain/bin/iv2sh", "GetResource", name, out)
		msg, err := runWithTimeout(cmd, 15*time.Second)
		data, rerr := os.ReadFile(out)
		if rerr != nil {
			http.Error(w, "нет ресурса: "+string(msg)+" "+errString(err), http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(data)
	})
	// /api/debug/home?replace=PB_Browser — поставить Weahsync на главный экран читалки
	// вместо указанного приложения; /api/debug/home?restore=1 — вернуть как было.
	mux.HandleFunc("/api/debug/home", func(w http.ResponseWriter, r *http.Request) {
		appsPath := filepath.Join(desktopDir, "apps.json")
		var err error
		if r.URL.Query().Get("restore") != "" {
			err = restoreHomeSlot(appsPath, s.appDir)
		} else if id := r.URL.Query().Get("replace"); themeNameRe.MatchString(id) {
			err = setHomeSlot(appsPath, s.appDir, id)
		} else {
			http.Error(w, "replace=<id> или restore=1", http.StatusBadRequest)
			return
		}
		data, _ := os.ReadFile(appsPath)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, errString(err)+"\n")
		w.Write(data)
	})
	mux.HandleFunc("/api/debug/db", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		cmd := exec.Command("/ebrmain/bin/sqlite3", "/mnt/ext1/system/explorer-3/explorer-3.db",
			".schema bookshelfs", ".schema bookshelfs_books", ".schema books_impl", ".schema files",
			"select 'sqlite', sqlite_version();",
			"select 'object', type, name from sqlite_master where tbl_name like 'bookshelf%' or sql like '%bookshelf%';",
			"select 'bookshelfs', count(*) from bookshelfs;",
			"select * from bookshelfs limit 10;",
			"select 'bookshelfs_books', count(*) from bookshelfs_books;",
			"select * from bookshelfs_books limit 10;",
			"select 'folders', id, name from folders;")
		msg, err := runWithTimeout(cmd, 15*time.Second)
		w.Write(msg)
		io.WriteString(w, "\n"+errString(err))
	})
}

func runWithTimeout(cmd *exec.Cmd, d time.Duration) ([]byte, error) {
	type result struct {
		out []byte
		err error
	}
	ch := make(chan result, 1)
	go func() {
		out, err := cmd.CombinedOutput()
		ch <- result{out, err}
	}()
	select {
	case r := <-ch:
		return r.out, r.err
	case <-time.After(d):
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		return nil, os.ErrDeadlineExceeded
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
