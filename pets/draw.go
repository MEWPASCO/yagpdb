package pets

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"
)

// Kind is an animal.
type Kind struct {
	Key, Name, Emoji string
	Color            string // its natural color
	Goal             string // what has to be reached first, "" = for everybody
}

var kinds = []Kind{
	{"dog", "Dog", "🐶", "gold", ""},
	{"cat", "Cat", "🐱", "black", ""},
	{"wolf", "Wolf", "🐺", "grey", ""},
	{"fox", "Fox", "🦊", "orange", ""},
	{"bunny", "Bunny", "🐰", "white", ""},
	{"dragon", "Dragon", "🐲", "green", ""},
	{"penguin", "Penguin", "🐧", "blue", ""},
	{"duck", "Duck", "🦆", "gold", "butterfly"},
	{"owl", "Owl", "🦉", "brown", "grownup"},
	{"axolotl", "Axolotl", "🦎", "pink", "aquarium"},
	{"robot", "Robot", "🤖", "grey", "champion"},
	{"unicorn", "Unicorn", "🦄", "white", "month"},
}

// Color is a fur color. The special ones fade from top to bottom and have to be found.
type Color struct {
	Key, Name          string
	top, bottom, light color.NRGBA
	Special            bool
	Season             season
	Goal               string // reached with a goal, not found
}

func plain(key, name string, fur, light uint32) Color {
	return Color{Key: key, Name: name, top: rgb(fur), bottom: rgb(fur), light: rgb(light)}
}

func fade(key, name string, top, bottom, light uint32, s season) Color {
	return Color{Key: key, Name: name, top: rgb(top), bottom: rgb(bottom), light: rgb(light), Special: true, Season: s}
}

func reward(key, name string, top, bottom, light uint32, goal string) Color {
	c := fade(key, name, top, bottom, light, always)
	c.Goal = goal
	return c
}

var furColors = []Color{
	plain("grey", "Grey", 0x8E98A6, 0xF1EEE8),
	plain("white", "White", 0xF6F4F2, 0xFFDDE2),
	plain("black", "Black", 0x4F4A5E, 0xA69FB6),
	plain("brown", "Brown", 0xA06A45, 0xF0D6B4),
	plain("orange", "Orange", 0xE8843A, 0xFFEBD0),
	plain("gold", "Gold", 0xEDBE5A, 0xFFF3D2),
	plain("pink", "Pink", 0xF19BBE, 0xFFE6EE),
	plain("red", "Red", 0xD2505C, 0xFFD9D0),
	plain("green", "Green", 0x62B45E, 0xDDEB9E),
	plain("blue", "Blue", 0x4F7FCB, 0xF8F6EE),
	plain("purple", "Purple", 0x9470DC, 0xE6DAFF),
	fade("ocean", "Ocean", 0x1FA58C, 0x1B4F96, 0x7FD6D0, always),
	fade("sunset", "Sunset", 0xFFC45E, 0xD0487E, 0xFFE9B8, always),
	fade("galaxy", "Galaxy", 0xE07BD0, 0x5A46C8, 0xF3C4F0, always),
	fade("candy", "Candy cane", 0xE0445A, 0xFFF1F1, 0xFFFFFF, christmas),
	fade("pumpkin", "Pumpkin", 0xF28A2E, 0x5B3A78, 0xFFD58A, halloween),
	fade("blossom", "Blossom", 0xFFB3D1, 0x9ADBA8, 0xFFF6FA, easter),
	reward("aurora", "Aurora", 0x5AF0B0, 0x7A5AE0, 0xD8FFF0, "heart"),
	reward("ice", "Ice", 0xE8FBFF, 0x7CC4EE, 0xFFFFFF, "busy"),
	reward("slime", "Slime", 0xB8F04A, 0x3FA05A, 0xEEFFC0, "alchemist"),
	reward("lava", "Lava", 0x4A2028, 0xFF6A2A, 0xFFD84A, "racer"),
	reward("golden", "Pure gold", 0xFFE88A, 0xD99A1E, 0xFFFBE0, "rich"),
	reward("shadow", "Shadow", 0x3A3550, 0x15121F, 0x8C5BE0, "nightowl"),
	reward("retro", "Retro", 0x9BBC0F, 0x306230, 0xCADC5A, "oldschool"),
	reward("rainbow", "Rainbow", 0xFF5A5A, 0x8A5AFF, 0xFFFFFF, "collector"),
}

