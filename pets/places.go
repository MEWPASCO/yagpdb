package pets

import "image/color"

// The scenes pets live in. Everything is drawn on 80x43 pixels, the horizon is at 29.

type tone struct {
	sky   []color.NRGBA
	tint  color.NRGBA
	much  float64
	night bool
	glow  color.NRGBA // sun or moon
}

var (
	day     = tone{[]color.NRGBA{rgb(0x6FB7E8), rgb(0x8CCBF0), rgb(0xAEDDF5), rgb(0xD3EEF5)}, rgb(0xFFFFFF), 0, false, rgb(0xFFE27A)}
	evening = tone{[]color.NRGBA{rgb(0x5B4A8C), rgb(0x9A5C93), rgb(0xDD7F83), rgb(0xF8B681)}, rgb(0x8A3F78), .3, false, rgb(0xFFD08A)}
	night   = tone{[]color.NRGBA{rgb(0x14142E), rgb(0x1C1D40), rgb(0x272A55), rgb(0x343A6B)}, rgb(0x171A3F), .6, true, rgb(0xF3EFD2)}
)

func toneAt(hour int) tone {
	switch {
	case hour >= 21 || hour < 6:
		return night
	case hour >= 18 || hour < 8:
		return evening
	}
	return day
}

func (t tone) of(hex uint32) color.NRGBA { return mix(rgb(hex), t.tint, t.much) }

func (t tone) all(hexes map[rune]uint32) colors {
	out := colors{}
	for k, v := range hexes {
		out[k] = t.of(v)
	}
	return out
}

func (c *canvas) place(l look) {
	t := toneAt(l.Hour)
	switch l.Place {
	case "room":
		c.room(t, l)
	case "snow":
		c.garden(t, l.Season, true)
	case "beach":
		c.beach(t)
	case "space":
		c.space()
	case "graveyard":
		c.graveyard()
	case "market":
		c.market(t)
	case "underwater":
		c.underwater()
	case "cave":
		c.cave()
	case "stage":
		c.stage()
	case "clouds":
		c.cloudCastle(t)
	default:
		c.garden(t, l.Season, false)
	}
	if l.Place != "room" && l.Stage != Egg {
		c.bowl(sceneWidth/2-24, ground, l.Food, t)
	}
}

const sunArt = `
..###..
.#####.
#######
#######
#######
.#####.
..###..`

const moonArt = `
..###..
.###...
###....
###....
###...#
.#####.
..###..`

const cloudArt = `
....###.....
..######.##.
.##########.
############`

const treeArt = `
....ooooo....
..oo+++++oo..
.o++--+++++o.
o++--+++++++o
o++++++++o++o
o+++o++++++oo
.oo+++++ooo..
..ooooooo....
.....ww......
.....wW......
.....wW......
....wwWW.....`

const pineArt = `
.....s.....
....sso....
....s+o....
...ss++o...
..ss+++oo..
....s++o...
...ss+++o..
..ss++++oo.
.ss++++++oo
.....wW....
.....wW....`

const palmArt = `
...oo...oo...
..o++o.o++oo.
.o++++o++++o.
o++oo+++oo++o
o+o.o+wo..o+o
oo..o.ww...oo
......Ww.....
.....ww......
.....Ww......
....ww.......
....Ww.......
....ww.......
...wwww......`

const pumpkinArt = `
...g...
.oogoo.
o+o+o+o
o#+o+#o
o+###+o
.ooooo.`

// bands fills with flat colors, mixed a little where they meet.
func (c *canvas) bands(x, y, w, h int, all ...color.NRGBA) {
	for j := range h {
		for i := range w {
			k := j * len(all) / h
			if (i+j)%2 == 0 && k+1 < len(all) && (j+1)*len(all)/h > k {
				k++
			}
			c.set(x+i, y+j, all[k])
		}
	}
}

func (c *canvas) stars(x, y, w, h int) {
	for i := range w * h / 34 {
		c.set(x+(i*37+11)%w, y+(i*i*7+i*5)%h, rgb([]uint32{0xFFFFFF, 0x8E93C8}[i%2]))
	}
}

func (c *canvas) sky(x, y, w, h int, t tone, sx, sy int) {
	c.bands(x, y, w, h, t.sky...)
	art := sunArt
	if t.night {
		c.stars(x, y, w, h*3/4)
		art = moonArt
	}
	c.stamp(sx, sy, art, colors{'#': t.glow})
}

