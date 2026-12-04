package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed page.html
var pageHTML []byte

//go:embed static/icon-180.png static/icon-192.png static/icon-512.png
var staticFS embed.FS

const manifestJSON = `{
  "name": "Weahsync",
  "short_name": "Weahsync",
  "start_url": "/",
  "display": "standalone",
  "background_color": "#000000",
  "theme_color": "#000000",
  "icons": [
    {"src": "/icon-192.png", "sizes": "192x192", "type": "image/png"},
    {"src": "/icon-512.png", "sizes": "512x512", "type": "image/png"}
  ]
}`

// Сколько места оставляем на читалке нетронутым.
const reserveBytes = 50 << 20

// Сколько последних книг показываем на телефоне.
const recentLimit = 200

// Через сколько после последнего файла из «Поделиться» приём закрывается сам.
const shareFinishDelay = 4 * time.Second

type received struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Status string `json:"status"` // saved | duplicate
}

type bookFile struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime"`
}

// apiError — ошибка с кодом для телефона (по коду страница показывает текст на своём языке).
type apiError struct {
	status int
	code   string
	msg    string
}

func (e *apiError) Error() string { return e.msg }

type server struct {
	booksDir string
	appDir   string
	finish   chan string

	mu           sync.Mutex
	items        []received
	deleted      int
	active       int
	lastActivity time.Time
	updated      string
	shareTimer   *time.Timer
}

func newServer(booksDir, appDir string) *server {
	return &server{
		booksDir:     booksDir,
		appDir:       appDir,
		finish:       make(chan string, 1),
		lastActivity: time.Now(),
	}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handlePage)
	mux.HandleFunc("/api/info", s.handleInfo)
	mux.HandleFunc("/api/done", s.handleDone)
	mux.HandleFunc("/api/delete", s.handleDelete)
	mux.HandleFunc("/upload", s.handleUpload)
	mux.HandleFunc("/share", s.handleShare)
	mux.HandleFunc("/push", s.handlePush)
	mux.HandleFunc("/manifest.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		io.WriteString(w, manifestJSON)
	})
	for path, file := range map[string]string{
		"/icon-180.png":                     "static/icon-180.png",
		"/icon-192.png":                     "static/icon-192.png",
		"/icon-512.png":                     "static/icon-512.png",
		"/apple-touch-icon.png":             "static/icon-180.png",
		"/apple-touch-icon-precomposed.png": "static/icon-180.png",
		"/favicon.ico":                      "static/icon-180.png",
	} {
		data, err := staticFS.ReadFile(file)
		if err != nil {
			panic(err)
		}
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "max-age=3600")
			w.Write(data)
		})
	}
	s.debugRoutes(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.touch()
		mux.ServeHTTP(w, r)
	})
}

func (s *server) touch() {
	s.mu.Lock()
	s.lastActivity = time.Now()
	s.mu.Unlock()
}

// requestFinish просит завершить приём книг (с телефона, по простою и т. п.).
func (s *server) requestFinish(reason string) {
	select {
	case s.finish <- reason:
	default:
	}
}

// watchIdle завершает приём, если с телефона давно никто не обращался.
func (s *server) watchIdle(limit time.Duration) {
	for range time.Tick(5 * time.Second) {
		s.mu.Lock()
		idle := s.active == 0 && time.Since(s.lastActivity) > limit
		s.mu.Unlock()
		if idle {
			s.requestFinish("idle")
			return
		}
	}
}

// waitSession показывает экран приёма (его открывает show) и ждёт конца: кнопка на читалке,
// кнопка «Готово» на телефоне или простой. Пока идёт загрузка, приём не закрывается.
func (s *server) waitSession(show func() *dialogProc) (reason string) {
	for {
		d := show()
		select {
		case <-d.done:
			reason = "reader"
		case reason = <-s.finish:
			d.close()
		}
		// Пока идёт загрузка, приём не закрываем: показываем экран снова.
		if s.activeCount() == 0 {
			return reason
		}
	}
}

func (s *server) begin() {
	s.mu.Lock()
	s.active++
	s.mu.Unlock()
}

