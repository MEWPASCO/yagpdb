//go:build ignore

// Generates eventlog/assets/icons/*.png: a grey Font Awesome glyph with a coloured
// badge in the bottom right, like Elara's log icons.
// Run from the repo root: go run ./eventlog/genicons/main.go
package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const size = 128

var (
	grey   = color.RGBA{0xB5, 0xBA, 0xC1, 0xFF}
	white  = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	red    = color.RGBA{0xED, 0x42, 0x45, 0xFF}
	yellow = color.RGBA{0xF0, 0xB2, 0x32, 0xFF}
	green  = color.RGBA{0x3B, 0xA5, 0x5C, 0xFF}
	purple = color.RGBA{0x9B, 0x59, 0xB6, 0xFF}
	blue   = color.RGBA{0x58, 0x65, 0xF2, 0xFF}
)

// Font Awesome 5.15 solid code points
const (
	faComment     = 0xf075
	faComments    = 0xf086
	faUser        = 0xf007
	faHeadphones  = 0xf025
	faHashtag     = 0xf292
	faTag         = 0xf02b
	faServer      = 0xf233
	faSmile       = 0xf118
	faStickyNote  = 0xf249
	faLink        = 0xf0c1
	faEnvelope    = 0xf658
	faRobot       = 0xf544
	faThumbtack   = 0xf08d
	faGavel       = 0xf0e3
	faBroom       = 0xf51a
	faCommentDots = 0xf4ad
	faPlug        = 0xf1e6

	bPlus   = 0xf067
	bMinus  = 0xf068
	bPen    = 0xf304
	bSwap   = 0xf362
	bArrow  = 0xf061
	bTimes  = 0xf00d
	bCheck  = 0xf00c
	bShield = 0xf3ed
	bClock  = 0xf017
	bDoor   = 0xf52b
	bBan    = 0xf05e
)

type icon struct {
	name  string
	glyph rune
	badge rune
	color color.RGBA
}

var icons = []icon{
	{"message_delete", faComment, bMinus, red},
	{"message_edit", faComment, bPen, yellow},
	{"message_bulk", faComments, bMinus, red},
	{"member_join", faUser, bPlus, green},
	{"member_leave", faUser, bMinus, red},
	{"member_update", faUser, bPen, yellow},
	{"member_roles", faUser, faTag, yellow},
	{"member_kick", faUser, bDoor, red},
	{"member_ban", faGavel, bBan, red},
	{"member_unban", faGavel, bCheck, green},
	{"member_timeout", faUser, bClock, yellow},
	{"member_mute", faUser, 0xf4b3, red},      // comment-slash badge; for the mod DM templates
	{"member_warn", faUser, 0xf12a, yellow},   // exclamation badge; for the mod DM templates
	{"member_report", faUser, 0xf024, purple}, // flag badge; for the report command
	{"ban_appeal", faGavel, 0xf128, yellow},   // question mark badge; for ban appeals
	{"stream_live", 0xf03d, 0xf04b, purple},   // camera with play badge; for the Twitch announcement
	{"stream_vod", 0xf03d, 0xf04d, red},       // camera with stop badge; for the Twitch announcement
	{"member_prune", faBroom, bMinus, red},
	{"voice_join", faHeadphones, bPlus, green},
	{"voice_leave", faHeadphones, bMinus, red},
	{"voice_switch", faHeadphones, bSwap, purple},
	{"voice_move", faHeadphones, bArrow, purple},
	{"voice_disconnect", faHeadphones, bTimes, red},
	{"channel_create", faHashtag, bPlus, green},
	{"channel_update", faHashtag, bPen, yellow},
	{"channel_delete", faHashtag, bMinus, red},
	{"channel_perms", faHashtag, bShield, yellow},
	{"thread_create", faCommentDots, bPlus, green},
	{"thread_delete", faCommentDots, bMinus, red},
	{"role_create", faTag, bPlus, green},
	{"role_update", faTag, bPen, yellow},
	{"role_delete", faTag, bMinus, red},
	{"server_update", faServer, bPen, yellow},
	{"emoji_create", faSmile, bPlus, green},
	{"emoji_update", faSmile, bPen, yellow},
	{"emoji_delete", faSmile, bMinus, red},
	{"sticker_create", faStickyNote, bPlus, green},
	{"sticker_delete", faStickyNote, bMinus, red},
	{"webhook_create", faLink, bPlus, green},
	{"webhook_delete", faLink, bMinus, red},
	{"invite_create", faEnvelope, bPlus, green},
	{"invite_delete", faEnvelope, bMinus, red},
	{"bot_add", faRobot, bPlus, green},
	{"integration_create", faPlug, bPlus, green},
	{"integration_delete", faPlug, bMinus, red},
	{"pin", faThumbtack, bPlus, blue},
	{"unpin", faThumbtack, bMinus, blue},
}