func (c *canvas) clouds(t tone) {
	if t.night {
		return
	}
	c.stamp(8, 5, cloudArt, colors{'#': t.of(0xFFFFFF)})
	c.stamp(c.w/2+2, 9, cloudArt, colors{'#': t.of(0xF4FAFF)})
	if c.w > 100 {
		c.stamp(c.w-45, 3, cloudArt, colors{'#': t.of(0xFFFFFF)})
	}
}

var hills = []int{0, 1, 2, 3, 3, 4, 4, 4, 3, 3, 2, 1, 1, 0, 0, 1, 2, 2, 3, 2}

func (c *canvas) hillside(t tone, far, g1, g2 uint32) {
	for x := range c.w {
		h := hills[x/4%len(hills)]
		c.rect(x, 26-h, 1, 4+h, t.of(far))
	}
	c.rect(0, 29, c.w, c.h-29, t.of(g1))
	c.bands(0, 34, c.w, c.h-34, t.of(g1), t.of(g2), t.of(g2))
}

func (c *canvas) garden(t tone, s season, snow bool) {
	c.sky(0, 0, c.w, 28, t, c.w-17, 4)
	c.clouds(t)
	if snow {
		c.hillside(t, 0xA9C6DC, 0xF4F9FF, 0xDCE9F6)
		for i, x := range []int{1, 13, c.w - 18, c.w - 9} {
			c.stamp(x, 19+i%2, pineArt, t.all(map[rune]uint32{'s': 0xFFFFFF, '+': 0x3F7D6B, 'o': 0x2C5D58, 'w': 0x7A5238, 'W': 0x553726}))
		}
		c.snowfall(t)
	} else {
		c.hillside(t, 0x7DB98E, 0x8FCB6B, 0x74B457)
		for x := 0; x < c.w; x += 5 {
			c.rect(x+1, 24, 1, 1, t.of(0xE9D3A8))
			c.rect(x+1, 25, 2, 6, t.of(0xE9D3A8))
		}
		c.rect(0, 26, c.w, 1, t.of(0xCDB083))
		c.rect(0, 28, c.w, 1, t.of(0xCDB083))
		leaves := map[rune]uint32{'+': 0x5FA84E, '-': 0x86C95F, 'o': 0x3E7A42, 'w': 0x8B5E3C, 'W': 0x64412B}
		switch s {
		case halloween:
			leaves['+'], leaves['-'], leaves['o'] = 0xD9793A, 0xF0A34A, 0x9C4A2C
		case easter:
			leaves['+'], leaves['-'], leaves['o'] = 0xF2A9C4, 0xFFD3E2, 0xC9708F
		}
		c.stamp(1, 20, treeArt, t.all(leaves))
		c.stamp(c.w-14, 19, treeArt, t.all(leaves))
		for i := range c.w * (c.h - 33) / 50 {
			x, y := (i*i*13+i*47+5)%c.w, 33+(i*i*7+i*11)%(c.h-34)
			for d, up := range []int{0, 1, 0} {
				c.set(x+d, y-up, t.of(0x5C9A48))
			}
		}
		for i, x := range []int{12, 27, 56, 62, 72, 5} {
			y, petal := 34+i*5%7, t.of([]uint32{0xF28CB1, 0xFFE066, 0xFFFFFF}[i%3])
			for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				c.set(x+d[0], y+d[1], petal)
			}
			c.set(x, y, t.of(0xE8973A))
		}
	}
	switch s {
	case christmas:
		c.lights(24)
	case halloween:
		c.pumpkin(17, 29, t)
		c.pumpkin(c.w-24, 30, t)
	}
}

func (c *canvas) snowfall(t tone) {
	for i := range c.w * c.h / 86 {
		c.set((i*29+7)%c.w, (i*i*11+i*3)%c.h, t.of(0xFFFFFF))
	}
}

// lights shine, whatever time it is.
func (c *canvas) lights(y int) {
	for x := range c.w {
		c.set(x, y+[]int{0, 1, 1, 2, 2, 2, 1, 1}[x%8], rgb(0x2E4A3A))
	}
	for i := 0; i*4 < c.w; i++ {
		c.rect(i*4+1, y+2+i%2, 1, 2, rgb([]uint32{0xFF5A5A, 0xFFD84A, 0x5AC8FF, 0x7CE07A}[i%4]))
	}
}