func (s *server) end() {
	s.mu.Lock()
	s.active--
	s.lastActivity = time.Now()
	s.mu.Unlock()
}

func (s *server) activeCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

func (s *server) savedNames() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var names []string
	for _, it := range s.items {
		if it.Status == "saved" {
			names = append(names, it.Name)
		}
	}
	return names
}

func (s *server) deletedCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deleted
}

func (s *server) updatedVersion() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updated
}

func (s *server) setUpdated(ver string) {
	s.mu.Lock()
	s.updated = ver
	s.mu.Unlock()
}

func (s *server) handlePage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(pageHTML)
}

func (s *server) handleInfo(w http.ResponseWriter, r *http.Request) {
	free, _ := freeSpace(s.booksDir)
	s.mu.Lock()
	items := append([]received{}, s.items...)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"app":     "weahsync",
		"version": version,
		"free":    free,
		"exts":    allowedExts,
		"items":   items,
		"books":   s.recentBooks(),
	})
}

func (s *server) handleDone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, &apiError{http.StatusMethodNotAllowed, "request", "неверный запрос"})
		return
	}
	if s.activeCount() > 0 {
		writeErr(w, &apiError{http.StatusConflict, "busy", "загрузка ещё идёт"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	s.requestFinish("phone")
}

// handleDelete удаляет книгу из папки книг читалки. Имя должно быть именем файла
// книги без пути: удалить что-либо за пределами папки книг этим запросом нельзя.
func (s *server) handleDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		writeErr(w, &apiError{http.StatusMethodNotAllowed, "request", "неверный запрос"})
		return
	}
	name := r.URL.Query().Get("name")
	if !isPlainBookName(name) {
		writeErr(w, &apiError{http.StatusBadRequest, "format", "так удалить нельзя"})
		return
	}
	err := os.Remove(filepath.Join(s.booksDir, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("delete %q: %v", name, err)
		writeErr(w, &apiError{http.StatusInternalServerError, "write", "не удалось удалить"})
		return
	}
	if err == nil {
		log.Printf("delete %q: ok", name)
		s.mu.Lock()
		s.deleted++
		s.mu.Unlock()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// recentBooks возвращает последние книги в папке читалки, новые сверху.
func (s *server) recentBooks() []bookFile {
	entries, err := os.ReadDir(s.booksDir)
	if err != nil {
		return nil
	}
	books := []bookFile{}
	for _, e := range entries {
		if e.IsDir() || !isPlainBookName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		books = append(books, bookFile{Name: e.Name(), Size: info.Size(), ModTime: info.ModTime().Unix()})
	}
	sort.Slice(books, func(i, j int) bool { return books[i].ModTime > books[j].ModTime })
	if len(books) > recentLimit {
		books = books[:recentLimit]
	}
	return books
}

// handleUpload принимает один файл со страницы: тело запроса — сам файл, имя — в адресе.
func (s *server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		writeErr(w, &apiError{http.StatusMethodNotAllowed, "request", "неверный запрос"})
		return
	}
	s.begin()
	defer s.end()

	rawName := r.URL.Query().Get("name")
	if strings.HasSuffix(strings.ToLower(rawName), ".wup") {
		ver, aerr := s.receiveUpdate(r.Body)
		if aerr != nil {
			writeErr(w, aerr)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "update", "name": "Weahsync " + ver})
		return
	}
	item, aerr := s.saveBook(rawName, r.Body, r.ContentLength)
	if aerr != nil {
		writeErr(w, aerr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": item.Status, "name": item.Name})
}

// handleShare принимает файлы из меню «Поделиться» на iPhone (быстрая команда шлёт
// их формой multipart). Отвечает коротким текстом и сам закрывает приём, когда
// файлы перестают приходить: страницу на телефоне открывать не нужно.
func (s *server) handleShare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	mr, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "нужен файл", http.StatusBadRequest)
		return
	}
	s.begin()
	defer s.end()

	var lines []string
	failed := false
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			lines = append(lines, "✕ загрузка оборвалась")
			failed = true
			break
		}
		if part.FileName() == "" {
			continue
		}
		item, aerr := s.saveBook(part.FileName(), part, -1)
		switch {
		case aerr != nil:
			lines = append(lines, "✕ "+part.FileName()+": "+aerr.msg)
			failed = true
		case item.Status == "duplicate":
			lines = append(lines, "= "+item.Name)
		default:
			lines = append(lines, "✓ "+item.Name)
		}
	}
	if len(lines) == 0 {
		http.Error(w, "нужен файл", http.StatusBadRequest)
		return
	}
	s.finishSoon("share")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if failed {
		w.WriteHeader(http.StatusBadRequest)
	}
	io.WriteString(w, strings.Join(lines, "\n"))
}

