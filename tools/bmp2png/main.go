// bmp2png: показывает размеры BMP (1, 4, 8 или 24 бита, без сжатия) и сохраняет
// увеличенную PNG-копию, чтобы рассмотреть штатные значки читалки на ПК.
//
// Запуск: go run . <масштаб> <файл.bmp>...   → рядом появятся <файл>.png
package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: bmp2png <scale> <file.bmp>...")
		os.Exit(2)
	}
	scale, _ := strconv.Atoi(os.Args[1])
	if scale < 1 {
		scale = 1
	}
	for _, path := range os.Args[2:] {
		if err := convert(path, scale); err != nil {
			fmt.Println(path, "ошибка:", err)
		}
	}
}

func convert(path string, scale int) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(b) < 54 || string(b[:2]) != "BM" {
		return fmt.Errorf("не BMP (начало % x)", b[:min(len(b), 8)])
	}
	le := binary.LittleEndian
	off := int(le.Uint32(b[10:]))
	hdr := int(le.Uint32(b[14:]))
	w := int(int32(le.Uint32(b[18:])))
	h := int(int32(le.Uint32(b[22:])))
	bpp := int(le.Uint16(b[28:]))
	comp := le.Uint32(b[30:])
	topDown := h < 0
	if topDown {
		h = -h
	}
	fmt.Printf("%s: %dx%d, %d бит, сжатие %d, размер %d\n", path, w, h, bpp, comp, len(b))
	if comp != 0 {
		return fmt.Errorf("сжатый BMP не поддержан")
	}
	var pal []color.NRGBA
	if bpp <= 8 {
		n := (off - 14 - hdr) / 4
		for i := 0; i < n; i++ {
			p := b[14+hdr+i*4:]
			pal = append(pal, color.NRGBA{p[2], p[1], p[0], 255})
		}
	}
	row := ((w*bpp + 31) / 32) * 4
	img := image.NewNRGBA(image.Rect(0, 0, w*scale, h*scale))
	for y := 0; y < h; y++ {
		srcY := h - 1 - y
		if topDown {
			srcY = y
		}
		line := b[off+srcY*row:]
		for x := 0; x < w; x++ {
			var c color.NRGBA
			switch bpp {
			case 24:
				c = color.NRGBA{line[x*3+2], line[x*3+1], line[x*3], 255}
			case 8:
				c = pal[line[x]]
			case 4:
				v := line[x/2]
				if x%2 == 0 {
					v >>= 4
				}
				c = pal[v&15]
			case 1:
				c = pal[(line[x/8]>>(7-uint(x%8)))&1]
			default:
				return fmt.Errorf("глубина %d бит не поддержана", bpp)
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetNRGBA(x*scale+dx, y*scale+dy, c)
				}
			}
		}
	}
	f, err := os.Create(path + ".png")
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
