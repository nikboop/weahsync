// icongen рисует знак Weahsync (наклонная W с вынесенным вверх последним штрихом) и сохраняет:
//   - PNG для телефона (иконка на экране «Домой», манифест, favicon);
//   - BMP 66×66, 8 бит, оттенки серого — иконки для меню читалки PocketBook.
//
// Запуск: go run . <папка для PNG> <папка для BMP>
package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

type pt struct{ x, y float64 }

type shape struct {
	poly []pt
	col  color.NRGBA
}

// Геометрия знака в единичном квадрате.
const (
	top    = 0.285
	bottom = 0.715
	stroke = 0.118 // ширина штриха по горизонтали
	slant  = 0.20  // наклон вправо
	lift   = 0.085 // насколько последний штрих выше остальных
)

func shear(p pt) pt {
	return pt{p.x + slant*(0.5-p.y), p.y}
}

// bar — штрих с горизонтальными срезами сверху и снизу.
func bar(xa, ya, xb, yb float64) []pt {
	h := stroke / 2
	return []pt{
		shear(pt{xa - h, ya}), shear(pt{xa + h, ya}),
		shear(pt{xb + h, yb}), shear(pt{xb - h, yb}),
	}
}

func mark(ink, accent color.NRGBA) []shape {
	x := []float64{0.165, 0.3325, 0.5, 0.6675, 0.835}
	// Последний штрих продолжает ту же линию выше остальных.
	dx := (x[4] - x[3]) / (bottom - top)
	return []shape{
		{bar(x[0], top, x[1], bottom), ink},
		{bar(x[2], top, x[1], bottom), ink},
		{bar(x[2], top, x[3], bottom), ink},
		{bar(x[4]+dx*lift, top-lift, x[3], bottom), accent},
	}
}

func inside(poly []pt, p pt) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
			in = !in
		}
	}
	return in
}

type style struct {
	bg       func(p pt) (color.NRGBA, bool) // цвет фона и признак «внутри фона»
	outside  color.NRGBA                    // что за пределами фона
	ink, acc color.NRGBA
	scale    float64 // масштаб знака относительно холста
}

func lerp(a, b uint8, t float64) uint8 {
	return uint8(math.Round(float64(a) + (float64(b)-float64(a))*t))
}

func render(size int, st style) *image.NRGBA {
	const ss = 4
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	shapes := mark(st.ink, st.acc)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					p := pt{(float64(px) + (float64(sx)+0.5)/ss) / float64(size), (float64(py) + (float64(sy)+0.5)/ss) / float64(size)}
					c := st.outside
					if bg, ok := st.bg(p); ok {
						c = bg
						// знак рисуется в уменьшенной системе координат с центром в середине
						// небольшой сдвиг влево и вниз: оптически центрирует знак с вынесенным штрихом
						q := pt{(p.x-0.5)/st.scale + 0.5 + 0.035, (p.y-0.5)/st.scale + 0.5 - 0.035}
						for _, s := range shapes {
							if inside(s.poly, q) {
								c = s.col
							}
						}
					}
					af := float64(c.A) / 255
					r += float64(c.R) * af
					g += float64(c.G) * af
					b += float64(c.B) * af
					a += af
				}
			}
			n := float64(ss * ss)
			if a > 0 {
				img.SetNRGBA(px, py, color.NRGBA{uint8(math.Round(r / a)), uint8(math.Round(g / a)), uint8(math.Round(b / a)), uint8(math.Round(a / n * 255))})
			}
		}
	}
	return img
}

func savePNG(path string, img image.Image) {
	f, err := os.Create(path)
	check(err)
	defer f.Close()
	check(png.Encode(f, img))
	fmt.Println("wrote", path)
}

