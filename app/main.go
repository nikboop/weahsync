// Weahsync: приём книг на PocketBook с телефона по локальной сети.
// Запуск приложения = включить Wi-Fi, показать адрес, принять файлы, выключить Wi-Fi.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

// version подставляется при сборке из файла VERSION.
var version = "dev"

const hostName = "weahsync" // телефон открывает http://weahsync.local:8080

var (
	booksDir = flag.String("books", "/mnt/ext1/Downloads", "папка, куда класть книги")
	appDir   = flag.String("appdir", "", "папка приложения (по умолчанию рядом с программой)")
	port     = flag.Int("port", 8080, "порт страницы загрузки")
	noUI     = flag.Bool("noui", false, "проверка на ПК: без окон читалки и без управления Wi-Fi")
)

// Сколько ждём без единого обращения с телефона, прежде чем выключить приём.
const idleLimit = 4 * time.Minute

func main() {
	flag.Parse()
	log.SetFlags(log.Ldate | log.Ltime)
	if *appDir == "" {
		if exe, err := os.Executable(); err == nil {
			*appDir = filepath.Dir(exe)
		}
	}
	log.Printf("weahsync %s start, books=%s appdir=%s", version, *booksDir, *appDir)
	if !*noUI {
		// Журнал перезаписывается при каждом запуске; копия прошлого запуска
		// остаётся в weahsync.last.log, чтобы было что смотреть после сбоя.
		defer keepLog(*appDir)
		selfInstall(*appDir)
	}

	ip, turnedOn, cancelled := ensureWifi()
	if cancelled {
		wifiOff()
		return
	}
	if ip == "" {
		if turnedOn {
			wifiOff()
		}
		message("Weahsync\n\nНет Wi-Fi.", "OK")
		return
	}

	// Если порт занят (например, не завершился прошлый запуск), берём следующий:
	// адрес всё равно показывается на экране.
	var ln net.Listener
	usedPort := *port
	for ; usedPort < *port+5; usedPort++ {
		l, err := net.Listen("tcp", fmt.Sprintf(":%d", usedPort))
		if err == nil {
			ln = l
			break
		}
		log.Printf("listen :%d: %v", usedPort, err)
	}
	if ln == nil {
		if turnedOn {
			wifiOff()
		}
		message("Weahsync\n\nНе удалось начать приём. Перезагрузите читалку.", "OK")
		return
	}

	s := newServer(*booksDir, *appDir)
	s.cleanStale()
	srv := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 15 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("serve: %v", err)
		}
	}()
	stopMDNS := startMDNS(hostName)
	go s.watchIdle(idleLimit)

	// Проверка обновлений идёт в фоне и прерывается, когда приём закрывается.
	updateCtx, stopUpdate := context.WithCancel(context.Background())
	go func() {
		if ver := checkOnlineUpdate(updateCtx, *appDir); ver != "" {
			s.setUpdated(ver)
		}
	}()

	if *noUI {
		go func() {
			ch := make(chan os.Signal, 1)
			signal.Notify(ch, os.Interrupt)
			<-ch
			s.requestFinish("interrupt")
		}()
	}
	log.Printf("serving on http://%s:%d and http://%s.local:%d", ip, usedPort, hostName, usedPort)

	address := fmt.Sprintf("%s:%d", ip, usedPort)
	fallback := fmt.Sprintf("Weahsync\n\nПриём книг открыт\n\n%s.local:%d\n%s", hostName, usedPort, address)
	reason := s.waitSession(func() *dialogProc { return startScreen(*appDir, address, fallback) })
	log.Printf("session finished: %s", reason)

	stopUpdate()
	stopMDNS()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	srv.Shutdown(ctx)
	cancel()

	saved := s.savedNames()
	deleted := s.deletedCount()
	updated := s.updatedVersion()
	log.Printf("done, saved %d, deleted %d, update %q", len(saved), deleted, updated)
	if len(saved) > 0 || deleted > 0 {
		rescanLibrary(*booksDir)
	}
	updateShelf(*booksDir, *appDir, saved)
	if turnedOn {
		wifiOff()
	}

	switch {
	case len(saved) > 0 || deleted > 0 || updated != "":
		message(summary(saved, deleted, updated), "OK")
	case reason != "reader":
		// Окно закрыли не с читалки: показываем обычное окно, чтобы экран обновился.
		message("Weahsync\n\nПриём закрыт.", "OK")
	}
}

func summary(names []string, deleted int, updated string) string {
	const maxShown = 6
	var b strings.Builder
	b.WriteString("Weahsync\n")
	if len(names) > 0 {
		fmt.Fprintf(&b, "\nПолучено: %d\n", len(names))
		for i, n := range names {
			if i == maxShown {
				fmt.Fprintf(&b, "… и ещё %d\n", len(names)-maxShown)
				break
			}
			b.WriteString(n + "\n")
		}
	}
	if deleted > 0 {
		fmt.Fprintf(&b, "\nУдалено: %d\n", deleted)
	}
	if updated != "" {
		fmt.Fprintf(&b, "\nОбновление %s установится при следующем запуске.\n", updated)
	}
	return strings.TrimRight(b.String(), "\n")
}

// localIP возвращает IPv4-адрес читалки в сети Wi-Fi или пустую строку.
func localIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if v4 := ipn.IP.To4(); v4 != nil && !v4.IsLinkLocalUnicast() {
					return v4.String()
				}
			}
		}
	}
	return ""
}