const (
	pixel       = 8 // how big one pixel of the art is in the picture
	sceneWidth  = 80
	sceneHeight = 43
	ground      = 40 // where the feet are
)

type look struct {
	Kind, Color, Item string
	Place             string
	Furniture         []string
	Season            season
	Stage             Stage
	Mood              Mood
	Hour              int // 0 to 23, for the sky
	Food              float64
	Hatching          float64 // 0 to 1, for the cracks in the egg
	Away              bool    // on a walk
	Effect            string  // of a potion or a trick
	Pattern           string
	Shiny             bool
}

// paint draws the pet where it lives, and maybe a friend next to it.
func paint(l look, guests ...look) *canvas {
	c := newCanvas(sceneWidth, sceneHeight, pixel)
	c.place(l)
	c.calm(sceneWidth / 2)
	if l.Effect == "disco" {
		c.disco()
	}
	if l.Away {
		c.pawPrints()
		return c
	}
	x := sceneWidth / 2
	if len(guests) > 0 {
		x -= 10
		for _, g := range guests {
			c.effect(sceneWidth/2+11, ground, g)
		}
		c.stamp(sceneWidth/2-2, ground-19, heart, colors{'#': rgb(0xF0587C), '+': rgb(0xFFB0C2)})
	} else {
		at, high := x+11, ground-22
		switch l.Effect {
		case "giant":
			at += 12
		case "jump", "fly":
			high -= 8
		}
		if l.Effect != "side" { // there it rolls
			c.bubble(at, high, l)
		}
	}
	c.effect(x, ground, l)
	return c
}

// paintAll draws many pets in one big garden, the first ones in front.
func paintAll(looks []look, hour int, s season) *canvas {
	const w, h, perRow = 128, 84, 6
	c := newCanvas(w, h, 6)
	c.garden(toneAt(hour), s, false)
	c.calm(-100)
	rows := (len(looks) + perRow - 1) / perRow
	for row := rows - 1; row >= 0; row-- {
		line := looks[row*perRow : min((row+1)*perRow, len(looks))]
		for i, l := range line {
			x := w/2 + (2*i-len(line)+1)*w/perRow/2
			if row%2 == 1 && len(line) == perRow {
				x += 3
			}
			c.effect(x, h-3-row*17, l)
		}
	}
	return c
}

// The art: letters instead of pixels. | top row, eyes, neck, middle column

//go:embed assets/pets.txt
var artText string

type sprite struct {
	rows                 []string
	top, eyes, neck, mid int
}

var sprites = parseSprites(artText)

