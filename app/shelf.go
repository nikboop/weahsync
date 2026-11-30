package main

import (
	"crypto/rand"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Коллекция «Weahsync» в штатной библиотеке читалки: туда попадают книги,
// принятые с телефона, чтобы их было легко найти среди остальных.
//
// Библиотека хранит коллекции в своей базе (таблицы bookshelfs и bookshelfs_books).
// Пишем туда штатной программой sqlite3 самой читалки, после того как сканер
// уже внёс новые книги в базу.

const (
	libraryDB  = "/mnt/ext1/system/explorer-3/explorer-3.db"
	sqliteBin  = "/ebrmain/bin/sqlite3"
	shelfName  = "Weahsync"
	seededFile = "shelf-seeded"
)

func sqlQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// shelfSQL собирает запрос: создать коллекцию, если её нет, и добавить в неё книги
// из папки booksDir. Пустой names означает «все книги этой папки».
func shelfSQL(booksDir string, names []string, uuid string) string {
	var b strings.Builder
	shelf := sqlQuote(shelfName)
	fmt.Fprintf(&b, "INSERT OR IGNORE INTO bookshelfs(name, is_deleted, ts, uuid) VALUES(%s, 0, strftime('%%s','now'), %s);\n", shelf, sqlQuote(uuid))
	fmt.Fprintf(&b, "UPDATE bookshelfs SET is_deleted = 0, ts = strftime('%%s','now') WHERE name = %s AND is_deleted != 0;\n", shelf)
	fmt.Fprintf(&b, "INSERT OR REPLACE INTO bookshelfs_books(bookshelfid, bookid, ts, is_deleted)\n")
	fmt.Fprintf(&b, " SELECT (SELECT id FROM bookshelfs WHERE name = %s), f.book_id, strftime('%%s','now'), 0\n", shelf)
	fmt.Fprintf(&b, " FROM files f JOIN folders fo ON fo.id = f.folder_id\n")
	fmt.Fprintf(&b, " WHERE fo.name = %s AND f.book_id IS NOT NULL", sqlQuote(booksDir))
	if len(names) > 0 {
		quoted := make([]string, len(names))
		for i, n := range names {
			quoted[i] = sqlQuote(n)
		}
		fmt.Fprintf(&b, " AND f.filename IN (%s)", strings.Join(quoted, ", "))
	}
	b.WriteString(";\n")
	return b.String()
}

func newUUID() string {
	var u [16]byte
	rand.Read(u[:])
	u[6] = u[6]&0x0f | 0x40
	u[8] = u[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}

// updateShelf добавляет принятые книги в коллекцию. При первом запуске кладёт туда
// все книги папки: они тоже были отправлены на читалку пользователем.
func updateShelf(booksDir, appDir string, saved []string) {
	if *noUI {
		return
	}
	seedPath := filepath.Join(appDir, seededFile)
	_, err := os.Stat(seedPath)
	seeded := err == nil
	if seeded && len(saved) == 0 {
		return
	}
	names := saved
	if !seeded {
		names = nil
	}
	sql := shelfSQL(booksDir, names, newUUID())
	cmd := exec.Command(sqliteBin, libraryDB, ".timeout 5000", sql,
		"SELECT 'shelf', b.id, b.name, (SELECT count(*) FROM bookshelfs_books bb WHERE bb.bookshelfid = b.id AND bb.is_deleted = 0) FROM bookshelfs b;")
	out, err := runWithTimeout(cmd, 20*time.Second)
	log.Printf("shelf: seeded=%v books=%d err=%v out=%q", seeded, len(saved), err, out)
	if err == nil && !seeded {
		os.WriteFile(seedPath, []byte(time.Now().Format(time.RFC3339)), 0o644)
	}
}
