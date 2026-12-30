package pets

import (
	"image/color"
	"math"
	"slices"
)

// Places that have to be earned, and the strange things potions and tricks do.

func (c *canvas) underwater() {
	c.bands(0, 0, c.w, c.h, rgb(0x4FB8DC), rgb(0x3A94C8), rgb(0x2C6FA8), rgb(0x23528A), rgb(0x1D3F70))
	for _, x := range []int{12, 34, 58} { // light from above
		for y := range 26 {
			c.shade(x-y/2, y, 5, 1, rgb(0xFFFFFF), .13)
		}
	}
	c.bands(0, 34, c.w, c.h-34, rgb(0xE6D29A), rgb(0xCDB47A), rgb(0xCDB47A))
	for _, w := range [][2]int{{3, 14}, {8, 9}, {70, 16}, {75, 11}, {26, 6}} { // seaweed
		for i := range w[1] {
			c.rect(w[0]+[]int{0, 1, 1, 0}[i%4], 35-i, 2, 1, []color.NRGBA{rgb(0x3F9A6A), rgb(0x57B87C)}[i%2])
		}
	}
	coral := "p...p.p\npp.pp.p\n.p.p.pp\n.ppppp.\n..ppp..\n...p..."
	c.stamp(14, 30, coral, colors{'p': rgb(0xF07AA6)})
	c.stamp(58, 31, coral, colors{'p': rgb(0xFF9A5C)})
	for i, p := range [][2]int{{22, 8}, {60, 6}, {48, 14}, {10, 17}, {66, 20}} {
		c.fish(p[0], p[1], []uint32{0xFF9A3C, 0xFFE066, 0xF07AA6, 0x9BE0FF, 0xB08CF0}[i])
	}
	for i := range 14 {
		c.set((i*i*7+i*19+4)%c.w, (i*11+3)%30, rgb(0xD5F3FA))
	}
	c.stamp(66, 35, ".hhhhhhh.\nhHHHHHHHh\nhhhhyhhhh\nhHHHHHHHh\nhhhhhhhhh", colors{'h': rgb(0x7A4F35), 'H': rgb(0xA9774A), 'y': rgb(0xFFD84A)})
}

func (c *canvas) fish(x, y int, hex uint32) {
	v := rgb(hex)
	c.stamp(x, y, "s..sss.\nssssssk\ndddddds\ns..ddd.", colors{'s': v, 'd': mix(v, rgb(0x1D3F70), .25), 'k': rgb(0x17131F)})
}

func (c *canvas) cave() {
	c.bands(0, 0, c.w, c.h, rgb(0x1C1630), rgb(0x2A2145), rgb(0x382C5A))
	for x := range c.w { // the ceiling and its stones
		h := 3 + []int{0, 1, 2, 5, 8, 5, 2, 1, 0, 1, 3, 1}[x%12] + x*x%3
		c.rect(x, 0, 1, h, rgb(0x120D20))
	}
	c.rect(0, 33, c.w, c.h-33, rgb(0x4A3E6E))
	c.bands(0, 35, c.w, c.h-35, rgb(0x4A3E6E), rgb(0x3A3058), rgb(0x3A3058))
	crystal := `
...l....
..lll...
..lmm..l
l.lmm.ll
lllmd.lm
lmlmd.lm
lmlmdllm
lmdmdlmd
lmdmdlmd`
	for i, p := range [][2]int{{3, 25}, {14, 27}, {58, 26}, {69, 24}, {25, 22}, {48, 21}} {
		v := rgb([]uint32{0x5CE0E8, 0xB06CF0, 0xF07AC0, 0x6CA0FF, 0x7CF0A0, 0xFFD06A}[i])
		for y := p[1] - 3; y < p[1]+11; y++ {
			for x := p[0] - 4; x < p[0]+12; x++ {
				if (x+y)%2 == 0 {
					c.shade(x, y, 1, 1, v, .18)
				}
			}
		}
		c.stamp(p[0], p[1], crystal, colors{'l': mix(v, rgb(0xFFFFFF), .55), 'm': v, 'd': mix(v, rgb(0x1C1630), .4)})
	}
}

