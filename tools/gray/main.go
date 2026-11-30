// gray переводит PNG в 8-битные оттенки серого: такой файл маленький
// и без сюрпризов читается на экране E Ink.
//
// Запуск: go run . <вход.png> <выход.png> <ширина> <высота>
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
)

func main() {
	if len(os.Args) != 5 {
		fmt.Fprintln(os.Stderr, "usage: gray <in.png> <out.png> <width> <height>")
		os.Exit(2)
	}
	wantW, _ := strconv.Atoi(os.Args[3])
	wantH, _ := strconv.Atoi(os.Args[4])

	in, err := os.Open(os.Args[1])
	check(err)
	defer in.Close()
	src, err := png.Decode(in)
	check(err)
	b := src.Bounds()
	if b.Dx() != wantW || b.Dy() != wantH {
		check(fmt.Errorf("%s: размер %dx%d, нужен %dx%d", os.Args[1], b.Dx(), b.Dy(), wantW, wantH))
	}

	dst := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.SetGray(x, y, color.GrayModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.Gray))
		}
	}
	out, err := os.Create(os.Args[2])
	check(err)
	defer out.Close()
	check((&png.Encoder{CompressionLevel: png.BestCompression}).Encode(out, dst))
	st, _ := out.Stat()
	fmt.Printf("%s: %dx%d, %d байт\n", os.Args[2], b.Dx(), b.Dy(), st.Size())
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "gray:", err)
		os.Exit(1)
	}
}
