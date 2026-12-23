package pets

import (
	"bytes"
	"image/color"
	"image/png"
	"math"
	"math/rand"
)

// Kind is an animal.
type Kind struct {
	Key, Name, Emoji string
	Color            string // its natural color
}

var kinds = []Kind{
	{"wolf", "Wolf", "🐺", "grey"},
	{"fox", "Fox", "🦊", "orange"},
	{"cat", "Cat", "🐱", "black"},
	{"bunny", "Bunny", "🐰", "white"},
	{"dragon", "Dragon", "🐲", "green"},
	{"penguin", "Penguin", "🐧", "blue"},
}

// Color is a fur color.
type Color struct {
	Key, Name string
	fur       color.NRGBA
}

var furColors = []Color{
	{"grey", "Grey", rgb(0x8E97AD)},
	{"white", "White", rgb(0xF1EEF8)},
	{"black", "Black", rgb(0x4A4560)},
	{"brown", "Brown", rgb(0xA9714B)},
	{"orange", "Orange", rgb(0xF08A3C)},
	{"gold", "Gold", rgb(0xF2C14E)},
	{"pink", "Pink", rgb(0xF59AC1)},
	{"red", "Red", rgb(0xDD5563)},
	{"green", "Green", rgb(0x6CC08B)},
	{"blue", "Blue", rgb(0x5A8DE0)},
	{"purple", "Purple", rgb(0xA079E6)},
}

// Item is something to wear, unlocked with a stage.
type Item struct {
	Key, Name string
	Stage     Stage
}

var items = []Item{
	{"bow", "Bow", Baby},
	{"scarf", "Scarf", Kid},
	{"glasses", "Glasses", Teen},
	{"hat", "Party hat", Adult},
	{"crown", "Crown", Legend},
}

const (
	pictureWidth  = 640
	pictureHeight = 340
)

type look struct {
	Kind, Color, Item string
	Stage             Stage
	Mood              Mood
	Hour              int // 0 to 23, for the sky
	Food              float64
	Hatching          float64 // 0 to 1, for the cracks in the egg
}

// paint draws the pet in its little world.
func paint(l look) *canvas {
	c := newCanvas(pictureWidth, pictureHeight)
	drawWorld(c, l)

	fur := furColors[0].fur
	for _, f := range furColors {
		if f.Key == l.Color {
			fur = f.fur
		}
	}

	const ground = 296
	if l.Stage == Egg {
		drawEgg(c.at(pictureWidth/2, ground, 1), fur, l.Hatching)
		return c
	}
	sizes := map[Stage][2]float64{Baby: {0.72, 0.62}, Kid: {0.8, 0.76}, Teen: {0.9, 0.9}, Adult: {1, 1}, Legend: {1.02, 1}}
	size := sizes[l.Stage]
	if l.Stage == Legend {
		drawGlow(c)
	}
	drawBowl(c.at(pictureWidth/2+165, ground+8, 1), l.Food)
	drawPet(c.at(pictureWidth/2, ground, size[0]), l, fur, size[1])
	return c
}

func (c *canvas) png() ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	err := enc.Encode(&buf, c.img)
	return buf.Bytes(), err
}