func (c *canvas) stage() {
	c.bands(0, 0, c.w, 31, rgb(0x1A1030), rgb(0x2C1748), rgb(0x3E1F60))
	for i, x := range []int{14, 40, 66} { // spotlights
		v := rgb([]uint32{0xFF6BB5, 0xFFE27A, 0x6BD5FF}[i])
		for y := 2; y < 38; y++ {
			c.shade(x-y/4+(40-x)*y/60, y, 3+y/2, 1, v, .22)
		}
		c.rect(x-1, 0, 5, 2, rgb(0x17131F))
	}
	for _, x := range []int{0, c.w - 9} {
		for i := range 9 {
			c.rect(x+i, 0, 1, 33, rgb([]uint32{0xB02A48, 0xD23A58, 0x8E1E38}[i%3]))
		}
	}
	c.bands(0, 32, c.w, c.h-32, rgb(0xA9774A), rgb(0x8B5E3C), rgb(0x8B5E3C))
	c.rect(0, 31, c.w, 1, rgb(0xD9A871))
	for x := 2; x < c.w; x += 5 {
		c.rect(x, 42, 2, 1, rgb(0xFFE066))
	}
	speaker := "kkkkkkk\nkggggGk\nkgkkkgk\nkgkwkgk\nkgkkkgk\nkgggggk\nkkkkkkk"
	pal := colors{'k': rgb(0x17131F), 'g': rgb(0x4A465E), 'G': rgb(0xFF5A5A), 'w': rgb(0x8A84A4)}
	c.stamp(11, 26, speaker, pal)
	c.stamp(62, 26, speaker, pal)
	c.disco()
}

func (c *canvas) cloudCastle(t tone) {
	c.sky(0, 0, c.w, c.h, t, 7, 5)
	for i := range 6 { // rainbow
		for x := range c.w {
			dx := float64(x-40) / 1.5
			if r := float64(29-i) * float64(29-i); r > dx*dx {
				y := 34 - int(math.Sqrt(r-dx*dx))
				c.shade(x, y, 1, 1, rainbow(float64(i)/6), .75)
			}
		}
	}
	c.stamp(55, 8, `
...r.......r...
..rrr..r..rrr..
.rrrrr.r.rrrrr.
..www.rrr.www..
..wkw.www.wkw..
..www.www.www..
..wwwwwwwwwww..
..wwwkwwwkwww..
..wwwwwwwwwww..
..wwwwkkkwwww..
..wwwwkkkwwww..
..wwwwkkkwwww..`, t.all(map[rune]uint32{'r': 0xF07AA6, 'w': 0xFFF6FA, 'k': 0x9C7BD0}))
	for x := range c.w {
		bump := []int{0, 1, 2, 3, 3, 3, 2, 1}[x%8]
		if x > 50 && x < 74 {
			c.rect(x, 20-bump/2, 1, 5, t.of(0xFFFFFF))
		}
		c.rect(x, 33-bump, 1, c.h, t.of(0xFFFFFF))
		c.rect(x, 38-[]int{2, 1, 0, 0, 0, 1, 2, 3}[x%8], 1, c.h, t.of(0xE4ECFA))
	}
}

// disco works in every place.
func (c *canvas) disco() {
	c.rect(39, 0, 1, 5, rgb(0x8A84A4))
	for y := range 9 {
		for x := range 9 {
			if (x-4)*(x-4)+(y-4)*(y-4) <= 18 {
				c.set(35+x, 4+y, rgb([]uint32{0xE8ECF8, 0xFF8AC8, 0x8AD8FF, 0xFFE98A, 0xB8A8FF}[(x*3+y*2)%5]))
			}
		}
	}
	for i := range 26 {
		x, y := (i*i*13+i*29+3)%c.w, (i*17+6)%c.h
		if y < 4 || x > 33 && x < 46 && y < 14 {
			continue
		}
		c.shade(x, y, 2, 2, rgb([]uint32{0xFF4FA3, 0x4FD0FF, 0xFFE34F, 0x7CFF6B, 0xB46BFF}[i%5]), .65)
	}
	note := "..kk\n..k.\n..k.\nkkk.\nkkk."
	c.stamp(24, 14, note, colors{'k': rgb(0xFFFFFF)})
	c.stamp(53, 11, note, colors{'k': rgb(0xFFFFFF)})
}

