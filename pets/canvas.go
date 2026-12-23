package pets

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/vector"
)

// A tiny drawing kit: every shape is a polygon with many corners, filled smoothly.

type pt struct{ x, y float64 }

type shape []pt

type canvas struct {
	img   *image.RGBA
	x, y  float64 // where 0,0 of the shapes is
	scale float64
}

func newCanvas(w, h int) *canvas {
	return &canvas{img: image.NewRGBA(image.Rect(0, 0, w, h)), scale: 1}
}

// at returns the same picture with another origin and size.
func (c *canvas) at(x, y, scale float64) *canvas {
	return &canvas{img: c.img, x: c.x + x*c.scale, y: c.y + y*c.scale, scale: c.scale * scale}
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 255}
}

func alpha(c color.NRGBA, a float64) color.NRGBA {
	c.A = uint8(255 * a)
	return c
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), f(a.A, b.A)}
}

var (
	white = rgb(0xFFFFFF)
	black = rgb(0x000000)
)

func lighter(c color.NRGBA, t float64) color.NRGBA { return mix(c, white, t) }
func darker(c color.NRGBA, t float64) color.NRGBA  { return mix(c, rgb(0x140C28), t) }

// gradient goes from one color at the top to another at the bottom.
type gradient struct {
	top, bottom color.NRGBA
	y0, y1      int
}

func (g gradient) ColorModel() color.Model { return color.NRGBAModel }
func (g gradient) Bounds() image.Rectangle { return image.Rect(-1e9, -1e9, 1e9, 1e9) }
func (g gradient) At(_, y int) color.Color {
	if g.y1 <= g.y0 {
		return g.top
	}
	return mix(g.top, g.bottom, min(max(float64(y-g.y0)/float64(g.y1-g.y0), 0), 1))
}

func (c *canvas) fill(s shape, top color.NRGBA, bottom ...color.NRGBA) {
	if len(s) < 3 {
		return
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	pts := make([]pt, len(s))
	for i, p := range s {
		p = pt{c.x + p.x*c.scale, c.y + p.y*c.scale}
		pts[i] = p
		minX, maxX = min(minX, p.x), max(maxX, p.x)
		minY, maxY = min(minY, p.y), max(maxY, p.y)
	}
	box := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY)))
	if box.Dx() <= 0 || box.Dy() <= 0 || box.Dx() > 4000 || box.Dy() > 4000 {
		return
	}
	r := vector.NewRasterizer(box.Dx(), box.Dy())
	r.MoveTo(float32(pts[0].x-float64(box.Min.X)), float32(pts[0].y-float64(box.Min.Y)))
	for _, p := range pts[1:] {
		r.LineTo(float32(p.x-float64(box.Min.X)), float32(p.y-float64(box.Min.Y)))
	}
	r.ClosePath()

	if len(bottom) == 0 {
		r.Draw(c.img, box, image.NewUniform(top), image.Point{})
		return
	}
	r.Draw(c.img, box, gradient{top, bottom[0], box.Min.Y, box.Max.Y}, box.Min)
}

// inked fills a shape with a darker line around it.
func (c *canvas) inked(s shape, line float64, ink, top, bottom color.NRGBA) {
	c.fill(s.grow(line), ink)
	c.fill(s, top, bottom)
}

func ellipse(cx, cy, rx, ry float64, degrees ...float64) shape {
	const n = 64
	rot := 0.0
	if len(degrees) > 0 {
		rot = degrees[0] * math.Pi / 180
	}
	out := make(shape, n)
	for i := range out {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / n)
		x, y := cos*rx, sin*ry
		out[i] = pt{cx + x*math.Cos(rot) - y*math.Sin(rot), cy + x*math.Sin(rot) + y*math.Cos(rot)}
	}
	return out
}

func curvePoint(a, b, c, d pt, t float64) pt {
	f := func(a, b, c, d float64) float64 {
		return 0.5 * (2*b + (c-a)*t + (2*a-5*b+4*c-d)*t*t + (3*b-a-3*c+d)*t*t*t)
	}
	return pt{f(a.x, b.x, c.x, d.x), f(a.y, b.y, c.y, d.y)}
}

const curveSteps = 12

// smooth is a closed soft shape through the points: x, y, x, y, ...
func smooth(xy ...float64) shape {
	n := len(xy) / 2
	at := func(i int) pt { i = (i + n) % n; return pt{xy[2*i], xy[2*i+1]} }
	out := make(shape, 0, n*curveSteps)
	for i := range n {
		for s := range curveSteps {
			out = append(out, curvePoint(at(i-1), at(i), at(i+1), at(i+2), float64(s)/curveSteps))
		}
	}
	return out
}

// line is a soft open line with round ends.
func line(width float64, xy ...float64) shape {
	n := len(xy) / 2
	at := func(i int) pt { i = min(max(i, 0), n-1); return pt{xy[2*i], xy[2*i+1]} }
	var mid []pt
	for i := range n - 1 {
		for s := range curveSteps {
			mid = append(mid, curvePoint(at(i-1), at(i), at(i+1), at(i+2), float64(s)/curveSteps))
		}
	}
	mid = append(mid, at(n-1))

	r := width / 2
	var left, right shape
	var first, last float64
	for i, p := range mid {
		a, b := mid[max(i-1, 0)], mid[min(i+1, len(mid)-1)]
		dir := math.Atan2(b.y-a.y, b.x-a.x)
		if i == 0 {
			first = dir
		}
		last = dir
		sin, cos := math.Sincos(dir + math.Pi/2)
		left = append(left, pt{p.x + cos*r, p.y + sin*r})
		right = append(right, pt{p.x - cos*r, p.y - sin*r})
	}
	round := func(p pt, from float64) (out shape) {
		for i := 1; i < 10; i++ {
			sin, cos := math.Sincos(from - math.Pi*float64(i)/10)
			out = append(out, pt{p.x + cos*r, p.y + sin*r})
		}
		return out
	}
	out := append(left, round(mid[len(mid)-1], last+math.Pi/2)...)
	for i := len(right) - 1; i >= 0; i-- {
		out = append(out, right[i])
	}
	return append(out, round(mid[0], first-math.Pi/2)...)
}

func (s shape) mirror() shape {
	out := make(shape, len(s))
	for i, p := range s {
		out[len(s)-1-i] = pt{-p.x, p.y}
	}
	return out
}

func (s shape) move(x, y float64) shape {
	out := make(shape, len(s))
	for i, p := range s {
		out[i] = pt{p.x + x, p.y + y}
	}
	return out
}

func (s shape) grow(by float64) shape {
	area := 0.0
	for i, p := range s {
		q := s[(i+1)%len(s)]
		area += p.x*q.y - q.x*p.y
	}
	if area < 0 {
		by = -by
	}
	out := make(shape, len(s))
	for i, p := range s {
		a, b := s[(i+len(s)-1)%len(s)], s[(i+1)%len(s)]
		dx, dy := b.x-a.x, b.y-a.y
		if l := math.Hypot(dx, dy); l > 0 {
			p.x, p.y = p.x+dy/l*by, p.y-dx/l*by
		}
		out[i] = p
	}
	return out
}
