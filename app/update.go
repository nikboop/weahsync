package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
)

// Обновление без кабеля: файл .wup отправляется на читалку так же, как книга.
//
// Формат: "WUP1" | uint16 длина версии | версия | 64 байта подписи ed25519 | программа.
// Подпись покрывает всё, кроме самой подписи. Открытый ключ вшит в программу
// (update_key.go), закрытый лежит только на компьютере разработчика, поэтому
// посторонний в той же сети не может подсунуть читалке свою программу.
//
// Проверенная программа сохраняется как weahsync.bin.new; скрипт запуска подменяет
// ею рабочую при следующем старте.

const (
	wupMagic   = "WUP1"
	maxWupSize = 64 << 20
)

// parseUpdate проверяет пакет и возвращает версию и саму программу.
func parseUpdate(pkg []byte, pubKeyB64 string) (ver string, payload []byte, err error) {
	if pubKeyB64 == "" {
		return "", nil, errors.New("в этой сборке обновления отключены")
	}
	pub, err := base64.StdEncoding.DecodeString(pubKeyB64)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return "", nil, errors.New("неверный ключ обновлений в программе")
	}
	if len(pkg) < len(wupMagic)+2 || string(pkg[:4]) != wupMagic {
		return "", nil, errors.New("это не файл обновления Weahsync")
	}
	vlen := int(binary.BigEndian.Uint16(pkg[4:]))
	head := 6 + vlen
	if len(pkg) < head+ed25519.SignatureSize+1 {
		return "", nil, errors.New("файл обновления повреждён")
	}
	ver = string(pkg[6:head])
	sig := pkg[head : head+ed25519.SignatureSize]
	payload = pkg[head+ed25519.SignatureSize:]

	signed := make([]byte, 0, head+len(payload))
	signed = append(signed, pkg[:head]...)
	signed = append(signed, payload...)
	if !ed25519.Verify(pub, signed, sig) {
		return "", nil, errors.New("подпись обновления не подходит")
	}
	// Программа для читалки — файл ELF.
	if len(payload) < 4 || string(payload[:4]) != "\x7fELF" {
		return "", nil, errors.New("в обновлении нет программы")
	}
	return ver, payload, nil
}

// stageUpdate кладёт проверенную программу рядом с рабочей под именем weahsync.bin.new.
func stageUpdate(appDir string, payload []byte) error {
	tmp := filepath.Join(appDir, "weahsync.bin.part")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = f.Write(payload)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(appDir, "weahsync.bin.new"))
}