var batchRe = regexp.MustCompile(`^[A-Za-z0-9]{1,40}$`)

// handlePush принимает книги из буфера приложения на телефоне.
//
// Приложение с буфером живёт на отдельном сайте (https) и открывается без читалки.
// Обращаться к читалке запросами из своего кода браузер ему не даёт, поэтому оно
// отправляет обычную форму с файлами: браузер переходит сюда, читалка сохраняет
// книги и возвращает его обратно по адресу из поля return, дописав итог после «#».
// Поле finish=1 просит закрыть приём, когда файлы перестанут приходить.
func (s *server) handlePush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	mr, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "нужна форма с файлами", http.StatusBadRequest)
		return
	}
	s.begin()
	defer s.end()

	fields := map[string]string{}
	saved, dup, failed := 0, 0, 0
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			failed++
			break
		}
		if part.FileName() == "" {
			value, _ := io.ReadAll(io.LimitReader(part, 2048))
			fields[part.FormName()] = string(value)
			continue
		}
		item, aerr := s.saveBook(part.FileName(), part, -1)
		switch {
		case aerr != nil:
			failed++
		case item.Status == "duplicate":
			dup++
		default:
			saved++
		}
	}
	log.Printf("push: saved %d, duplicate %d, failed %d", saved, dup, failed)
	if fields["finish"] == "1" && failed == 0 {
		s.finishSoon("push")
	}

	// Возвращаем браузер только на https-адрес и только с итогом в части после «#».
	back, err := url.Parse(fields["return"])
	if err != nil || back.Scheme != "https" || back.Host == "" || !batchRe.MatchString(fields["batch"]) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "saved %d, duplicate %d, failed %d\n", saved, dup, failed)
		return
	}
	back.Fragment = fmt.Sprintf("delivered=%s&saved=%d&dup=%d&failed=%d", fields["batch"], saved, dup, failed)
	http.Redirect(w, r, back.String(), http.StatusSeeOther)
}

// finishSoon закрывает приём через несколько секунд после последнего вызова.
func (s *server) finishSoon(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shareTimer != nil {
		s.shareTimer.Stop()
	}
	s.shareTimer = time.AfterFunc(shareFinishDelay, func() { s.requestFinish(reason) })
}

