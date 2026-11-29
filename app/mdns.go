package main

import (
	"encoding/binary"
	"log"
	"net"
	"strings"
	"time"
)

// Минимальный ответчик mDNS (Bonjour): отвечает на запрос адреса «<имя>.local»,
// чтобы телефон открывал читалку по постоянному имени, какой бы IP ей ни выдали.

var mdnsGroup = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

const (
	dnsTypeA    = 1
	dnsTypeAAAA = 28
	dnsTypeNSEC = 47
	dnsTypeANY  = 255
)

// startMDNS запускает ответчик и возвращает функцию остановки.
// Ошибки не критичны: остаётся запасной адрес по IP.
func startMDNS(host string) (stop func()) {
	conn, err := net.ListenMulticastUDP("udp4", nil, mdnsGroup)
	if err != nil {
		log.Printf("mdns: disabled: %v", err)
		return func() {}
	}
	name := encodeName(host + ".local")
	announce := func() {
		if ip := net.ParseIP(localIP()).To4(); ip != nil {
			conn.WriteToUDP(buildAnswer(0, name, ip, false), mdnsGroup)
		}
	}
	go func() {
		// Пара объявлений в начале: телефон узнаёт имя ещё до первого запроса.
		announce()
		time.Sleep(time.Second)
		announce()
	}()
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			qtype, id, ok := parseQuery(buf[:n], host+".local")
			if !ok {
				continue
			}
			ip := net.ParseIP(localIP()).To4()
			if ip == nil {
				continue
			}
			resp := buildAnswer(0, name, ip, qtype == dnsTypeAAAA)
			dst := mdnsGroup
			if from.Port != 5353 {
				// Запрос от обычного DNS-клиента: отвечаем ему лично и с его номером запроса.
				resp = buildAnswer(id, name, ip, qtype == dnsTypeAAAA)
				dst = from
			}
			conn.WriteToUDP(resp, dst)
		}
	}()
	log.Printf("mdns: answering for %s.local", host)
	return func() { conn.Close() }
}

func encodeName(fqdn string) []byte {
	var b []byte
	for _, label := range strings.Split(strings.Trim(fqdn, "."), ".") {
		b = append(b, byte(len(label)))
		b = append(b, label...)
	}
	return append(b, 0)
}

// parseQuery ищет в пакете вопрос про наше имя. Возвращает тип вопроса и номер запроса.
func parseQuery(msg []byte, fqdn string) (qtype uint16, id uint16, ok bool) {
	if len(msg) < 12 {
		return 0, 0, false
	}
	id = binary.BigEndian.Uint16(msg[0:])
	flags := binary.BigEndian.Uint16(msg[2:])
	if flags&0x8000 != 0 { // это ответ, а не вопрос
		return 0, 0, false
	}
	qd := int(binary.BigEndian.Uint16(msg[4:]))
	off := 12
	for i := 0; i < qd; i++ {
		name, next, good := readName(msg, off)
		if !good || next+4 > len(msg) {
			return 0, 0, false
		}
		t := binary.BigEndian.Uint16(msg[next:])
		off = next + 4
		if strings.EqualFold(name, fqdn) && (t == dnsTypeA || t == dnsTypeAAAA || t == dnsTypeANY) {
			return t, id, true
		}
	}
	return 0, 0, false
}

// readName читает имя из DNS-пакета (с поддержкой сжатия указателями).
func readName(msg []byte, off int) (name string, next int, ok bool) {
	var labels []string
	jumped := false
	next = off
	for hops := 0; hops < 16; hops++ {
		if off >= len(msg) {
			return "", 0, false
		}
		l := int(msg[off])
		switch {
		case l == 0:
			if !jumped {
				next = off + 1
			}
			return strings.Join(labels, "."), next, true
		case l&0xC0 == 0xC0:
			if off+1 >= len(msg) {
				return "", 0, false
			}
			if !jumped {
				next = off + 2
			}
			jumped = true
			off = int(l&0x3F)<<8 | int(msg[off+1])
		default:
			if off+1+l > len(msg) {
				return "", 0, false
			}
			labels = append(labels, string(msg[off+1:off+1+l]))
			off += 1 + l
		}
	}
	return "", 0, false
}

// buildAnswer собирает ответ с адресом. Для вопроса про IPv6 сообщает, что есть только IPv4,
// иначе телефон ждал бы IPv6-ответ до тайм-аута.
func buildAnswer(id uint16, name []byte, ip net.IP, nsecOnly bool) []byte {
	const ttl = 120
	const classINFlush = 0x8001
	hdr := make([]byte, 12)
	binary.BigEndian.PutUint16(hdr[0:], id)
	binary.BigEndian.PutUint16(hdr[2:], 0x8400) // ответ, авторитетный

	rr := func(typ uint16, rdata []byte) []byte {
		b := append([]byte{}, name...)
		b = binary.BigEndian.AppendUint16(b, typ)
		b = binary.BigEndian.AppendUint16(b, classINFlush)
		b = binary.BigEndian.AppendUint32(b, ttl)
		b = binary.BigEndian.AppendUint16(b, uint16(len(rdata)))
		return append(b, rdata...)
	}
	a := rr(dnsTypeA, ip)
	// NSEC: «у этого имени есть только запись A».
	nsec := rr(dnsTypeNSEC, append(append([]byte{}, name...), 0x00, 0x01, 0x40))

	msg := hdr
	if nsecOnly {
		binary.BigEndian.PutUint16(msg[6:], 1)  // ответ: NSEC
		binary.BigEndian.PutUint16(msg[10:], 1) // дополнительно: A
		msg = append(msg, nsec...)
		msg = append(msg, a...)
	} else {
		binary.BigEndian.PutUint16(msg[6:], 1)  // ответ: A
		binary.BigEndian.PutUint16(msg[10:], 1) // дополнительно: NSEC
		msg = append(msg, a...)
		msg = append(msg, nsec...)
	}
	return msg
}