func drawWorld(c *canvas, l look) {
	const w, h = float64(pictureWidth), float64(pictureHeight)
	night := l.Hour >= 21 || l.Hour < 6
	evening := !night && (l.Hour >= 18 || l.Hour < 8)

	top, bottom := rgb(0x8FC7FF), rgb(0xE6DCFF)
	far, near := rgb(0xA9C9E8), rgb(0x8FCB9B)
	switch {
	case night:
		top, bottom, far, near = rgb(0x14122E), rgb(0x3D2F70), rgb(0x2C2558), rgb(0x2A3A5E)
	case evening:
		top, bottom, far, near = rgb(0x5C4A9E), rgb(0xFFB59A), rgb(0x7F63AE), rgb(0x6B7FA6)
	}
	c.fill(shape{{0, 0}, {w, 0}, {w, h}, {0, h}}, top, bottom)

	r := rand.New(rand.NewSource(7)) // the same stars every time
	switch {
	case night:
		for range 60 {
			x, y, s := r.Float64()*w, r.Float64()*190, 0.6+r.Float64()*1.4
			c.fill(ellipse(x, y, s, s), alpha(white, 0.35+r.Float64()*0.6))
		}
		c.fill(ellipse(545, 62, 46, 46), alpha(white, 0.08))
		c.fill(ellipse(545, 62, 30, 30), rgb(0xFFF3CF), rgb(0xE9D8FF))
		c.fill(ellipse(536, 54, 6, 6), alpha(rgb(0xC9B8E8), 0.6))
		c.fill(ellipse(553, 70, 4, 4), alpha(rgb(0xC9B8E8), 0.6))
	default:
		sun, y := rgb(0xFFE58A), 62.0
		if evening {
			sun, y = rgb(0xFFD0A0), 150
		}
		c.fill(ellipse(545, y, 50, 50), alpha(sun, 0.25))
		c.fill(ellipse(545, y, 32, 32), sun)
		for _, p := range []pt{{95, 74}, {430, 48}} {
			cloud := alpha(white, 0.75)
			c.fill(smooth(p.x-46, p.y+12, p.x-30, p.y-6, p.x-8, p.y-16, p.x+18, p.y-10, p.x+42, p.y+2, p.x+48, p.y+14, p.x, p.y+18), cloud)
		}
	}

	c.fill(smooth(-60, 400, -60, 236, 60, 208, 190, 232, 330, 214, 470, 234, 580, 206, 710, 240, 710, 400), far, mix(far, near, 0.6))
	c.fill(smooth(-80, 460, -80, 278, 120, 256, 330, 262, 540, 254, 720, 280, 720, 460), near, darker(near, 0.35))
	for range 26 {
		x, y := r.Float64()*w, 286+r.Float64()*48
		grass := alpha(lighter(near, 0.25), 0.7)
		c.fill(line(2, x, y, x-2, y-9), grass)
		c.fill(line(2, x+4, y, x+7, y-7), grass)
	}
}

func drawGlow(c *canvas) {
	for i := range 8 {
		c.fill(ellipse(pictureWidth/2, 170, 190-float64(i)*14, 160-float64(i)*12), alpha(rgb(0xFFE9A8), 0.045))
	}
	for _, p := range []struct{ x, y, s float64 }{{165, 110, 9}, {478, 120, 11}, {205, 210, 7}, {455, 220, 7}, {250, 42, 8}, {405, 36, 6}} {
		drawSparkle(c.at(p.x, p.y, p.s), rgb(0xFFE9A8))
	}
}

func drawSparkle(c *canvas, col color.NRGBA) {
	c.fill(shape{{0, -1.6}, {0.28, -0.28}, {1.6, 0}, {0.28, 0.28}, {0, 1.6}, {-0.28, 0.28}, {-1.6, 0}, {-0.28, -0.28}}, col)
}

func drawBowl(c *canvas, food float64) {
	c.fill(ellipse(0, 2, 50, 9), alpha(black, 0.18))
	ink := rgb(0x4B2E6E)
	c.fill(ellipse(0, -26, 40, 11).grow(3), ink)
	c.fill(ellipse(0, -26, 40, 11), rgb(0x5B4380))
	if food > 5 {
		lift := 14 * min(food, 100) / 100
		c.fill(smooth(-34, -25, -20, -26-lift, 0, -29-lift*1.3, 20, -26-lift, 34, -25, 0, -17), rgb(0xC98A57), rgb(0x8F5A38))
	}
	c.fill(smooth(-43, -27, -20, -17, 0, -15, 20, -17, 43, -27, 34, -2, 0, 3, -34, -2).grow(3), ink)
	c.fill(smooth(-43, -27, -20, -17, 0, -15, 20, -17, 43, -27, 34, -2, 0, 3, -34, -2), rgb(0xB58CF5), rgb(0x7E57C9))
	for _, p := range []struct{ x, y, r float64 }{{0, -5, 4.2}, {-5.5, -10, 2.2}, {0, -12, 2.2}, {5.5, -10, 2.2}} {
		c.fill(ellipse(p.x, p.y, p.r*1.1, p.r), alpha(white, 0.85))
	}
}

