package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"log"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Системные программы прошивки PocketBook (проверено на PB618, 6.9.1044).
const (
	dialogBin   = "/ebrmain/bin/dialog"
	netagentBin = "/ebrmain/bin/netagent"
	scannerBin  = "/ebrmain/bin/scanner.app"
)

// dialogProc — системное окно, которое можно закрыть из программы.
type dialogProc struct {
	cmd  *exec.Cmd
	done chan struct{} // закрывается, когда окно исчезло
}

// startDialog показывает системное окно и сразу возвращает управление.
func startDialog(text string, buttons ...string) *dialogProc {
	d := &dialogProc{done: make(chan struct{})}
	if *noUI {
		fmt.Println("[окно]", text)
		return d
	}
	args := append([]string{"1", "", text}, buttons...)
	d.cmd = exec.Command(dialogBin, args...)
	var out bytes.Buffer
	d.cmd.Stdout = &out
	d.cmd.Stderr = &out
	if err := d.cmd.Start(); err != nil {
		log.Printf("dialog: start: %v", err)
		close(d.done)
		return d
	}
	go func() {
		err := d.cmd.Wait()
		// Код возврата dialog — номер нажатой кнопки, поэтому ненулевой код не ошибка.
		log.Printf("dialog: closed, exit=%d err=%v", d.cmd.ProcessState.ExitCode(), err)
		close(d.done)
	}()
	return d
}

// startScreen показывает экран «Приём книг открыт» с картинкой и кнопкой «Готово».
// Его рисует отдельная маленькая программа wscreen. Если она не запустилась или
// сразу завершилась, показываем обычное системное окно с тем же смыслом.
func startScreen(appDir, address, fallback string) *dialogProc {
	if *noUI {
		return startDialog(fallback, "Готово")
	}
	cmd := exec.Command(filepath.Join(appDir, "wscreen.bin"), appDir, address)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	started := time.Now()
	if err := cmd.Start(); err != nil {
		log.Printf("screen: start: %v", err)
		return startDialog(fallback, "Готово")
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		text := out.String()
		if len(text) > 600 {
			text = text[len(text)-600:]
		}
		log.Printf("screen: exited after %v, using dialog: err=%v out=%q", time.Since(started).Round(time.Millisecond), err, text)
		return startDialog(fallback, "Готово")
	case <-time.After(1500 * time.Millisecond):
	}
	log.Print("screen: shown")
	d := &dialogProc{cmd: cmd, done: make(chan struct{})}
	go func() {
		err := <-exited
		log.Printf("screen: closed, err=%v", err)
		close(d.done)
	}()
	return d
}

// close убирает окно с экрана, если оно ещё открыто.
func (d *dialogProc) close() {
	if d.cmd == nil || d.cmd.Process == nil {
		return
	}
	d.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-d.done:
	case <-time.After(2 * time.Second):
		d.cmd.Process.Kill()
		<-d.done
	}
}

// message показывает окно с одной кнопкой и ждёт нажатия.
func message(text, button string) {
	if *noUI {
		fmt.Println("[окно]", text)
		return
	}
	<-startDialog(text, button).done
}

func runTimeout(d time.Duration, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	log.Printf("run %s %v: err=%v out=%q", name, args, err, out)
	return err
}

// ensureWifi возвращает адрес читалки. Если Wi-Fi был выключен, включает его
// и сообщает об этом, чтобы в конце работы вернуть как было.
//
// Пока идёт подключение, на экране висит окно: без него приложение выглядит
// так, будто не запустилось. Кнопка «Отмена» в этом окне прекращает запуск.
func ensureWifi() (ip string, turnedOn, cancelled bool) {
	if ip = localIP(); ip != "" || *noUI {
		return ip, false, false
	}
	for attempt := 1; ; attempt++ {
		log.Printf("wifi: off, connecting (attempt %d)", attempt)
		d := startDialog("Weahsync\n\nWi-Fi…", "Отмена")

		connDone := make(chan struct{})
		go func() {
			runTimeout(60*time.Second, netagentBin, "connect")
			close(connDone)
		}()
		// Адрес может появиться раньше, чем netagent вернёт управление, поэтому
		// проверяем его всё время; после возврата netagent ждём ещё 20 секунд.
		deadline := time.Now().Add(85 * time.Second)
		tick := time.NewTicker(500 * time.Millisecond)
	wait:
		for {
			select {
			case <-d.done:
				tick.Stop()
				log.Print("wifi: cancelled by user")
				return "", true, true
			case <-connDone:
				connDone = nil
				deadline = time.Now().Add(20 * time.Second)
			case <-tick.C:
				if ip = localIP(); ip != "" || time.Now().After(deadline) {
					break wait
				}
			}
		}
		tick.Stop()
		d.close()
		if ip != "" {
			log.Printf("wifi: connected, ip %s", ip)
			return ip, true, false
		}
		if attempt == 3 {
			return "", true, false
		}
		message("Weahsync\n\nНет Wi-Fi.\niPhone: Настройки → Режим модема.", "Повторить")
	}
}

func wifiOff() {
	runTimeout(20*time.Second, netagentBin, "disconnect")
}

// rescanLibrary индексирует новые файлы в библиотеке читалки.
//
// Библиотека сама не замечает файл, записанный приложением. Штатные загрузчики
// прошивки запускают для этого «scanner.app -scan:<папка>». Сканер печатает
// «Scan total», когда закончил; на случай, если он после этого не завершится сам
// (так ведёт себя запуск без аргументов), останавливаем его.
func rescanLibrary(dir string) {
	if *noUI {
		return
	}
	cmd := exec.Command(scannerBin, "-scan:"+dir)
	out, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("scanner: pipe: %v", err)
		return
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		log.Printf("scanner: start: %v", err)
		return
	}

	finished := make(chan bool, 1)
	go func() {
		sc := bufio.NewScanner(out)
		sent := false
		for sc.Scan() {
			line := sc.Text()
			if strings.Contains(line, "Files to") || strings.Contains(line, "Scan total") || strings.Contains(line, "Scan path") {
				log.Printf("scanner: %s", strings.Join(strings.Fields(line), " "))
			}
			if strings.Contains(line, "Scan total") && !sent {
				sent = true
				finished <- true
			}
		}
		if !sent {
			finished <- false
		}
	}()
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	select {
	case err := <-exited:
		log.Printf("scanner: exited by itself: %v", err)
		return
	case ok := <-finished:
		log.Printf("scanner: finished=%v", ok)
	case <-time.After(60 * time.Second):
		log.Print("scanner: timeout")
	}

	// Даём шанс завершиться самому, потом просим, потом заставляем.
	select {
	case err := <-exited:
		log.Printf("scanner: exited by itself: %v", err)
		return
	case <-time.After(1500 * time.Millisecond):
	}
	cmd.Process.Signal(syscall.SIGTERM)
	select {
	case err := <-exited:
		log.Printf("scanner: stopped by SIGTERM: %v", err)
	case <-time.After(3 * time.Second):
		cmd.Process.Kill()
		log.Printf("scanner: stopped by SIGKILL: %v", <-exited)
	}
}