func (c *canvas) pumpkin(x, y int, t tone) {
	face := t.of(0x5A2A18)
	if t.much > 0 {
		face = rgb(0xFFD84A)
	}
	c.stamp(x, y, pumpkinArt, colors{'g': t.of(0x4E7A3A), 'o': t.of(0xD9691E), '+': t.of(0xF28A2E), '#': face})
}

const bowlArt = `
..ffff..
.kkkkkk.
bbbbbbbb
.BBBBBB.
.BBBBBB.`

func (c *canvas) bowl(x, y int, food float64, t tone) {
	pal := t.all(map[rune]uint32{'k': 0x3A2A40, 'b': 0x5D9BD6, 'B': 0x4179B4})
	if food >= low {
		pal['k'] = t.of(0x8A5434)
	}
	if food >= 60 {
		pal['f'] = t.of(0xA5673F)
	}
	c.stamp(x, y-5, bowlArt, pal)
}

func (c *canvas) room(t tone, l look) {
	outside := t
	t.much *= .75
	for x := range c.w {
		c.rect(x, 0, 1, 28, t.of([]uint32{0xE0BC96, 0xE8C9A6}[x/4%2]))
	}
	c.rect(0, 27, c.w, 2, t.of(0x9C6B48))
	c.rect(0, 29, c.w, 1, t.of(0x6F4931))
	for y := 30; y < c.h; y++ {
		line := t.of(0x9A6A45)
		if (y-30)%4 == 3 {
			c.rect(0, y, c.w, 1, line)
			continue
		}
		c.rect(0, y, c.w, 1, t.of(0xB98558))
		for x := (y - 30) / 4 * 9 % 20; x < c.w; x += 20 {
			c.set(x, y, line)
		}
	}
	// window
	frame := t.of(0x7A4F35)
	c.rect(7, 4, 21, 17, frame)
	c.sky(9, 6, 17, 13, outside, 18, 7)
	c.rect(17, 6, 1, 13, frame)
	c.rect(9, 12, 17, 1, frame)
	c.rect(6, 21, 23, 1, t.of(0x9C6B48))
	for _, x := range []int{6, 26} {
		c.rect(x, 3, 4, 15, t.of(0xC4577A))
		c.rect(x+2, 3, 1, 15, t.of(0xA64468))
	}
	c.rect(5, 2, 26, 1, t.of(0x5E3B28))
	// shelf
	c.rect(52, 13, 20, 2, frame)
	for i, v := range []uint32{0x4E86C6, 0xD9605A, 0xE6B84C, 0x63A56B, 0x8A63B8} {
		c.rect(54+i*2, 7+i%2, 2, 6-i%2, t.of(v))
	}
	c.stamp(66, 6, "..gg..\ng.gg.g\n.gggg.\n..gg..\n.pppp.\n.pppp.\n..pp..", t.all(map[rune]uint32{'g': 0x5FA84E, 'p': 0xC46E43}))
	// lamp
	c.rect(74, 19, 1, 14, t.of(0x5E3B28))
	c.rect(72, 33, 5, 1, t.of(0x5E3B28))
	lamp := t.of(0xF3DDA6)
	if t.much > 0 {
		lamp = rgb(0xFFE08A)
	}
	c.rect(72, 15, 5, 2, lamp)
	c.rect(71, 17, 7, 3, lamp)
	// rug
	for i, in := range []int{4, 1, 0, 0, 0, 0, 1, 4} {
		c.rect(17+in, 34+i, 46-2*in, 1, t.of(0x7C5BB0))
		if i > 0 && i < 7 {
			c.rect(20+in, 34+i, 40-2*in, 1, t.of(0x9C7BD0))
		}
	}
	for _, key := range l.Furniture {
		if art, ok := furnitureArt[key]; ok {
			c.stamp(art.x, art.y, art.art, t.all(art.pal))
		}
	}
	if has(l.Furniture, "lights") {
		c.lights(0)
	}
	if t.much > 0 { // the light of the lamp
		for y := range c.h {
			for x := range c.w {
				dx, dy := x-74, (y-18)*5/4
				if q := dx*dx + dy*dy; q < 150 || q < 330 && (x+y)%2 == 0 {
					c.shade(x, y, 1, 1, rgb(0xFFC870), .2)
				}
			}
		}
	}
	c.bowl(7, 41, l.Food, t)
}