func drawEgg(c *canvas, fur color.NRGBA, hatching float64) {
	ink := darker(fur, 0.6)
	c.fill(ellipse(0, 2, 82, 13), alpha(black, 0.2))
	for _, x := range []float64{-70, -48, -24, 0, 24, 48, 70} { // nest
		c.fill(line(9, x-22, 2-math.Abs(x)/9, x+4, -9, x+24, 1-math.Abs(x)/9), rgb(0x8A5F3C))
	}
	egg := smooth(0, -188, 42, -156, 66, -92, 60, -38, 32, -8, 0, -2, -32, -8, -60, -38, -66, -92, -42, -156)
	c.inked(egg, 4, ink, lighter(fur, 0.75), lighter(fur, 0.35))
	spot := alpha(fur, 0.75)
	for _, p := range []struct{ x, y, rx, ry, rot float64 }{{-30, -118, 13, 17, 20}, {26, -140, 10, 12, -15}, {34, -70, 14, 17, -10}, {-28, -48, 11, 13, 10}, {2, -88, 8, 10, 0}, {8, -26, 9, 8, 0}} {
		c.fill(ellipse(p.x, p.y, p.rx, p.ry, p.rot), spot)
	}
	c.fill(ellipse(-28, -148, 8, 16, 28), alpha(white, 0.65))
	if hatching > 0.4 {
		c.fill(line(3.5, -8, -186, 2, -170, -9, -156, 4, -142), ink)
	}
	if hatching > 0.75 {
		c.fill(line(3.5, -64, -96, -48, -106, -36, -92, -20, -104, -6, -90, 10, -103, 24, -91), ink)
	}
	for _, x := range []float64{-62, -36, -10, 16, 42, 64} {
		c.fill(line(8, x-20, -2, x, 6, x+20, -3), rgb(0xB07F52))
	}
}