// line icon name (also the emoji name, keep in sync with lineIconFor in style.go) -> glyph
var lineIcons = map[string]rune{
	"user":      0xf007,
	"users":     0xf0c0,
	"userplus":  0xf234,
	"hashtag":   0xf292,
	"clock":     0xf017,
	"calendar":  0xf073,
	"comment":   0xf075,
	"comments":  0xf086,
	"clip":      0xf0c6,
	"image":     0xf03e,
	"arrow":     0xf061,
	"envelope":  0xf0e0,
	"tag":       0xf02b,
	"info":      0xf05a,
	"shield":    0xf3ed,
	"folder":    0xf07b,
	"layers":    0xf5fd,
	"volume":    0xf028,
	"pen":       0xf304,
	"link":      0xf0c1,
	"check":     0xf00c,
	"times":     0xf00d,
	"dot":       0xf0da, // caret, the default
	"signin":    0xf2f6,
	"hourglass": 0xf254,
}

func main() {
	data, err := os.ReadFile("frontend/static/vendorr/font-awesome/webfonts/fa-solid-900.ttf")
	check(err)
	f, err := opentype.Parse(data)
	check(err)
	big, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 82, DPI: 72, Hinting: font.HintingFull})
	check(err)
	small, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 22, DPI: 72, Hinting: font.HintingFull})
	check(err)

	// small line icons, uploaded as the bot's own emojis and put in front of each row
	lineFace, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 46, DPI: 72, Hinting: font.HintingFull})
	check(err)
	lineOut := "eventlog/assets/lineicons"
	check(os.MkdirAll(lineOut, 0o755))
	for name, r := range lineIcons {
		img := image.NewRGBA(image.Rect(0, 0, 64, 64))
		drawGlyph(img, lineFace, r, grey, 32, 32)
		w, err := os.Create(filepath.Join(lineOut, name+".png"))
		check(err)
		check(png.Encode(w, img))
		w.Close()
	}

	out := "eventlog/assets/icons"
	check(os.MkdirAll(out, 0o755))
	for _, ic := range icons {
		// main glyph as an outline: draw it solid on its own layer, then hollow it out
		glyph := image.NewRGBA(image.Rect(0, 0, size, size))
		drawGlyph(glyph, big, ic.glyph, grey, 56, 58)
		img := outline(glyph, 6)
		if ic.glyph == faHashtag {
			// the # is made of thin bars already: an outline doubles them, so just slim it
			img = erode(glyph, 3)
		}
		// badge: cut a transparent gap, then a coloured ring with a coloured glyph
		cx, cy, r := 96.0, 96.0, 25.0
		circle(img, cx, cy, r+5, color.RGBA{}, true)
		circle(img, cx, cy, r, ic.color, false)
		circle(img, cx, cy, r-5, color.RGBA{}, true)
		drawGlyph(img, small, ic.badge, ic.color, int(cx), int(cy))

		w, err := os.Create(filepath.Join(out, ic.name+".png"))
		check(err)
		check(png.Encode(w, img))
		w.Close()
	}
}