func parseSprites(text string) map[string]sprite {
	out := map[string]sprite{}
	for _, part := range strings.Split(strings.ReplaceAll(text, "\r", ""), "=")[1:] {
		lines := strings.Split(strings.TrimSpace(part), "\n")
		name, info, _ := strings.Cut(lines[0], " | ")
		num := func(s string) int { n, _ := strconv.Atoi(s); return n }
		f := strings.Fields(info)
		s := sprite{rows: lines[1:], top: num(f[0]), eyes: num(f[1]), neck: num(f[2]), mid: num(f[3])}
		out[name] = s
	}
	return out
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

var outline = rgb(0x0E0B14)

func (c Color) shades(f float64) colors {
	m := mix(c.top, c.bottom, f)
	if c.Key == "rainbow" {
		m = rainbow(f)
	}
	eye := outline
	if light(m) < 105 { // nobody would see dark eyes there
		eye = rgb(0xFFE79A)
	}
	return colors{'e': eye, 'w': mix(eye, rgb(0xFFFFFF), .38), 'q': mix(m, rgb(0xFF7F9E), .55), '#': mix(m, outline, .88), 'o': mix(m, rgb(0x2A1230), .35), '+': m, '-': c.light, 'y': rgb(0xF2A233), 't': rgb(0x7FCBFF), 'm': rgb(0xC58BF0)}
}

func light(v color.NRGBA) float64 {
	return .3*float64(v.R) + .59*float64(v.G) + .11*float64(v.B)
}

func rainbow(f float64) color.NRGBA {
	all := []color.NRGBA{rgb(0xFF6B6B), rgb(0xFFA94D), rgb(0xFFE066), rgb(0x69DB7C), rgb(0x4DABF7), rgb(0x9775FA)}
	return all[min(int(f*float64(len(all))), len(all)-1)]
}

// pet draws a pet with its feet in the middle at x, y.
func (c *canvas) pet(x, y int, l look) {
	col := colorByKey(l.Color)
	if col == nil {
		col = &furColors[0]
	}
	if l.Stage == Egg {
		c.egg(x, y, col, l)
		return
	}
	art := artFor(l.Kind, l.Stage, l.Mood)

	// eyes are marked with e, two of them on top of each other
	grid := make([][]byte, len(art.rows))
	for i, r := range art.rows {
		grid[i] = []byte(r)
	}
	for _, row := range grid {
		for i, b := range row {
			if b != 'e' {
				continue
			}
			in := 1 // to the middle of the face
			if i > art.mid {
				in = -1
			}
			row[i] = row[i-in]
			if row[i] == '#' {
				row[i] = '+'
			}
		}
	}
	for i, b := range art.rows[min(art.eyes, len(art.rows)-1)] {
		if b != 'e' {
			continue
		}
		in, r := 1, art.eyes
		if i > art.mid {
			in = -1
		}
		// a blush under the eyes
		for _, at := range []int{i - in, i} {
			if r+2 < len(grid) && at >= 0 && strings.IndexByte("+-", grid[r+2][at]) >= 0 {
				grid[r+2][at] = 'q'
			}
		}
		switch l.Mood {
		case Fine: // two pixels wide where there is room, with a sparkle
			side := i + in
			if (art.mid-i)*in < 3 {
				side = i - in
			}
			grid[r][i], grid[r+1][i] = 'e', 'e'
			if side >= 0 && grid[r][side] != '#' && grid[r+1][side] != '#' {
				grid[r][side], grid[r+1][side] = 'e', 'e'
				grid[r][min(i, side)] = 'w'
			}
		case Happy:
			at := i
			if (art.mid-i)*in >= 3 {
				at += in
			}
			grid[r][at], grid[r+1][at-1], grid[r+1][at+1] = 'e', 'e', 'e'
		case Sad, Hungry:
			grid[r][i+in], grid[r+1][i] = 'e', 'e'
			if l.Mood == Sad {
				grid[r+2][i] = 't'
			}
		}
	}

	left, top := x-art.mid, y-len(grid)
	width := 0
	for i, b := range grid[len(grid)-1] {
		if b != '.' {
			width = i
		}
	}
	c.shadow(left, y, width)
	if l.Stage == Legend {
		c.legend(l, x, top+art.neck, top+art.top, y)
	}
	c.rim(left, top, grid)
	for r, row := range grid {
		sh := col.shades(float64(r) / float64(len(grid)-1))
		for i, b := range row {
			if v, ok := sh[rune(b)]; ok {
				c.set(left+i, top+r, l.marked(v, b, i-art.mid, r, art, len(grid)))
			}
		}
	}
	if l.Stage == Legend && l.Mood != Asleep {
		c.gem(l, x, top+art.neck)
	}
	if l.Shiny {
		c.sparkle(x, top, y)
	}
	c.wear(l.Item, x, top+art.top, top+art.eyes, top+art.neck, l.Mood == Asleep)
}

func (c *canvas) shadow(x, y, w int) {
	c.shade(x-1, y-1, w+4, 1, rgb(0x141428), .35)
	c.shade(x+1, y, w+1, 1, rgb(0x141428), .35)
}

func (c *canvas) egg(x, y int, col *Color, l look) {
	art := sprites["egg"]
	left, top := x-art.mid, y-len(art.rows)
	if l.Hatching > .5 { // it wobbles
		left++
	}
	c.shadow(left, y, 13)
	grid := make([][]byte, len(art.rows))
	for i, r := range art.rows {
		grid[i] = []byte(r)
	}
	c.rim(left, top, grid)
	for r, row := range art.rows {
		f := float64(r) / float64(len(art.rows)-1)
		spots := mix(col.top, col.bottom, f)
		if col.Key == "white" {
			spots = rgb(0xC9C3D6)
		}
		shell := colors{'#': rgb(0x3A2A40), '+': rgb(0xFFF4DF), 'o': spots}
		for i, b := range row {
			if v, ok := shell[b]; ok {
				c.set(left+i, top+r, v)
			}
		}
	}
	// the crack grows from the left
	crack := [][2]int{{2, 6}, {3, 5}, {4, 6}, {5, 7}, {6, 6}, {7, 5}, {8, 6}, {9, 7}, {10, 6}, {11, 5}}
	for _, p := range crack[:int(math.Round(min(max(l.Hatching, 0), 1)*float64(len(crack))))] {
		c.set(left+p[0], top+p[1], rgb(0x3A2A40))
	}
}

const heart = `
.#.#.
#+###
#####
.###.
..#..`

const zzz = `
......####
........#.
.......#..
###...####
..#.......
.#........
###.......`

const thought = `
..#######..
.#-------#.
#----bb---#
#---bmmm--#
#--bmmmm--#
#-w-mmm---#
#ww-------#
.#-------#.
..#######..
.##........
#..........`

// a broken heart
const lonely = `
..#######..
.#-------#.
#--bb-bb--#
#-bbb-bbb-#
#-bb-bbbb-#
#--bbb-b--#
#---bb----#
.#-------#.
..#######..
.##........
#..........`

func (c *canvas) bubble(x, y int, l look) {
	if l.Stage == Egg {
		return
	}
	switch l.Mood {
	case Happy:
		c.stamp(x+2, y+5, heart, colors{'#': rgb(0xF0587C), '+': rgb(0xFFB0C2)})
	case Asleep:
		c.stamp(x, y+4, zzz, colors{'#': rgb(0xFFFFFF)})
	case Sad:
		c.stamp(x-1, y-2, lonely, colors{'#': rgb(0x3A2A40), '-': rgb(0xFFFFFF), 'b': rgb(0x5C7FC4)})
	case Hungry:
		c.stamp(x-1, y-2, thought, colors{'#': rgb(0x3A2A40), '-': rgb(0xFFFFFF), 'm': rgb(0xC0623F), 'b': rgb(0x8A3F2A), 'w': rgb(0xE8D9C0)})
	}
}

// The canvas

type colors map[rune]color.NRGBA

type canvas struct {
	img  *image.NRGBA
	w, h int
	size int // of one pixel
}

func newCanvas(w, h, size int) *canvas {
	return &canvas{img: image.NewNRGBA(image.Rect(0, 0, w, h)), w: w, h: h, size: size}
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 255}
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

func (c *canvas) set(x, y int, v color.NRGBA) { c.img.SetNRGBA(x, y, v) } // ignores everything outside

func (c *canvas) rect(x, y, w, h int, v color.NRGBA) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			c.set(i, j, v)
		}
	}
}

