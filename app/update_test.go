package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"testing"
)

func makeWup(priv ed25519.PrivateKey, ver string, payload []byte) []byte {
	head := []byte(wupMagic)
	head = binary.BigEndian.AppendUint16(head, uint16(len(ver)))
	head = append(head, ver...)
	sig := ed25519.Sign(priv, append(append([]byte{}, head...), payload...))
	return append(append(append([]byte{}, head...), sig...), payload...)
}

func TestParseUpdate(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	_, otherPriv, _ := ed25519.GenerateKey(nil)
	key := base64.StdEncoding.EncodeToString(pub)
	elf := []byte("\x7fELF-program-bytes")

	ver, payload, err := parseUpdate(makeWup(priv, "1.2.3", elf), key)
	if err != nil || ver != "1.2.3" || string(payload) != string(elf) {
		t.Fatalf("хороший пакет: ver=%q err=%v", ver, err)
	}

	bad := makeWup(priv, "1.2.3", elf)
	bad[len(bad)-1] ^= 1
	if _, _, err := parseUpdate(bad, key); err == nil {
		t.Error("изменённая программа прошла проверку")
	}
	if _, _, err := parseUpdate(makeWup(otherPriv, "1.2.3", elf), key); err == nil {
		t.Error("пакет с чужой подписью прошёл проверку")
	}
	if _, _, err := parseUpdate(makeWup(priv, "1.2.3", []byte("not a program")), key); err == nil {
		t.Error("пакет без программы прошёл проверку")
	}
	if _, _, err := parseUpdate([]byte("книга"), key); err == nil {
		t.Error("случайный файл прошёл проверку")
	}
	if _, _, err := parseUpdate(makeWup(priv, "1.2.3", elf), ""); err == nil {
		t.Error("обновление принято без ключа в программе")
	}
}

func TestMDNSRoundTrip(t *testing.T) {
	// Вопрос «weahsync.local, тип A» в формате DNS.
	q := make([]byte, 12)
	binary.BigEndian.PutUint16(q[4:], 1)
	q = append(q, encodeName("Weahsync.local")...)
	q = append(q, 0, 1, 0, 1)

	qtype, _, ok := parseQuery(q, "weahsync.local")
	if !ok || qtype != dnsTypeA {
		t.Fatalf("вопрос не распознан: type=%d ok=%v", qtype, ok)
	}
	if _, _, ok := parseQuery(q, "other.local"); ok {
		t.Error("ответили на чужое имя")
	}

	ans := buildAnswer(0, encodeName("weahsync.local"), []byte{172, 20, 10, 5}, false)
	name, next, good := readName(ans, 12)
	if !good || name != "weahsync.local" {
		t.Fatalf("имя в ответе: %q", name)
	}
	if typ := binary.BigEndian.Uint16(ans[next:]); typ != dnsTypeA {
		t.Errorf("тип записи %d", typ)
	}
	rdata := ans[next+10 : next+14]
	if string(rdata) != string([]byte{172, 20, 10, 5}) {
		t.Errorf("адрес в ответе: %v", rdata)
	}
}
