package pets

import (
	"image/color"
	"strings"
)

// Every age has its own body: babies are drawn on their own, kids are the art as it is, teens are
// all legs, adults are big and broad, and legends are something else.

var ages = buildAges()

type ageKey struct {
	name  string
	stage Stage
}

// artFor picks the right art, for unknown animals that of a cat.
func artFor(kind string, stage Stage, mood Mood) sprite {
	if _, ok := sprites[kind]; !ok {
		kind = "cat"
	}
	pose := ""
	switch mood {
	case Asleep:
		pose = " asleep"
	case Sad, Hungry:
		pose = " sad"
	}
	return ages[ageKey{kind + pose, stage}]
}

func buildAges() map[ageKey]sprite {
	out := map[ageKey]sprite{}
	for _, k := range kinds {
		baby := sprites[k.Key+" baby"]
		out[ageKey{k.Key, Baby}] = baby
		out[ageKey{k.Key + " sad", Baby}] = baby
		out[ageKey{k.Key + " asleep", Baby}] = napping(baby)
		for _, pose := range []string{"", " sad", " asleep"} {
			art := sprites[k.Key+pose]
			teen, adult := art.longer(1), art.longer(3)
			switch {
			case standing[k.Key]:
				teen, adult = art.taller(1), art.taller(2).wider()
			case pose != " asleep":
				teen, adult = art.withBody(teenBody, 0), art.withBody(adultBody, 1)
			}
			out[ageKey{k.Key + pose, Egg}] = art // never used, but better than nothing
			out[ageKey{k.Key + pose, Kid}] = art
			out[ageKey{k.Key + pose, Teen}] = teen
			out[ageKey{k.Key + pose, Adult}] = adult
			out[ageKey{k.Key + pose, Legend}] = adult
		}
	}
	return out
}

// standing ones have no front paws to sit on.
var standing = map[string]bool{"penguin": true, "duck": true, "owl": true, "robot": true}

// c is the chest and p the paws of the animal.
var teenBody = []string{
	"#+ccc+#",
	"#++c++#",
	"#+#+#+#",
	"#+#+#+#",
	"#+#+#+#",
	"#p#+#p#",
	"#######",
}

var adultBody = []string{
	".#ccccc#.",
	"#+ccccc+#",
	"#++ccc++#",
	"#o++c++o#",
	"#o#+#+#o#",
	"#o#+#+#o#",
	"#o#p#p#o#",
	"#########",
}

const bodyHalf = 3 // the body of the normal art goes this far to both sides of the middle

// withBody puts the head and the tail on another body.
func (s sprite) withBody(body []string, extra int) sprite {
	n := len(s.rows)
	at := func(y, x int) byte {
		if y < 0 || y >= n || x < 0 || x >= len(s.rows[y]) {
			return '.'
		}
		return s.rows[y][x]
	}
	chest, paw := at(s.neck, s.mid), at(n-2, s.mid-2)
	if chest == '#' || chest == '.' {
		chest = '+'
	}
	if paw == '#' || paw == '.' {
		paw = '+'
	}

	h, w := s.neck+len(body), len(s.rows[0])+2*extra
	grid := make([][]byte, h)
	for y := range grid {
		grid[y] = []byte(strings.Repeat(".", w))
	}
	put := func(y, x int, b byte) {
		if b != '.' && y >= 0 && y < h && x >= 0 && x < w {
			grid[y][x] = b
		}
	}
	mid := s.mid + extra
	// the tail stays at the ground, next to the body
	for y := range n {
		edge := s.mid + bodyHalf
		if y < s.neck {
			edge = s.headEdge(y)
		}
		for x := edge + 1; x < len(s.rows[y]); x++ {
			put(y+h-n, x+2*extra, at(y, x))
		}
	}
	for i, row := range body {
		for x := range len(row) {
			b := row[x]
			switch b {
			case 'c':
				b = chest
			case 'p':
				b = paw
			}
			put(s.neck+i, mid-len(row)/2+x, b)
		}
	}
	for y := range s.neck {
		for x := 0; x <= s.headEdge(y); x++ {
			put(y, x+extra, at(y, x))
		}
	}
	out := sprite{top: s.top, eyes: s.eyes, neck: s.neck, mid: mid}
	for _, r := range grid {
		out.rows = append(out.rows, string(r))
	}
	return out
}

// headEdge is the last pixel of the head in a row, behind it is only the tail.
func (s sprite) headEdge(y int) int {
	row, edge := s.rows[y], s.mid
	for x := s.mid; x < len(row) && x <= s.mid+7; x++ {
		if row[x] != '.' {
			if x > edge+3 { // a gap: that's the tail already
				break
			}
			edge = x
		} else if x > s.mid+4 {
			break
		}
	}
	return edge
}

// taller repeats rows of the belly.
func (s sprite) taller(n int) sprite {
	out := s
	at := s.neck + 2
	out.rows = append([]string{}, s.rows[:at]...)
	for range n {
		out.rows = append(out.rows, s.rows[at-1])
	}
	out.rows = append(out.rows, s.rows[at:]...)
	return out
}

// wider makes the body broader, the head stays.
func (s sprite) wider() sprite {
	out := s
	out.rows = nil
	out.mid++
	for y, r := range s.rows {
		if y < s.neck {
			out.rows = append(out.rows, "."+r+".")
			continue
		}
		l, m := s.mid-1, s.mid+1
		out.rows = append(out.rows, r[:l]+r[l:l+1]+r[l:m+1]+r[m:m+1]+r[m+1:])
	}
	return out
}