func (c *canvas) shade(x, y, w, h int, v color.NRGBA, t float64) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			if old := c.img.NRGBAAt(i, j); old.A > 0 {
				c.set(i, j, mix(old, v, t))
			}
		}
	}
}

// stamp draws small art, letters without a color stay free.
func (c *canvas) stamp(x, y int, art string, pal colors) {
	for j, line := range strings.Split(strings.Trim(art, "\n"), "\n") {
		for i, b := range line {
			if v, ok := pal[b]; ok {
				c.set(x+i, y+j, v)
			}
		}
	}
}

func (c *canvas) png() ([]byte, error) {
	// few colors, so a picture with a palette is a lot smaller
	index, pal := map[color.NRGBA]uint8{}, color.Palette{}
	big := image.Rect(0, 0, c.w*c.size, c.h*c.size)
	small := image.NewPaletted(big, nil)
	for y := range c.h {
		for x := range c.w {
			v := c.img.NRGBAAt(x, y)
			n, ok := index[v]
			if !ok {
				if len(pal) < 256 {
					n = uint8(len(pal))
					pal = append(pal, v)
				} else {
					n = uint8(pal.Index(v))
				}
				index[v] = n
			}
			for i := range c.size {
				small.Pix[y*c.size*small.Stride+x*c.size+i] = n
			}
		}
		row := small.Pix[y*c.size*small.Stride:][:small.Stride]
		for j := 1; j < c.size; j++ {
			copy(small.Pix[(y*c.size+j)*small.Stride:], row)
		}
	}
	small.Palette = pal
	var buf bytes.Buffer
	err := png.Encode(&buf, small)
	return buf.Bytes(), err
}