func has(list []string, key string) bool {
	for _, s := range list {
		if s == key {
			return true
		}
	}
	return false
}

type decoration struct {
	x, y int
	art  string
	pal  map[rune]uint32
}

// Everything has its own spot, so all of it fits at the same time.
var furnitureArt = map[string]decoration{
	"poster": {36, 7, `
kkkkkkkkkkk
kssssssssmk
ksssssssmmk
kssssmsssmk
kksmmmsssmk
kmmmMMmssMk
kmMMMMMmMMk
kMMMMMMMMMk
kkkkkkkkkkk`, map[rune]uint32{'k': 0x4A3040, 's': 0xF7B28A, 'm': 0xB0689A, 'M': 0x6A4A8C}},
	"aquarium": {9, 23, `
kkkkkkkkkkkk
kwwwwwwwwwwk
kbbbobbbbbbk
kbbooobbbgbk
kbbbobbpbgbk
kgbbbbpppgbk
kgssssssssgk
kkkkkkkkkkkk
.hhhhhhhhhh.
.h........h.`, map[rune]uint32{'k': 0x3E4A60, 'w': 0xDDF4FF, 'b': 0x5DB4E0, 'o': 0xFF9A3C, 'p': 0xF07AA6, 'g': 0x4FA36A, 's': 0xEBD59A, 'h': 0x7A4F35}},
	"plant": {25, 18, `
...oo..oo..
.oo++oo++o.
o++oo++oo+o
oo.o++++ooo
.oo+oo+o...
o++o..o+oo.
oo..++..o+o
....++...oo
...pppp....
...pPPp....
...pPPp....
....PP.....`, map[rune]uint32{'o': 0x3E7A42, '+': 0x6CB857, 'p': 0xF0EDE4, 'P': 0xCFC8BA}},
	"console": {54, 19, `
kkkkkkkkkkkkk
kbbbbbbbbbbbk
kbybbbbbbbrbk
kbbbbbbbbbbbk
kbbwbbbbgbbbk
kggggggggggbk
kkkkkkkkkkkkk
......k......
hhhhhhhhhhhhh
hHHHhHHHhHHHh
hhhhhhhhhhhhh
h...........h`, map[rune]uint32{'k': 0x2E2A3C, 'b': 0x6FB7E8, 'y': 0xFFE066, 'r': 0xF28CB1, 'w': 0xFFFFFF, 'g': 0x62B45E, 'h': 0x8B5E3C, 'H': 0x64412B}},
	"cushion": {30, 37, `
..rrrrrrrrrrrrrrrrr..
.rRRRRRRRRRRRRRRRRRr.
rRRRRRRRRRRRRRRRRRRRr
.rrrrrrrrrrrrrrrrrrr.
..rrrrrrrrrrrrrrrrr..`, map[rune]uint32{'r': 0xD9A03A, 'R': 0xF5CE62}},
	"ball": {64, 35, `
.rrr.
rrwrr
bbwyy
bbwyy
.bwy.`, map[rune]uint32{'r': 0xE0606A, 'w': 0xFFFFFF, 'b': 0x4E86C6, 'y': 0xF2C14E}},
}

func (c *canvas) beach(t tone) {
	c.sky(0, 0, c.w, 24, t, 58, 5)
	c.clouds(t)
	c.bands(0, 23, c.w, 9, t.of(0x3F9ED0), t.of(0x4FB8DC), t.of(0x7AD3E4))
	for i := range 14 {
		c.rect((i*31+4)%c.w, 24+i*3%7, 3, 1, t.of(0xD5F3FA))
	}
	c.rect(0, 31, c.w, c.h-31, t.of(0xF3DDA2))
	for x := range c.w {
		c.rect(x, 30+[]int{0, 0, 1, 1, 1, 0}[x/3%6], 1, 1, t.of(0xFFFFFF))
	}
	c.bands(0, 36, c.w, c.h-36, t.of(0xF3DDA2), t.of(0xE6C886), t.of(0xE6C886))
	for i := range 22 {
		c.set((i*23+5)%c.w, 33+(i*7)%9, t.of(0xD2B06C))
	}
	c.stamp(3, 21, palmArt, t.all(map[rune]uint32{'o': 0x35803F, '+': 0x62B45E, 'w': 0xA9774A, 'W': 0x80552F}))
	c.stamp(62, 23, `
.....w.....
..rrwwwrr..
.rrrwwwrrr.
rrrwwwwwrrr
r..w.k.w..r
.....k.....
.....k.....
.....k.....
.....k.....
.....k.....
.....k.....`, t.all(map[rune]uint32{'r': 0xE0606A, 'w': 0xFFF6E8, 'k': 0x8B5E3C}))
	c.stamp(58, 38, "..o..\nooooo\n.ooo.\n.o.o.", t.all(map[rune]uint32{'o': 0xF0854A}))
}