// saveBMP8 пишет несжатый BMP 8 бит с палитрой из 256 оттенков серого.
func saveBMP8(path string, img *image.NRGBA) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	rowSize := (w + 3) &^ 3
	const headers = 14 + 40 + 256*4
	buf := make([]byte, headers+rowSize*h)
	copy(buf, "BM")
	le := binary.LittleEndian
	le.PutUint32(buf[2:], uint32(len(buf)))
	le.PutUint32(buf[10:], headers)
	le.PutUint32(buf[14:], 40)
	le.PutUint32(buf[18:], uint32(w))
	le.PutUint32(buf[22:], uint32(h))
	le.PutUint16(buf[26:], 1)
	le.PutUint16(buf[28:], 8)
	le.PutUint32(buf[34:], uint32(rowSize*h))
	le.PutUint32(buf[38:], 2835)
	le.PutUint32(buf[42:], 2835)
	le.PutUint32(buf[46:], 256)
	for i := 0; i < 256; i++ {
		o := 54 + i*4
		buf[o], buf[o+1], buf[o+2] = byte(i), byte(i), byte(i)
	}
	for y := 0; y < h; y++ {
		row := buf[headers+(h-1-y)*rowSize:]
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			// прозрачное считаем белой бумагой
			a := float64(c.A) / 255
			lum := (0.299*float64(c.R)+0.587*float64(c.G)+0.114*float64(c.B))*a + 255*(1-a)
			row[x] = byte(math.Round(lum))
		}
	}
	check(os.WriteFile(path, buf, 0o644))
	fmt.Println("wrote", path)
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: icongen <png dir> <bmp dir>")
		os.Exit(2)
	}
	pngDir, bmpDir := os.Args[1], os.Args[2]
	check(os.MkdirAll(pngDir, 0o755))
	check(os.MkdirAll(bmpDir, 0o755))

	paper := color.NRGBA{0xF7, 0xF4, 0xEC, 0xFF}

	// Телефон: квадрат во весь холст (углы скругляет iOS), графитовый фон с лёгким светом сверху.
	phone := style{
		bg: func(p pt) (color.NRGBA, bool) {
			t := p.y
			return color.NRGBA{lerp(0x34, 0x0E, t), lerp(0x34, 0x0E, t), lerp(0x37, 0x10, t), 0xFF}, true
		},
		ink: paper, acc: paper, scale: 0.92,
	}
	for _, size := range []int{180, 192, 512} {
		savePNG(filepath.Join(pngDir, fmt.Sprintf("icon-%d.png", size)), render(size, phone))
	}

	// Читалка (E Ink): значок в стиле штатных — 66×66, чёрный контур 2 px на белом.
	saveBMP8(filepath.Join(bmpDir, "weahsync.bmp"), renderOutline(readerIcon))
	savePNG(filepath.Join(bmpDir, "preview-reader.png"), renderOutline(readerIcon*6))
}

// Размер штатных значков меню на PB618 (снят с темы Line самой читалки).
const readerIcon = 66

// dist — расстояние от точки до отрезка.
func dist(p, a, b pt) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	t := ((p.x-a.x)*dx + (p.y-a.y)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(p.x-(a.x+t*dx), p.y-(a.y+t*dy))
}

// renderOutline рисует контурный значок: рамка, как у штатного калькулятора,
// и внутри наклонная W одной линией. Координаты заданы в точках сетки 66×66.
func renderOutline(size int) *image.NRGBA {
	const ss = 4
	const line = 2.0 // толщина линий штатных значков
	k := float64(size) / readerIcon

	// Знак в единичных координатах (те же пропорции, что у значка на телефоне).
	x := []float64{0.165, 0.3325, 0.5, 0.6675, 0.835}
	dx := (x[4] - x[3]) / (bottom - top)
	unit := []pt{
		shear(pt{x[0], top}), shear(pt{x[1], bottom}), shear(pt{x[2], top}),
		shear(pt{x[3], bottom}), shear(pt{x[4] + dx*lift, top - lift}),
	}
	// Вписываем знак в рамку: ширина около 26 точек, по центру.
	const wScale = 36.0
	const cx, cy = 0.568, 0.4575
	w := make([]pt, len(unit))
	for i, p := range unit {
		w[i] = pt{33 + (p.x-cx)*wScale, 33.5 + (p.y-cy)*wScale}
	}

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			cover := 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					p := pt{(float64(px) + (float64(sx)+0.5)/ss) / k, (float64(py) + (float64(sy)+0.5)/ss) / k}
					on := false
					// рамка 44×44: от 11 до 55
					if p.x >= 11 && p.x <= 55 && p.y >= 11 && p.y <= 55 && !(p.x >= 11+line && p.x <= 55-line && p.y >= 11+line && p.y <= 55-line) {
						on = true
					}
					for i := 0; i+1 < len(w) && !on; i++ {
						if dist(p, w[i], w[i+1]) <= line*0.62 {
							on = true
						}
					}
					if on {
						cover++
					}
				}
			}
			v := uint8(255 - cover*255/(ss*ss))
			img.SetNRGBA(px, py, color.NRGBA{v, v, v, 0xFF})
		}
	}
	return img
}
