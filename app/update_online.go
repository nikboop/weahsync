package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Автообновление через интернет: на странице выпусков GitHub лежат два файла,
// version.txt и weahsync.wup. Если версия там новее, пакет скачивается, проверяется
// та же подпись, что и при ручном обновлении, и новая программа начинает работать
// со следующего запуска. Нет интернета или сервер недоступен — тихо пропускаем.

const (
	updateRepo      = "nikboop/weahsync"
	updateBaseURL   = "https://github.com/" + updateRepo + "/releases/latest/download/"
	updateCheckFile = "update-check"
	updateInterval  = 20 * time.Hour
)

// checkOnlineUpdate возвращает версию, если скачано и подготовлено обновление.
func checkOnlineUpdate(ctx context.Context, appDir string) string {
	if version == "dev" || updatePublicKey == "" {
		return ""
	}
	stamp := filepath.Join(appDir, updateCheckFile)
	if st, err := os.Stat(stamp); err == nil && time.Since(st.ModTime()) < updateInterval && time.Since(st.ModTime()) >= 0 {
		return ""
	}

	// Параметр в адресе нужен, чтобы GitHub не отдал закэшированную ссылку на прошлый выпуск.
	nonce := fmt.Sprintf("?t=%d", time.Now().Unix())
	latest, err := httpGet(ctx, updateBaseURL+"version.txt"+nonce, 15*time.Second, 64)
	if err != nil {
		log.Printf("online update: check: %v", err)
		return ""
	}
	// Проверка состоялась: в ближайшие часы интернет не трогаем.
	os.WriteFile(stamp, []byte(time.Now().Format(time.RFC3339)), 0o644)

	ver := strings.TrimSpace(string(latest))
	if !newerVersion(ver, version) {
		log.Printf("online update: up to date (latest %q, have %q)", ver, version)
		return ""
	}
	log.Printf("online update: downloading %s", ver)
	pkg, err := httpGet(ctx, updateBaseURL+"weahsync.wup"+nonce, 5*time.Minute, maxWupSize)
	if err != nil {
		log.Printf("online update: download: %v", err)
		os.Remove(stamp) // попробуем ещё раз при следующем запуске
		return ""
	}
	pkgVer, payload, err := parseUpdate(pkg, updatePublicKey)
	if err != nil {
		log.Printf("online update: rejected: %v", err)
		return ""
	}
	if !newerVersion(pkgVer, version) {
		log.Printf("online update: package version %q is not newer", pkgVer)
		return ""
	}
	if err := stageUpdate(appDir, payload); err != nil {
		log.Printf("online update: stage: %v", err)
		return ""
	}
	log.Printf("online update: staged %s", pkgVer)
	return pkgVer
}

func httpGet(ctx context.Context, url string, timeout time.Duration, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "weahsync-updater")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s: ответ больше %d байт", url, limit)
	}
	return data, nil
}

// newerVersion сравнивает версии вида «1.2.3».
func newerVersion(candidate, current string) bool {
	a, okA := parseVersion(candidate)
	b, okB := parseVersion(current)
	if !okA || !okB {
		return false
	}
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func parseVersion(v string) (out [3]int, ok bool) {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