func (c *canvas) space() {
	c.bands(0, 0, c.w, c.h, rgb(0x0E0B22), rgb(0x1A1238), rgb(0x2B1A52), rgb(0x40246A))
	c.stars(0, 0, c.w, 30)
	c.stamp(8, 5, `
.....bbbb.....
...bbBBbbbb...
..bBBBBbbbbb..
..bbBBbbbggb.r
..bbbbbbggggrr
.rrrbbbbbgrrr.
rrrrrrrrrrrb..
.rrrrrrbbbb...
...bbbbbbb....
.....bbb......`, colors{'b': rgb(0xE08A6A), 'B': rgb(0xF5B48C), 'g': rgb(0xC26A5A), 'r': rgb(0xF3DDA6)})
	c.stamp(58, 4, `
.....eee....
...eegggee..
..eeegggeee.
..eggeeeeee.
..egggeegge.
..eeggeeggg.
...eeeeegg..
.....eee....`, colors{'e': rgb(0x4E9AD6), 'g': rgb(0x62B45E)})
	for x := range c.w {
		y := 31 - []int{0, 0, 1, 1, 2, 2, 2, 1, 1, 0}[x/4%10]
		c.rect(x, y, 1, c.h-y, rgb(0xB9B4CC))
	}
	c.bands(0, 35, c.w, c.h-35, rgb(0xB9B4CC), rgb(0x9C96B4), rgb(0x9C96B4))
	for _, p := range [][3]int{{4, 35, 9}, {60, 33, 7}, {68, 38, 10}, {24, 32, 5}} {
		c.rect(p[0]+1, p[1], p[2]-2, 1, rgb(0x7E7898))
		c.rect(p[0], p[1]+1, p[2], 1, rgb(0x8A84A4))
		c.rect(p[0]+1, p[1]+2, p[2]-2, 1, rgb(0xD0CCE0))
	}
	c.stamp(63, 18, `
....r....
...rrr...
..wwwww..
..wbbbw..
..wbBbw..
..wbbbw..
..wwwww..
..wwwww..
.rwwwwwr.
rrwwwwwrr
rr.ooo.rr
r...y...r`, colors{'r': rgb(0xE0606A), 'w': rgb(0xF4F4FA), 'b': rgb(0x4E86C6), 'B': rgb(0xBFE4FF), 'o': rgb(0x6A6680), 'y': rgb(0xFFD84A)})
}

func (c *canvas) graveyard() {
	c.bands(0, 0, c.w, 28, rgb(0x1E1233), rgb(0x3A1F52), rgb(0x6A2F5E), rgb(0xB0563F))
	c.stars(0, 0, c.w, 12)
	c.stamp(60, 3, "...#####...\n.#########.\n.#########.\n###########\n###########\n###########\n###########\n.#########.\n.#########.\n...#####...", colors{'#': rgb(0xFFC870)})
	bat := "#...#...#\n##.###.##\n#########\n#..###..#\n....#...."
	c.stamp(24, 5, bat, colors{'#': rgb(0x120B1E)})
	c.stamp(44, 10, bat, colors{'#': rgb(0x120B1E)})
	c.hillside(night, 0x4A3560, 0x5C6E4A, 0x47583C)
	c.stamp(5, 12, `
..k.....k...
..k..k..k.k.
k.kk.k.kk.k.
kk.kkk.k.kk.
.kk.kkkkkk..
...kkkk.....
....kkk..k..
....kkkkkk..
....kkk.....
....kkk.....
....kkk.....
....kkk.....
....kkk.....
....kkkk....
...kkkkkk...
..kkk.kkkk..`, colors{'k': rgb(0x1B1026)})
	stone := "..ggggg..\n.gGGGGGg.\ngGGGGGGGg\ngGkkkkkGg\ngGGGGGGGg\ngGGkkkGGg\ngGGGGGGGg\ngGGGGGGGg\ngGGGGGGGg"
	pal := colors{'g': rgb(0x57536C), 'G': rgb(0x7D7894), 'k': rgb(0x4A465E)}
	c.stamp(52, 21, stone, pal)
	c.stamp(68, 24, stone, pal)
	c.pumpkin(60, 34, night)
	c.pumpkin(1, 35, night)
}

