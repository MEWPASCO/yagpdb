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

func main() {
	data, err := os.ReadFile("frontend/static/vendorr/font-awesome/webfonts/fa-solid-900.ttf")
	check(err)
	f, err := opentype.Parse(data)
	check(err)
	big, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 82, DPI: 72, Hinting: font.HintingFull})
	check(err)
	small, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 26, DPI: 72, Hinting: font.HintingFull})
	check(err)

	out := "eventlog/assets/icons"
	check(os.MkdirAll(out, 0o755))
	for _, ic := range icons {
		img := image.NewRGBA(image.Rect(0, 0, size, size))
		// main glyph, a bit up and left so the badge has room
		drawGlyph(img, big, ic.glyph, grey, 56, 58)
		// badge: cut a transparent ring, then a filled circle with a white glyph
		cx, cy, r := 96.0, 96.0, 25.0
		circle(img, cx, cy, r+7, color.RGBA{}, true)
		circle(img, cx, cy, r, ic.color, false)
		drawGlyph(img, small, ic.badge, white, int(cx), int(cy))

		w, err := os.Create(filepath.Join(out, ic.name+".png"))
		check(err)
		check(png.Encode(w, img))
		w.Close()
	}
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