// longer makes a lying body longer.
func (s sprite) longer(n int) sprite {
	out := s
	out.rows = nil
	at := s.mid + 8
	for _, r := range s.rows {
		if at < len(r) {
			r = r[:at] + strings.Repeat(r[at:at+1], n) + r[at:]
		}
		out.rows = append(out.rows, r)
	}
	return out
}

// napping closes the eyes and tucks the feet in.
func napping(s sprite) sprite {
	out := s
	out.rows = nil
	for y, r := range s.rows {
		row := []byte(r)
		for x := range row {
			if r[x] != 'e' {
				continue
			}
			in := 1
			if x > s.mid {
				in = -1
			}
			row[x] = r[x+in]
			if row[x] == '#' || row[x] == 'y' {
				row[x] = '+'
			}
			if y > s.eyes {
				row[x], row[x-in] = '#', '#'
			}
		}
		if y != len(s.rows)-2 {
			out.rows = append(out.rows, string(row))
		}
	}
	return out
}

// Legends: wings, a glow and a gem, different for every animal.

type legendary struct {
	aura, gem color.NRGBA
	wings     string
}

var legends = map[string]legendary{
	"dog":     {rgb(0xFFE27A), rgb(0xFF5A6E), "feather"},
	"cat":     {rgb(0xB48CFF), rgb(0x7CF0C8), "moth"},
	"wolf":    {rgb(0x9BD8FF), rgb(0x5AC8FF), "crystal"},
	"fox":     {rgb(0xFF9A4A), rgb(0xFFE066), "flame"},
	"bunny":   {rgb(0xFFB8D8), rgb(0xFF7AB0), "petal"},
	"dragon":  {rgb(0xFF7A5A), rgb(0xFFC83D), "flame"},
	"penguin": {rgb(0xBFF0FF), rgb(0x8AE0FF), "crystal"},
	"duck":    {rgb(0xFFF08A), rgb(0x6CD8A0), "feather"},
	"owl":     {rgb(0xC8B0FF), rgb(0xFFE066), "moth"},
	"axolotl": {rgb(0x8AF0E8), rgb(0xFF8AC8), "petal"},
	"robot":   {rgb(0x8CFF9A), rgb(0x5AFFE0), "crystal"},
	"unicorn": {rgb(0xF0C0FF), rgb(0xFF9AE0), "feather"},
}

// right wings, they start at the body
var wingArt = map[string]struct {
	art string
	pal colors
}{
	"feather": {`
......##
...###--
..#----#
.#---+#.
#---+##.
#--++#..
.#+##...
..#.....`, colors{'#': rgb(0x8A7440), '-': rgb(0xFFFFFF), '+': rgb(0xFFE9A8)}},
	"moth": {`
...####.
..#----#
.#-++--#
#--++--#
#------#
.#-+--#.
.#---#..
..###...`, colors{'#': rgb(0x4A3A78), '-': rgb(0xA98CF0), '+': rgb(0xFFE27A)}},
	"crystal": {`
.....#..
....#-#.
.#.#--#.
#-#--+#.
#--+-+#.
.#-+-+#.
..#-+#..
...##...`, colors{'#': rgb(0x3A78B0), '-': rgb(0xE4F8FF), '+': rgb(0x8AD0F8)}},
	"flame": {`
.....#..
.#..#-#.
#-##--#.
#---+-#.
.#-++-##
.#-+++-#
#-+++-#.
.#####..`, colors{'#': rgb(0xC8402A), '-': rgb(0xFF9A3A), '+': rgb(0xFFE27A)}},
	"petal": {`
....###.
..##--#.
.#---+#.
#--+++#.
.######.
#---+-#.
.#----#.
..####..`, colors{'#': rgb(0xC05A90), '-': rgb(0xFFC0DC), '+': rgb(0xFF90C0)}},
}

// legend draws what is behind the pet.
func (c *canvas) legend(l look, x, neck, top, feet int) {
	k, ok := legends[l.Kind]
	if !ok {
		k = legends["cat"]
	}
	cy := (top + feet) / 2
	for y := cy - 17; y <= cy+17; y++ {
		for i := x - 20; i <= x+20; i++ {
			d := (i-x)*(i-x) + (y-cy)*(y-cy)
			if y < feet && (d < 130 || d < 250 && (i+y)%2 == 0) {
				c.shade(i, y, 1, 1, k.aura, .3)
			}
		}
	}
	w := wingArt[k.wings]
	rows := strings.Split(strings.Trim(w.art, "\n"), "\n")
	up := neck - 4
	if l.Mood == Asleep {
		up = neck - 7
	}
	for y, r := range rows {
		for i, b := range r {
			if v, ok := w.pal[b]; ok {
				c.set(x+5+i, up+y, v)
				c.set(x-5-i, up+y, v)
			}
		}
	}
	for _, p := range [][2]int{{-15, -9}, {16, -12}, {-12, 5}, {17, 2}, {0, -17}} {
		c.set(x+p[0], cy+p[1], rgb(0xFFFFFF))
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			c.set(x+p[0]+d[0], cy+p[1]+d[1], k.aura)
		}
	}
}

// gem is what they carry on the chest.
func (c *canvas) gem(l look, x, neck int) {
	k, ok := legends[l.Kind]
	if !ok {
		return
	}
	gold := rgb(0xFFCB3D)
	c.stamp(x-3, neck, "y.....y\n.yygyy.\n..ggg..\n...g...", colors{'y': gold, 'g': k.gem})
	c.set(x-1, neck+2, mix(k.gem, rgb(0xFFFFFF), .7))
}