// outline keeps only the edge of a glyph, about width pixels thick.
func outline(src *image.RGBA, width int) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			a := src.RGBAAt(x, y).A
			if a == 0 {
				continue
			}
			// erosion: the smallest alpha within the radius
			minA := a
			for dy := -width; dy <= width && minA > 0; dy++ {
				for dx := -width; dx <= width; dx++ {
					if dx*dx+dy*dy > width*width {
						continue
					}
					p := image.Point{x + dx, y + dy}
					var na uint8
					if p.In(b) {
						na = src.RGBAAt(p.X, p.Y).A
					}
					if na < minA {
						minA = na
						if minA == 0 {
							break
						}
					}
				}
			}
			keep := float64(a-minA) / 255
			c := src.RGBAAt(x, y)
			k := keep / (float64(a) / 255)
			dst.SetRGBA(x, y, color.RGBA{uint8(float64(c.R) * k), uint8(float64(c.G) * k), uint8(float64(c.B) * k), a - minA})
		}
	}
	return dst
}

// drawGlyph draws r centred on (cx, cy).
func drawGlyph(img *image.RGBA, face font.Face, r rune, c color.Color, cx, cy int) {
	b, adv, ok := face.GlyphBounds(r)
	if !ok {
		panic("missing glyph")
	}
	_ = adv
	w := (b.Max.X - b.Min.X).Ceil()
	h := (b.Max.Y - b.Min.Y).Ceil()
	x := cx - w/2 - b.Min.X.Floor()
	y := cy - h/2 - b.Min.Y.Floor()
	d := font.Drawer{Dst: img, Src: image.NewUniform(c), Face: face, Dot: fixed.P(x, y)}
	d.DrawString(string(r))
}

// circle draws an anti-aliased filled circle; clear=true erases instead.
func circle(img *image.RGBA, cx, cy, r float64, c color.RGBA, clear bool) {
	for y := int(cy - r - 2); y <= int(cy+r+2); y++ {
		for x := int(cx - r - 2); x <= int(cx+r+2); x++ {
			if !(image.Point{x, y}.In(img.Rect)) {
				continue
			}
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
			cov := math.Max(0, math.Min(1, r-d+0.5))
			if cov == 0 {
				continue
			}
			if clear {
				p := img.RGBAAt(x, y)
				k := 1 - cov
				img.SetRGBA(x, y, color.RGBA{uint8(float64(p.R) * k), uint8(float64(p.G) * k), uint8(float64(p.B) * k), uint8(float64(p.A) * k)})
				continue
			}
			src := color.RGBA{uint8(float64(c.R) * cov), uint8(float64(c.G) * cov), uint8(float64(c.B) * cov), uint8(255 * cov)}
			draw.Draw(img, image.Rect(x, y, x+1, y+1), image.NewUniform(src), image.Point{}, draw.Over)
		}
	}
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

// erode makes a glyph's strokes thinner by about width pixels on each side.
func erode(src *image.RGBA, width int) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			a := src.RGBAAt(x, y).A
			if a == 0 {
				continue
			}
			minA := a
			for dy := -width; dy <= width && minA > 0; dy++ {
				for dx := -width; dx <= width; dx++ {
					if dx*dx+dy*dy > width*width {
						continue
					}
					p := image.Point{x + dx, y + dy}
					var na uint8
					if p.In(b) {
						na = src.RGBAAt(p.X, p.Y).A
					}
					if na < minA {
						minA = na
					}
				}
			}
			if minA == 0 {
				continue
			}
			c := src.RGBAAt(x, y)
			k := float64(minA) / float64(a)
			dst.SetRGBA(x, y, color.RGBA{uint8(float64(c.R) * k), uint8(float64(c.G) * k), uint8(float64(c.B) * k), minA})
		}
	}
	return dst
}