func drawPet(c *canvas, l look, fur color.NRGBA, b float64) {
	ink := darker(fur, 0.62)
	light := lighter(fur, 0.12)
	shade := darker(fur, 0.16)
	soft := lighter(fur, 0.72) // belly, muzzle
	if l.Color == "white" {
		soft = rgb(0xFFFFFF)
		shade = rgb(0xCFC7E4)
		ink = rgb(0x6D618F)
	}
	const o = 4.0 // line width
	head := -(104*b + 38)
	h := c.at(0, head, 1)

	c.fill(ellipse(0, 3, 74*b+14, 12), alpha(black, 0.22))

	// behind the body
	switch l.Kind {
	case "wolf", "fox":
		tail := smooth(30*b, -18, 78*b, -20, 112*b, -58*b, 106*b, -112*b, 88*b, -126*b, 78*b, -92*b, 58*b, -62*b, 30*b, -52*b)
		c.inked(tail, o, ink, light, shade)
		c.fill(smooth(106*b, -108*b, 88*b, -124*b, 78*b, -94*b, 86*b, -98*b, 94*b, -90*b, 101*b, -97*b), soft)
	case "cat":
		tail := []float64{36 * b, -16, 84 * b, -18, 104 * b, -56 * b, 86 * b, -92 * b, 100 * b, -122 * b}
		c.fill(line(19+2*o, tail...), ink)
		c.fill(line(19, tail...), light, shade)
	case "bunny":
		c.inked(ellipse(56*b, -28*b, 20*b, 20*b), o, ink, soft, soft)
	case "dragon":
		tail := smooth(28*b, -8, 80*b, -4, 116*b, -30*b, 124*b, -62*b, 104*b, -42*b, 74*b, -34*b, 30*b, -46*b)
		c.inked(tail, o, ink, light, shade)
		c.inked(smooth(124*b, -58*b, 142*b, -80*b, 122*b, -98*b, 104*b, -78*b), o, ink, lighter(fur, 0.5), fur)
		wing := smooth(36*b, -78*b, 70*b, -140*b, 128*b, -150*b, 116*b, -122*b, 124*b, -98*b, 98*b, -92*b, 84*b, -68*b, 56*b, -62*b)
		c.inked(wing, o, ink, lighter(fur, 0.5), fur)
		c.inked(wing.mirror(), o, ink, lighter(fur, 0.5), fur)
	case "penguin":
		fin := smooth(48*b, -88*b, 78*b, -62*b, 88*b, -26*b, 72*b, -22*b, 50*b, -44*b)
		c.inked(fin, o, ink, light, shade)
		c.inked(fin.mirror(), o, ink, light, shade)
	}

	// body
	feet := shade
	if l.Kind == "penguin" {
		feet = rgb(0xF7A53B)
	}
	c.inked(ellipse(0, -56*b, 60*b, 56*b), o, ink, light, shade)
	c.fill(ellipse(0, -48*b, 40*b, 44*b), soft, mix(soft, fur, 0.18))
	if l.Kind == "dragon" {
		for i := range 3 {
			y := -(66 - float64(i)*20) * b
			c.fill(line(3, -26*b, y, 0, y+5, 26*b, y), alpha(fur, 0.55))
		}
	}
	for _, side := range []float64{-1, 1} {
		c.inked(ellipse(side*32*b, -7, 23*b+4, 11), o, ink, lighter(feet, 0.15), feet)
		for _, toe := range []float64{-7, 1, 9} {
			c.fill(line(2.4, side*32*b+toe-1, -9, side*32*b+toe-1, -3), alpha(ink, 0.7))
		}
	}

	// ears
	inner := mix(rgb(0xFF9DB8), fur, 0.25)
	both := func(s shape, line float64, ink, a, b color.NRGBA) {
		h.inked(s, line, ink, a, b)
		h.inked(s.mirror(), line, ink, a, b)
	}
	switch l.Kind {
	case "wolf", "cat", "fox":
		tall := map[string]float64{"wolf": -110, "cat": -100, "fox": -118}[l.Kind]
		ear := shape{{22, -52}, {30, -74}, {50, tall + 8}, {57, tall}, {64, tall + 6}, {76, -60}, {78, -22}}
		both(ear, o, ink, light, fur)
		both(shape{{38, -56}, {55, tall + 24}, {68, -40}}, 2, inner, inner, inner)
		if l.Kind == "fox" {
			tip := shape{{40, -92}, {50, tall + 8}, {57, tall}, {64, tall + 6}, {70, -90}, {55, -82}}
			both(tip, 0, ink, darker(fur, 0.7), darker(fur, 0.6))
		}
	case "bunny":
		if l.Mood == Sad || l.Mood == Hungry { // hanging ears
			ear := smooth(40, -56, 72, -76, 104, -44, 108, 8, 92, 26, 78, 0, 68, -30)
			both(ear, o, ink, light, fur)
			break
		}
		both(ellipse(32, -92, 19, 50, 10), o, ink, light, fur)
		both(ellipse(33, -90, 9, 36, 10), 0, inner, inner, inner)
	case "dragon":
		horn := smooth(34, -52, 40, -84, 60, -106, 62, -80, 62, -46)
		both(horn, o, ink, rgb(0xFFF1CF), rgb(0xE8C88C))
		both(smooth(68, -34, 104, -52, 112, -30, 96, -8, 76, -4), o, ink, lighter(fur, 0.5), fur)
		h.inked(smooth(-10, -62, 0, -90, 10, -62), o, ink, lighter(fur, 0.5), fur)
	case "penguin":
		h.fill(line(7, -2, -64, -6, -80, -16, -86), ink)
		h.fill(line(7, 2, -64, 5, -82, 14, -92), ink)
	}

	// head
	h.inked(ellipse(0, 0, 82, 69), o, ink, light, mix(fur, shade, 0.6))
	switch l.Kind {
	case "wolf", "fox":
		// bright cheeks that meet at the muzzle
		cheek := smooth(0, 8, 24, -8, 52, -4, 76, 14, 62, 42, 36, 58, 0, 64)
		h.fill(cheek, soft, mix(soft, fur, 0.1))
		h.fill(cheek.mirror(), soft, mix(soft, fur, 0.1))
		if l.Kind == "wolf" {
			h.fill(smooth(0, -26, 8, -48, 0, -64, -8, -48), alpha(darker(fur, 0.3), 0.7))
		}
	case "cat":
		h.fill(ellipse(0, 30, 32, 21), alpha(soft, 0.9))
		for _, x := range []float64{-15, 0, 15} {
			h.fill(line(6, x, -62+math.Abs(x)/6, x*0.8, -44), alpha(darker(fur, 0.4), 0.6))
		}
	case "penguin":
		half := smooth(-4, -18, 26, -40, 58, -28, 66, 6, 50, 40, 22, 55, -6, 58)
		h.fill(half, soft, mix(soft, fur, 0.08))
		h.fill(half.mirror(), soft, mix(soft, fur, 0.08))
	case "bunny", "dragon":
		h.fill(ellipse(0, 32, 36, 22), alpha(soft, 0.85))
	}
	h.fill(ellipse(-36, -44, 17, 8, -28), alpha(white, 0.28)) // shine

	drawFace(h, l, ink)
	drawItem(c, h, l, b)
}

