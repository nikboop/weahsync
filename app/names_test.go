package main

import "testing"

func TestCleanName(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"Война и мир.epub", "Война и мир.epub", true},
		{"book.EPUB", "book.epub", true},
		{"/var/mobile/Тайная лавка.fb2", "Тайная лавка.fb2", true},
		{`C:\Users\x\a.pdf`, "a.pdf", true},
		{"../../etc/passwd.txt", "passwd.txt", true},
		{"кто: зачем?.epub", "кто_ зачем_.epub", true},
		{"роман.fb2.zip", "роман.fb2.zip", true},
		{".epub", "book.epub", true},
		{"архив.zip", "", false},
		{"script.app", "", false},
		{"", "", false},
		{"book.epub.exe", "", false},
	}
	for _, c := range cases {
		got, err := cleanName(c.in)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("cleanName(%q) = %q, %v; want %q, ok=%v", c.in, got, err, c.want, c.ok)
		}
	}
}

func TestCleanNameLong(t *testing.T) {
	long := ""
	for i := 0; i < 300; i++ {
		long += "я"
	}
	got, err := cleanName(long + ".epub")
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(got)); n != maxBaseRunes+len(".epub") {
		t.Errorf("длина %d, ожидалось %d", n, maxBaseRunes+len(".epub"))
	}
}