func (c *canvas) market(t tone) {
	c.sky(0, 0, c.w, 28, t, 40, 4)
	c.hillside(t, 0xA9C6DC, 0xF4F9FF, 0xDCE9F6)
	// the big tree
	for i := range 22 {
		w := []int{1, 3, 5, 7, 5, 7, 9, 11, 9, 11, 13, 15, 13, 15, 17, 19, 17, 19, 21, 21, 3, 3}[i]
		green := uint32(0x3F7D5B)
		if i%4 == 3 {
			green = 0x2F6248
		}
		if i >= 20 {
			green = 0x7A5238
		}
		c.rect(13-w/2, 10+i, w, 1, t.of(green))
	}
	for i := range 16 {
		y := 3 + i*5%17
		x := 13 + (i*7)%(y+1) - y/2
		c.set(x, 10+y, rgb([]uint32{0xFF5A5A, 0xFFD84A, 0x5AC8FF, 0xF4F4FA}[i%4]))
	}
	c.stamp(11, 6, "..y..\nyyyyy\n.yyy.\n.y.y.", colors{'y': rgb(0xFFE066)})
	// the stall
	for i := range 24 {
		c.rect(53+i, 14, 1, 5, t.of([]uint32{0xD2505C, 0xFFF6E8}[i/3%2]))
		c.rect(53+i, 19, 1, 1+i/3%2, t.of([]uint32{0xD2505C, 0xFFF6E8}[i/3%2]))
	}
	c.rect(52, 13, 26, 1, t.of(0xFFFFFF))
	c.rect(54, 20, 2, 13, t.of(0x7A5238))
	c.rect(74, 20, 2, 13, t.of(0x7A5238))
	c.rect(56, 21, 18, 6, mix(rgb(0xFFD08A), t.tint, .1))
	c.rect(54, 27, 22, 6, t.of(0x9C6B48))
	c.rect(54, 27, 22, 1, t.of(0xC99365))
	for i, v := range []uint32{0xD2505C, 0x62B45E, 0x4E86C6, 0xF2C14E} {
		c.rect(57+i*4, 24, 3, 3, rgb(v))
		c.rect(58+i*4, 23, 1, 4, rgb(0xFFF6E8))
	}
	c.lights(1)
	c.snowfall(t)
}

func (c *canvas) pawPrints() {
	for i := range 5 {
		c.stamp(30+i*9, 37-i*2+i%2*3, "o.o.o\n.....\n.ooo.\nooooo", colors{'o': rgb(0x3A2A40)})
	}
}

// Clothes. The art hangs from the top of the head, the eyes or the neck.

const (
	onHead = iota
	onEyes
	onNeck
)

type wearable struct {
	on, dx, dy int // from the middle of the face
	art        string
	pal        colors
}