// effect draws a pet, changed by a potion or a trick.
func (c *canvas) effect(x, y int, l look) {
	switch l.Effect {
	case "", "disco":
		c.pet(x, y, l)
		return
	case "clone":
		for _, d := range []int{-20, 20} {
			c.pet(x+d, y-3, l)
		}
		c.pet(x, y, l)
		return
	}
	if l.Effect == "side" { // rolling around on the floor
		l.Mood = Asleep
	}
	const w, h, mid = 48, 36, 22
	t := newCanvas(w, h, 1)
	t.pet(mid, h-2, l)
	full := func(i, j int) bool { return t.img.NRGBAAt(i, j).A > 0 }
	top := 0
	for ; top < h-2 && !slices.ContainsFunc(t.img.Pix[top*t.img.Stride:][:t.img.Stride], func(b uint8) bool { return b > 0 }); top++ {
	}

	switch l.Effect {
	case "invisible":
	case "fly", "jump":
		c.shadow(x-4, y, 8)
	case "giant":
		c.shadow(x-13, y, 26)
	default:
		c.shadow(x-7, y, 14)
	}
	at := func(i, j int) (int, int) { // where a pixel goes
		dx, dy := i-mid, j-(h-2) // from the feet
		switch l.Effect {
		case "giant":
			return x + dx*2, y + dy*2
		case "upside":
			return x + dx, y - (j - top) - 1
		case "mirror":
			return x - dx, y + dy
		case "fly":
			return x + dx, y + dy - 10
		case "jump":
			return x + dx, y + dy - 8
		case "ghost":
			return x + dx, y + dy - 4
		}
		return x + dx, y + dy
	}
	size := 1
	if l.Effect == "giant" {
		size = 2
	}
	for j := max(top-1, 0); j < h-2; j++ {
		for i := range w {
			px, py := at(i, j)
			if !full(i, j) {
				// the light line around it, as everywhere
				if l.Effect != "ghost" && l.Effect != "invisible" && (full(i-1, j) || full(i+1, j) || full(i, j-1) || full(i, j+1)) {
					c.shade(px, py, size, size, rgb(0xFFF8E8), .8)
				}
				continue
			}
			v := t.img.NRGBAAt(i, j)
			switch l.Effect {
			case "ghost":
				c.shade(px, py, 1, 1, mix(v, rgb(0xDDF0FF), .5), .55)
			case "invisible":
				if l.eyesOnly(j, t, i) {
					c.set(px, py, rgb(0x17131F))
				}
			case "rainbow":
				if light(v) > 60 {
					v = mix(rainbow(float64((j-top+i)%18)/18), v, .3)
				}
				c.set(px, py, v)
			default:
				c.rect(px, py, size, size, v)
			}
		}
	}
	white := colors{'w': rgb(0xFFFFFF)}
	switch l.Effect {
	case "jump":
		c.stamp(x-6, y-6, "w...w...w\nw...w...w\n....w....", white)
	case "side":
		c.stamp(x-13, y-14, "..www\n.w...\nw....\nw....", white)
		c.stamp(x+13, y-14, "www..\n...w.\n....w\n....w", white)
	}
}

// eyesOnly finds the dark pixels inside of the face: everything else is invisible.
func (l look) eyesOnly(j int, t *canvas, i int) bool {
	art := artFor(l.Kind, l.Stage, l.Mood)
	row := j - (t.h - 2 - len(art.rows))
	return row >= 0 && row < len(art.rows) && i-22+art.mid >= 0 && i-22+art.mid < len(art.rows[row]) && art.rows[row][i-22+art.mid] == 'e'
}

const rodArt = `
.........kk
.......kk.l
.....kk...l
...kk.....l
.kk.......l
k.........l
..........l`

// paintCatch shows a pet with what it just pulled out of the water.
func paintCatch(l look, f *Fish) *canvas {
	l.Place, l.Effect = "beach", ""
	c := newCanvas(sceneWidth, sceneHeight, pixel)
	c.beach(toneAt(l.Hour))
	c.calm(30)
	c.pet(30, ground, l)
	c.stamp(37, 23, rodArt, colors{'k': rgb(0x6A4631), 'l': rgb(0xE8ECF8)})
	if f.junk {
		c.stamp(45, 30, ".bbb..\n.bbb..\n.bbbb.\n.bbbbb\n.sssss", colors{'b': rgb(0x7A5238), 's': rgb(0x3A2A40)})
	} else {
		c.fish(44, 30, f.color)
	}
	for _, p := range [][2]int{{42, 29}, {53, 29}, {42, 34}, {53, 34}} {
		c.set(p[0], p[1], rgb(0xFFFFFF))
	}
	return c
}
