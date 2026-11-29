package main

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// Форматы, которые открывает штатная читалка PocketBook.
var allowedExts = []string{
	".epub", ".fb2", ".fb2.zip", ".pdf", ".djvu", ".djv", ".mobi", ".azw", ".azw3", ".prc",
	".txt", ".rtf", ".doc", ".docx", ".htm", ".html", ".chm", ".cbr", ".cbz", ".tcr", ".acsm",
}

const maxBaseRunes = 120

// splitExt делит имя на основу и расширение из списка разрешённых.
// Составное «.fb2.zip» считается одним расширением.
func splitExt(name string) (base, ext string, ok bool) {
	lower := strings.ToLower(name)
	best := ""
	for _, e := range allowedExts {
		if strings.HasSuffix(lower, e) && len(e) > len(best) {
			best = e
		}
	}
	if best == "" {
		return name, "", false
	}
	return name[:len(name)-len(best)], name[len(name)-len(best):], true
}

// isPlainBookName сообщает, что name — имя файла книги без пути: такой файл
// лежит прямо в папке книг, его можно показывать и удалять.
func isPlainBookName(name string) bool {
	if name == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\`) || !utf8.ValidString(name) {
		return false
	}
	_, _, ok := splitExt(name)
	return ok
}

// cleanName превращает имя файла от телефона в безопасное имя для FAT-раздела читалки.
func cleanName(raw string) (string, error) {
	// Имя в неизвестной кодировке не повод отказывать: заменяем непонятные байты.
	name := strings.ToValidUTF8(raw, "_")
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(strings.TrimRight(name, " ."))

	base, ext, ok := splitExt(name)
	if !ok {
		return "", errors.New("этот формат читалка не открывает")
	}
	base = strings.Trim(base, " .")
	if base == "" {
		base = "book"
	}
	if r := []rune(base); len(r) > maxBaseRunes {
		base = strings.TrimRight(string(r[:maxBaseRunes]), " .")
	}
	return base + strings.ToLower(ext), nil
}