func drawFace(c *canvas, l look, ink color.NRGBA) {
	dark := rgb(0x241A3A)
	closed := dark
	if l.Color == "black" && l.Kind != "penguin" {
		closed = rgb(0xE4DEF7) // dark lines can't be seen on dark fur
	}
	const ex, ey = 36.0, 4.0
	for _, s := range []float64{-1, 1} {
		c.fill(ellipse(s*56, 27, 13, 8), alpha(rgb(0xFF7FA5), 0.5))
		switch l.Mood {
		case Happy:
			c.fill(line(6, s*ex-14, ey+5, s*ex, ey-10, s*ex+14, ey+5), closed)
			continue
		case Asleep:
			c.fill(line(5, s*ex-14, ey, s*ex, ey+9, s*ex+14, ey), closed)
			continue
		}
		if l.Color == "black" {
			c.fill(ellipse(s*ex, ey, 17, 20.5), rgb(0xB9B2D6))
		}
		c.fill(ellipse(s*ex, ey, 14.5, 18), dark, rgb(0x4A3580))
		c.fill(ellipse(s*ex-4.5, ey-7, 5.6, 6.6), white)
		c.fill(ellipse(s*ex+5, ey+8, 2.8, 3.2), alpha(white, 0.85))
		if l.Mood == Sad || l.Mood == Hungry {
			c.fill(line(5, s*(ex-15), ey-29, s*(ex+12), ey-20), ink)
		}
	}
	if l.Mood == Sad {
		c.fill(smooth(ex+10, ey+16, ex+17, ey+30, ex+10, ey+37, ex+3, ey+30), rgb(0xBDE6FF), rgb(0x6FB8F0))
	}

	if l.Kind == "penguin" {
		c.fill(smooth(-17, 20, 0, 12, 17, 20, 0, 36).grow(3), darker(rgb(0xF7A53B), 0.5))
		c.fill(smooth(-17, 20, 0, 12, 17, 20, 0, 36), rgb(0xFFC25E), rgb(0xF0932B))
		if l.Mood == Happy {
			c.fill(smooth(-10, 25, 0, 24, 10, 25, 0, 33), rgb(0xB4475E))
		}
	} else {
		if l.Kind == "dragon" {
			c.fill(ellipse(-7, 22, 2.6, 3.4, 15), dark)
			c.fill(ellipse(7, 22, 2.6, 3.4, -15), dark)
		} else {
			nose := dark
			if l.Kind == "cat" || l.Kind == "bunny" {
				nose = rgb(0xE8708F)
			}
			c.fill(smooth(-8, 18, 0, 16, 8, 18, 0, 26), nose)
		}
		switch l.Mood {
		case Happy: // open mouth with a tongue
			c.fill(smooth(-14, 31, 0, 33, 14, 31, 9, 46, 0, 50, -9, 46), dark)
			c.fill(ellipse(0, 44, 7, 4.5), rgb(0xFF7F98))
		case Sad, Hungry:
			c.fill(line(4, -11, 42, 0, 34, 11, 42), dark)
		case Asleep:
			c.fill(line(4, -6, 34, 0, 37, 6, 34), dark)
		default:
			c.fill(line(4, -14, 31, -7, 38, 0, 31, 7, 38, 14, 31), dark)
		}
		if l.Kind == "bunny" && l.Mood != Happy && l.Mood != Asleep {
			c.fill(shape{{-5, 36}, {5, 36}, {4, 44}, {-4, 44}}, white)
		}
		if l.Kind == "dragon" && l.Mood != Asleep {
			c.fill(shape{{-13, 33}, {-6, 35}, {-9, 42}}, white)
			c.fill(shape{{13, 33}, {6, 35}, {9, 42}}, white)
		}
	}
	if l.Kind == "cat" {
		for _, s := range []float64{-1, 1} {
			c.fill(line(2.4, s*66, 14, s*96, 8), alpha(ink, 0.8))
			c.fill(line(2.4, s*66, 24, s*97, 26), alpha(ink, 0.8))
		}
	}
	if l.Mood == Asleep {
		for i, p := range []struct{ x, y, s float64 }{{88, -62, 9}, {112, -88, 12}, {142, -112, 15}} {
			z := c.at(p.x, p.y, p.s)
			col := alpha(white, 0.95-float64(i)*0.15)
			for _, l := range []shape{line(0.34, -0.7, -0.8, 0.7, -0.8), line(0.34, 0.7, -0.8, -0.7, 0.8), line(0.34, -0.7, 0.8, 0.7, 0.8)} {
				z.fill(l, col)
			}
		}
	}
	if l.Mood == Happy {
		heart := smooth(0, 0.9, -1, -0.1, -0.85, -0.85, -0.3, -0.85, 0, -0.4, 0.3, -0.85, 0.85, -0.85, 1, -0.1)
		c.at(108, -62, 14).fill(heart, rgb(0xFF8FB3), rgb(0xF0527F))
		c.at(-112, -40, 9).fill(heart, rgb(0xFF8FB3), rgb(0xF0527F))
	}
}

