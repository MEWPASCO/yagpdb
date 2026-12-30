package pets

import (
	"image/color"
	"strings"
)

// Patterns in the fur, shiny pets and the picture of the collection.

// marked changes one pixel of a pet. dx is from the middle, y from the top of the art.
func (l look) marked(v color.NRGBA, b byte, dx, y int, art sprite, height int) color.NRGBA {
	if strings.IndexByte("#ewtq", b) >= 0 {
		return v
	}
	if l.Shiny && b == '+' {
		v = mix(v, rgb(0xFFF6D8), .28)
	}
	if l.Pattern == "" {
		return v
	}
	far := max(dx, -dx)
	dark := light(v) < 125
	other := mix(v, rgb(0x1E1024), .42)
	if dark {
		other = mix(v, rgb(0xFFFFFF), .5)
	}
	on := false
	switch l.Pattern {
	case "spots":
		on = b == '+' && ((dx+40)/2*3+y/2*5)%7 == 0
	case "stripes":
		on = b == '+' && y%2 == 0 && far >= 2
	case "socks":
		other = rgb(0xFFFFFF)
		if !dark && v.R > 225 && v.G > 225 {
			other = rgb(0x5A5068)
		}
		on = y >= height-4 && b != 'y'
	case "mask":
		on = b == '+' && y >= art.eyes-1 && y <= art.eyes+2 && far >= 2
	case "star":
		other = rgb(0xFFE27A)
		if v.R > 215 && v.G > 170 { // on yellow and white fur
			other = rgb(0xE0703A)
		}
		on = y == art.eyes-2 && far <= 1 || far == 0 && (y == art.eyes-3 || y == art.eyes-1)
	case "heart":
		other = rgb(0xF0406E)
		if v.R > 200 && v.G < 130 {
			other = rgb(0xFFFFFF)
		}
		switch y - art.neck {
		case 1:
			on = far == 1
		case 2:
			on = far <= 1
		case 3:
			on = far == 0
		}
	}
	if on {
		return other
	}
	return v
}

// sparkle is around shiny pets.
func (c *canvas) sparkle(x, top, feet int) {
	h := feet - top
	for i, p := range [][2]int{{-10, h / 5}, {11, h / 3}, {-11, h * 3 / 4}, {8, -2}} {
		c.set(x+p[0], top+p[1], rgb(0xFFFFFF))
		if i%2 == 0 {
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				c.set(x+p[0]+d[0], top+p[1]+d[1], rgb(0xFFE27A))
			}
		}
	}
}

func paintDex(mine things) *canvas {
	const cols, w, h = 4, 32, 34
	c := newCanvas(cols*w, (len(kinds)+cols-1)/cols*h, 5)
	c.rect(0, 0, c.w, c.h, rgb(0x2B2840))
	for i, k := range kinds {
		x, y := i%cols*w, i/cols*h
		c.rect(x+1, y+1, w-2, h-2, rgb(0x3D3958))
		t := newCanvas(w, h, 1)
		l := look{Kind: k.Key, Color: k.Color, Stage: Kid, Mood: Happy, Shiny: mine.dexHas(k.Key, "shiny")}
		had := mine[hadKey+k.Key] > 0
		if !had {
			l.Mood, l.Shiny = Fine, false
		}
		t.pet(w/2-1, h-7, l)
		for py := range h {
			for px := range w {
				v := t.img.NRGBAAt(px, py)
				if v.A == 0 {
					continue
				}
				if !had { // only the shape, so there is something to guess
					v = rgb(0x1C1A2B)
				}
				c.set(x+px, y+py, v)
			}
		}
		for j := range len(patterns) + 1 {
			v := rgb(0x232036)
			if j == len(patterns) {
				if mine.dexHas(k.Key, "shiny") {
					v = rgb(0xFFD84A)
				}
			} else if mine.dexHas(k.Key, patterns[j].Key) {
				v = rgb(0x8AD0F8)
			}
			c.rect(x+3+j*4, y+h-5, 2, 2, v)
		}
	}
	return c
}

// calm takes the background back, most of all behind the pet, so that nobody has to search for it.
func (c *canvas) calm(x int) {
	var sum [3]int
	for i := 0; i < len(c.img.Pix); i += 4 {
		for j := range sum {
			sum[j] += int(c.img.Pix[i+j])
		}
	}
	n := c.w * c.h
	// bright places also get darker, or light fur gets lost in them
	haze := color.NRGBA{uint8(sum[0] / n), uint8(sum[1] / n), uint8(sum[2] / n), 255}
	dim := min(max((light(haze)-95)/75, 0), 1)
	for py := range c.h {
		for px := range c.w {
			dx, dy := px-x, (py-c.h+13)*5/4
			much, dark := .22, .23*dim
			if d := dx*dx + dy*dy; d < 290 || d < 420 && (px+py)%2 == 0 {
				much, dark = .3, .26*dim
			}
			c.shade(px, py, 1, 1, haze, much)
			c.shade(px, py, 1, 1, rgb(0x24304E), dark)
		}
	}
}

// rim is a thin light line around a pet, like on a sticker.
func (c *canvas) rim(left, top int, grid [][]byte) {
	at := func(x, y int) bool {
		return y >= 0 && y < len(grid) && x >= 0 && x < len(grid[y]) && grid[y][x] != '.'
	}
	for y := -1; y < len(grid); y++ {
		for x := -1; x <= len(grid[0]); x++ {
			between := (at(x-1, y) || at(x-2, y) || at(x-3, y)) && (at(x+1, y) || at(x+2, y) || at(x+3, y)) // body and tail
			if !at(x, y) && !between && (at(x-1, y) || at(x+1, y) || at(x, y-1) || at(x, y+1)) {
				c.shade(left+x, top+y, 1, 1, rgb(0xFFF8E8), .8)
			}
		}
	}
}