// saveBook сохраняет книгу из потока в папку книг. expected — ожидаемый размер или -1.
func (s *server) saveBook(rawName string, body io.Reader, expected int64) (received, *apiError) {
	name, err := cleanName(rawName)
	if err != nil {
		return received{}, &apiError{http.StatusBadRequest, "format", err.Error()}
	}
	if expected > 0 {
		if free, err := freeSpace(s.booksDir); err == nil && uint64(expected)+reserveBytes > free {
			return received{}, &apiError{http.StatusInsufficientStorage, "space", "на читалке не хватает места"}
		}
	}

	// Пишем во временный файл рядом с книгами: библиотека не увидит недокачанную книгу.
	tmp, err := os.CreateTemp(s.booksDir, ".weahsync-*.part")
	if err != nil {
		log.Printf("upload %q: create temp: %v", name, err)
		return received{}, &apiError{http.StatusInternalServerError, "write", "не удалось создать файл на читалке"}
	}
	tmpPath := tmp.Name()
	keep := false
	defer func() {
		if !keep {
			os.Remove(tmpPath)
		}
	}()

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), body)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		log.Printf("upload %q: write after %d bytes: %v", name, n, err)
		return received{}, &apiError{http.StatusInternalServerError, "partial", "загрузка оборвалась"}
	}
	if n == 0 || (expected >= 0 && n != expected) {
		log.Printf("upload %q: got %d bytes, expected %d", name, n, expected)
		return received{}, &apiError{http.StatusBadRequest, "partial", "файл пришёл не целиком"}
	}
	sum := hex.EncodeToString(h.Sum(nil))

	final, dup, err := s.place(tmpPath, name, n, sum)
	if err != nil {
		log.Printf("upload %q: place: %v", name, err)
		return received{}, &apiError{http.StatusInternalServerError, "write", "не удалось сохранить файл на читалке"}
	}
	item := received{Name: filepath.Base(final), Size: n, Status: "saved"}
	if dup {
		item.Status = "duplicate"
	} else {
		keep = true
	}
	log.Printf("upload %q: %s, %d bytes, sha256 %s", item.Name, item.Status, n, sum)

	s.mu.Lock()
	s.items = append(s.items, item)
	s.mu.Unlock()
	return item, nil
}

// receiveUpdate принимает подписанный файл обновления приложения.
func (s *server) receiveUpdate(body io.Reader) (string, *apiError) {
	pkg, err := io.ReadAll(io.LimitReader(body, maxWupSize+1))
	if err != nil {
		return "", &apiError{http.StatusBadRequest, "partial", "загрузка оборвалась"}
	}
	if len(pkg) > maxWupSize {
		return "", &apiError{http.StatusRequestEntityTooLarge, "update", "файл обновления слишком большой"}
	}
	ver, payload, err := parseUpdate(pkg, updatePublicKey)
	if err != nil {
		log.Printf("update: rejected: %v", err)
		return "", &apiError{http.StatusBadRequest, "update", err.Error()}
	}
	if err := stageUpdate(s.appDir, payload); err != nil {
		log.Printf("update: stage: %v", err)
		return "", &apiError{http.StatusInternalServerError, "update", "не удалось сохранить обновление"}
	}
	log.Printf("update: staged version %s (%d bytes)", ver, len(payload))
	s.setUpdated(ver)
	return ver, nil
}

// place переименовывает временный файл в итоговый. Если файл с таким именем и тем же
// содержимым уже есть, сообщает о дубле; если содержимое другое, подбирает имя «имя (2).epub».
func (s *server) place(tmpPath, name string, size int64, sum string) (final string, dup bool, err error) {
	base, ext, _ := splitExt(name)
	final = filepath.Join(s.booksDir, name)
	for i := 2; ; i++ {
		st, statErr := os.Stat(final)
		if errors.Is(statErr, os.ErrNotExist) {
			break
		}
		if statErr != nil {
			return "", false, statErr
		}
		if st.Size() == size {
			if other, hashErr := fileSHA256(final); hashErr == nil && other == sum {
				return final, true, nil
			}
		}
		if i > 99 {
			return "", false, fmt.Errorf("слишком много файлов с именем %q", name)
		}
		final = filepath.Join(s.booksDir, fmt.Sprintf("%s (%d)%s", base, i, ext))
	}
	if err := os.Rename(tmpPath, final); err != nil {
		return "", false, err
	}
	return final, false, nil
}

// cleanStale удаляет временные файлы, оставшиеся от оборванных загрузок.
func (s *server) cleanStale() {
	for _, pattern := range []string{".weahsync-*.part", ".pbsync-*.part"} {
		stale, _ := filepath.Glob(filepath.Join(s.booksDir, pattern))
		for _, p := range stale {
			if err := os.Remove(p); err == nil {
				log.Printf("removed stale %s", p)
			}
		}
	}
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, e *apiError) {
	// Тело запроса может быть не дочитано: просим закрыть соединение после ответа.
	w.Header().Set("Connection", "close")
	writeJSON(w, e.status, map[string]any{"ok": false, "code": e.code, "error": e.msg})
}
