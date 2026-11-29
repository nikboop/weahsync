// wup — ключи, пакеты обновления и архив установки Weahsync.
//
//	wup keygen <файл закрытого ключа> <update_key.go>
//	    Создаёт пару ключей ed25519, если закрытого ключа ещё нет, и пишет
//	    открытый ключ в исходник приложения. Закрытый ключ никуда не отправляется.
//
//	wup pack <файл закрытого ключа> <версия> <программа> <выходной .wup>
//	    Собирает подписанный файл обновления.
//
//	wup zip <выходной .zip> <базовая папка> <файлы и папки...>
//	    Собирает архив для первой установки (пути внутри — с прямыми слэшами).
package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "keygen":
		if len(os.Args) != 4 {
			usage()
		}
		keygen(os.Args[2], os.Args[3])
	case "pack":
		if len(os.Args) != 6 {
			usage()
		}
		pack(os.Args[2], os.Args[3], os.Args[4], os.Args[5])
	case "zip":
		if len(os.Args) < 5 {
			usage()
		}
		makeZip(os.Args[2], os.Args[3], os.Args[4:])
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: wup keygen <priv> <update_key.go> | wup pack <priv> <version> <binary> <out.wup> | wup zip <out.zip> <base dir> <items...>")
	os.Exit(2)
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "wup:", err)
		os.Exit(1)
	}
}

func loadKey(path string) ed25519.PrivateKey {
	raw, err := os.ReadFile(path)
	check(err)
	seed, err := base64.StdEncoding.DecodeString(string(raw))
	check(err)
	if len(seed) != ed25519.SeedSize {
		check(fmt.Errorf("%s: неверный размер ключа", path))
	}
	return ed25519.NewKeyFromSeed(seed)
}

func keygen(privPath, goPath string) {
	if _, err := os.Stat(privPath); os.IsNotExist(err) {
		seed := make([]byte, ed25519.SeedSize)
		_, err := rand.Read(seed)
		check(err)
		check(os.MkdirAll(filepath.Dir(privPath), 0o700))
		check(os.WriteFile(privPath, []byte(base64.StdEncoding.EncodeToString(seed)), 0o600))
		fmt.Println("создан закрытый ключ:", privPath)
	}
	pub := loadKey(privPath).Public().(ed25519.PublicKey)
	src := fmt.Sprintf("package main\n\n// Открытый ключ для проверки обновлений. Файл создаёт tools/wup keygen.\nconst updatePublicKey = %q\n", base64.StdEncoding.EncodeToString(pub))
	check(os.WriteFile(goPath, []byte(src), 0o644))
	fmt.Println("открытый ключ записан в", goPath)
}

func pack(privPath, version, binPath, outPath string) {
	priv := loadKey(privPath)
	payload, err := os.ReadFile(binPath)
	check(err)

	head := []byte("WUP1")
	head = binary.BigEndian.AppendUint16(head, uint16(len(version)))
	head = append(head, version...)

	signed := append(append([]byte{}, head...), payload...)
	sig := ed25519.Sign(priv, signed)

	out := append(append(append([]byte{}, head...), sig...), payload...)
	check(os.WriteFile(outPath, out, 0o644))
	fmt.Printf("обновление %s: %s (%d байт)\n", version, outPath, len(out))
}

func makeZip(outPath, base string, items []string) {
	out, err := os.Create(outPath)
	check(err)
	defer out.Close()
	zw := zip.NewWriter(out)
	for _, item := range items {
		check(filepath.Walk(filepath.Join(base, item), func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}
			rel, err := filepath.Rel(base, path)
			if err != nil {
				return err
			}
			hdr, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			hdr.Name = filepath.ToSlash(rel)
			hdr.Method = zip.Deflate
			hdr.SetMode(0o755)
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				return err
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(w, f)
			return err
		}))
	}
	check(zw.Close())
	fmt.Println("архив установки:", outPath)
}