func drawItem(c, h *canvas, l look, b float64) {
	switch l.Item {
	case "bow":
		k := h.at(50, -56, 1)
		ink := rgb(0x7A1F45)
		loop := smooth(0, 0, 16, -15, 31, -15, 33, 0, 31, 15, 16, 13)
		k.inked(loop, 3, ink, rgb(0xFF86AE), rgb(0xE6457D))
		k.inked(loop.mirror(), 3, ink, rgb(0xFF86AE), rgb(0xE6457D))
		k.inked(ellipse(0, 0, 8, 9), 3, ink, rgb(0xFFB3CC), rgb(0xE6457D))
	case "scarf":
		ink := rgb(0x3A1F78)
		k := h.at(0, 66, 1)
		k.inked(smooth(18, 0, 42, 2, 46, 48, 36, 54, 22, 50), 3, ink, rgb(0xA57BFF), rgb(0x6F45D0))
		k.inked(smooth(-62, -13, -32, 1, 0, 5, 32, 1, 62, -13, 58, 8, 30, 21, 0, 24, -30, 21, -58, 8), 3, ink, rgb(0xB794FF), rgb(0x7A50DC))
		for _, x := range []float64{-36, -12, 12, 36} {
			k.fill(line(5, x, 4-math.Abs(x)/9, x-3, 20-math.Abs(x)/8), alpha(white, 0.55))
		}
	case "glasses":
		frame := rgb(0x1E1633)
		for _, s := range []float64{-1, 1} {
			ring := ellipse(s*36, 4, 25, 24)
			for i := range ring { // the ring as single pieces, the inside stays free
				q := ring[(i+1)%len(ring)]
				h.fill(line(5, ring[i].x, ring[i].y, q.x, q.y), frame)
			}
			h.fill(ellipse(s*36, 4, 23, 22), alpha(rgb(0xBFE3FF), 0.22))
			h.fill(line(5, s*61, 0, s*78, -8), frame)
		}
		h.fill(line(5, -11, 0, 0, -4, 11, 0), frame)
	case "hat":
		k := h.at(0, -58, 1)
		k.inked(smooth(-30, 4, 0, 11, 30, 4, 14, -34, 0, -66, -14, -34), 3, rgb(0x26407A), rgb(0x7FC4FF), rgb(0x4B7FE0))
		k.fill(line(6, -22, -8, 0, -3, 22, -8), rgb(0xFFE07A))
		k.fill(line(6, -14, -32, 0, -28, 14, -32), rgb(0xFF8FB3))
		k.inked(ellipse(0, -66, 10, 10), 3, rgb(0x8A6A10), rgb(0xFFF0AE), rgb(0xFFD24D))
	case "crown":
		k := h.at(0, -60, 1)
		crown := shape{{-36, 8}, {-42, -34}, {-21, -14}, {0, -46}, {21, -14}, {42, -34}, {36, 8}, {0, 15}}
		k.inked(crown, 4, rgb(0x7A5207), rgb(0xFFE88A), rgb(0xF0B030))
		for _, p := range []pt{{-42, -36}, {0, -48}, {42, -36}} {
			k.inked(ellipse(p.x, p.y, 5, 5), 3, rgb(0x7A5207), rgb(0xFFF6CF), rgb(0xFFD24D))
		}
		k.inked(ellipse(0, -5, 7, 8), 2, rgb(0x4A1F86), rgb(0xD0A6FF), rgb(0x8A4FE0))
		k.inked(ellipse(-22, -4, 4.5, 5), 2, rgb(0x7A1F45), rgb(0xFF9DBD), rgb(0xE6457D))
		k.inked(ellipse(22, -4, 4.5, 5), 2, rgb(0x7A1F45), rgb(0xFF9DBD), rgb(0xE6457D))
	}
}
