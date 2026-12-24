package pets

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

// With PETS_SHEET=folder this writes pictures with many pets, to look at them.
func TestSheet(t *testing.T) {
	dir := os.Getenv("PETS_SHEET")
	if dir == "" {
		t.Skip("PETS_SHEET not set")
	}
	write := func(name string, cols int, pics ...*canvas) {
		var out *image.NRGBA
		for i, p := range pics {
			data, err := p.png()
			if err != nil {
				t.Fatal(err)
			}
			m, _ := png.Decode(bytes.NewReader(data))
			b := m.Bounds()
			if out == nil {
				out = image.NewNRGBA(image.Rect(0, 0, cols*b.Dx(), (len(pics)+cols-1)/cols*b.Dy()))
			}
			at := image.Pt(i%cols*b.Dx(), i/cols*b.Dy())
			draw.Draw(out, image.Rectangle{at, at.Add(b.Size())}, m, image.Point{}, draw.Src)
		}
		f, err := os.Create(dir + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, out); err != nil {
			t.Fatal(err)
		}
	}

	// all poses, a lot smaller scenes
	poses := newCanvas(230, len(kinds)*24, 6)
	poses.rect(0, 0, poses.w, poses.h, rgb(0x8FCB6B))
	for y, k := range kinds {
		for x, l := range []look{{Mood: Fine}, {Mood: Happy}, {Mood: Sad}, {Mood: Hungry}, {Mood: Asleep}, {Mood: Happy, Stage: Baby}, {Stage: Kid}, {Mood: Asleep, Stage: Baby},
			{Mood: Sad, Stage: Baby}, {Mood: Happy, Stage: Legend}} {
			if x < 5 {
				l.Stage = Adult
			}
			l.Kind, l.Color = k.Key, k.Color
			poses.pet(10+x*23, 22+y*24, l)
		}
	}
	write("poses.png", 1, poses)

	wear := newCanvas(len(items)*20, len(kinds)*26, 4)
	wear.rect(0, 0, wear.w, wear.h, rgb(0x8FB8CB))
	for y, k := range kinds {
		for x, it := range items {
			wear.pet(9+x*20, 24+y*26, look{Kind: k.Key, Color: furColors[(x+y*5)%len(furColors)].Key, Item: it.Key, Stage: []Stage{Adult, Baby}[x/2%2], Mood: []Mood{Happy, Fine, Asleep}[(x+y)%3]})
		}
	}
	write("wear.png", 1, wear)

	var all []string
	for _, f := range furniture {
		all = append(all, f.Key)
	}
	var scenes []*canvas
	for i, p := range places {
		k := kinds[i%len(kinds)]
		for j, h := range []int{13, 19, 22} {
			l := look{Kind: k.Key, Color: k.Color, Place: p.Key, Stage: Adult, Hour: h, Food: []float64{90, 40, 10}[j], Mood: []Mood{Happy, Fine, Hungry}[j]}
			if j > 0 {
				l.Furniture = all
				l.Season = []season{0, christmas, halloween}[j]
			}
			scenes = append(scenes, paint(l))
		}
	}
	write("places.png", 3, scenes...)

	dog, cat := look{Kind: "dog", Color: "gold", Stage: Adult, Mood: Happy, Hour: 13, Place: "beach", Food: 90}, look{Kind: "cat", Color: "ocean", Item: "flower", Stage: Teen, Mood: Happy}
	away := dog
	away.Away = true
	write("other.png", 3, paint(dog, cat), paint(away), paint(look{Color: "purple", Hour: 13}), paint(look{Color: "ocean", Hour: 19, Hatching: .4, Place: "snow"}),
		paint(look{Color: "candy", Hour: 13, Hatching: .95}), paint(look{Kind: "bunny", Color: "blossom", Season: easter, Hour: 13, Stage: Baby, Mood: Happy, Food: 90}))

	var many []look
	for i := range 18 {
		many = append(many, look{Kind: kinds[i%7].Key, Color: furColors[(i*5)%len(furColors)].Key, Stage: Stage(i*7%6 + 0), Mood: []Mood{Happy, Fine, Sad}[i%3], Item: items[i%len(items)].Key})
	}
	write("garden.png", 1, paintAll(many, 13, christmas))
}

func BenchmarkPicture(b *testing.B) {
	for b.Loop() {
		data, _ := paint(look{Kind: "dragon", Color: "galaxy", Item: "crown", Stage: Legend, Mood: Happy, Food: 90}).png()
		b.ReportMetric(float64(len(data)), "bytes")
	}
}
