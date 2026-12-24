package pets

import (
	"os"
	"testing"
)

func TestAges(t *testing.T) {
	dir := os.Getenv("PETS_SHEET")
	if dir == "" {
		t.Skip()
	}
	c := newCanvas(15*25, 12*31, 4)
	c.rect(0, 0, c.w, c.h, rgb(0x8FCB6B))
	for y, k := range kinds {
		for s := Baby; s <= Legend; s++ {
			for m, mood := range []Mood{Fine, Sad, Asleep} {
				if s == Legend {
					mood = []Mood{Happy, Fine, Asleep}[m]
				}
				c.pet(11+(int(s-1)*3+m)*25, 28+y*31, look{Kind: k.Key, Color: k.Color, Stage: s, Mood: mood})
			}
		}
	}
	d, _ := c.png()
	os.WriteFile(dir+"/ages.png", d, 0o644)
	p := newCanvas(80*4, 43*4, 5)
	i := 0
	put := func(q *canvas) {
		for y := range 43 {
			for x := range 80 {
				p.set(i%4*80+x, i/4*43+y, q.img.NRGBAAt(x, y))
			}
		}
		i++
	}
	for _, pl := range []string{"underwater", "cave", "stage", "clouds"} {
		put(paint(look{Kind: kinds[i+7].Key, Color: furColors[17+i].Key, Place: pl, Stage: Adult, Hour: 13, Mood: Happy, Food: 80, Item: []string{"chef", "cap", "phones", "antenna"}[i]}))
	}
	for n, e := range []string{"giant", "upside", "side", "mirror", "fly", "jump", "ghost", "invisible", "rainbow", "clone", "disco"} {
		put(paint(look{Kind: kinds[n].Key, Color: furColors[(n*3+17)%24].Key, Stage: []Stage{Kid, Teen, Adult}[n%3], Mood: Fine, Hour: 13, Effect: e, Food: 80, Item: []string{"medal", "star", "", ""}[n%4]}))
	}
	put(paintCatch(look{Kind: "dog", Color: "gold", Stage: Kid, Mood: Happy, Hour: 13}, &Fish{color: 0xFF9A3C}))
	d, _ = p.png()
	os.WriteFile(dir+"/special.png", d, 0o644)
}