var clothes = map[string]wearable{
	"bow":     {onHead, 1, -2, "rr.rr\nrrRrr\nrr.rr", colors{'r': rgb(0xF0587C), 'R': rgb(0xB83458)}},
	"scarf":   {onNeck, -4, -1, ".rrrrrrr.\n.wwrrrww.\n..rrr....\n..rww....", colors{'r': rgb(0xD2505C), 'w': rgb(0xFFF1E0)}},
	"glasses": {onEyes, -5, 0, "kkkkkkkkkkk\n.kwkk.kwkk.\n..kk...kk..", colors{'k': rgb(0x17131F), 'w': rgb(0x8FA3C8)}},
	"hat":     {onHead, -2, -6, "..w..\n..p..\n..y..\n.ppp.\n.yyy.\nppppp", colors{'p': rgb(0x9470DC), 'y': rgb(0xFFD84A), 'w': rgb(0xFFFFFF)}},
	"crown":   {onHead, -3, -3, "y..y..y\nyy.y.yy\nyyyyyyy\nyrybyry", colors{'y': rgb(0xFFCB3D), 'r': rgb(0xE0445A), 'b': rgb(0x4E86C6)}},
	"flower":  {onHead, 1, -2, ".p.p.\nppypp\n.p.p.", colors{'p': rgb(0xFFFFFF), 'y': rgb(0xFFC83D)}},
	"tophat":  {onHead, -4, -5, "..kkkkk..\n..kkkkk..\n..kkkkk..\n..rrrrr..\nkkkkkkkkk", colors{'k': rgb(0x2A2636), 'r': rgb(0xD2505C)}},
	"wizard":  {onHead, -4, -7, ".....bb..\n....bb...\n...bbb...\n...byb...\n..bbbbb..\n..bbbyb..\nbbbbbbbbb", colors{'b': rgb(0x4A52B8), 'y': rgb(0xFFE066)}},
	"halo":    {onHead, -3, -5, ".yyyyy.\ny.....y\n.yyyyy.", colors{'y': rgb(0xFFE27A)}},
	"santa":   {onHead, -4, -5, "...rrr...\n..rrrrr..\n.rrrrrrr.\n.rrrrrrww\nwwwwwwwww", colors{'r': rgb(0xD23A48), 'w': rgb(0xFFFFFF)}},
	"witch":   {onHead, -5, -7, "......kk...\n.....kk....\n....kkk....\n....kkkk...\n...kkkkk...\n...ooyoo...\nkkkkkkkkkkk", colors{'k': rgb(0x2E2440), 'o': rgb(0xF28A2E), 'y': rgb(0xFFE066)}},
	"chef":    {onHead, -4, -5, ".www.www.\nwwwwwwwww\nwwwwwwwww\n.wwwwwww.\n.sssssss.", colors{'w': rgb(0xFFFFFF), 's': rgb(0xC9D2E0)}},
	"cap":     {onHead, -4, -2, "..rrrrr..\n.rrrwrrr.\nrrrrrrrrrbbb", colors{'r': rgb(0x4E86C6), 'w': rgb(0xFFFFFF), 'b': rgb(0x35639A)}},
	"phones":  {onHead, -6, -1, "..kkkkkkkkk..\n.k.........k.\nkk.........kk\nrr.........rr\nrr.........rr\nrr.........rr", colors{'k': rgb(0x2A2636), 'r': rgb(0xF0587C)}},
	"antenna": {onHead, -4, -5, "gg.....gg\ngg.....gg\n.k.....k.\n..k...k..\n..kkkkk..", colors{'g': rgb(0x8CF05A), 'k': rgb(0x3E7A42)}},
	"medal":   {onNeck, -2, -1, "b...r\n.b.r.\n.yyy.\n.yYy.\n.yyy.", colors{'b': rgb(0x4E86C6), 'r': rgb(0xD2505C), 'y': rgb(0xFFCB3D), 'Y': rgb(0xFFF3B0)}},
	"laurel":  {onHead, -5, -2, "g..g...g..g\nGg.gG.Gg.gG\n.GgGgyGgGg.", colors{'g': rgb(0x7CD06A), 'G': rgb(0x3F8F4A), 'y': rgb(0xFFCB3D)}},
	"star":    {onHead, -3, -5, "...y...\n...y...\nyyyyyyy\n.yyyyy.\n..yyy..\n.yy.yy.", colors{'y': rgb(0xFFE066)}},
	"ears":    {onHead, -3, -5, "ww...ww\nwp...pw\nwp...pw\nwp...pw\nbbbbbbb", colors{'w': rgb(0xFFFFFF), 'p': rgb(0xFFB0C8), 'b': rgb(0x8FD0B0)}},
}

func (c *canvas) wear(key string, x, top, eyes, neck int, asleep bool) {
	w, ok := clothes[key]
	if !ok {
		return
	}
	y := []int{top, eyes, neck}[w.on]
	if asleep && w.on == onNeck {
		return // it lies on it
	}
	c.stamp(x+w.dx, y+w.dy, w.art, w.pal)
}
