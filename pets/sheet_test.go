package pets

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

// With PETS_SHEET=file.png this writes one picture with many pets, to look at them.
func TestSheet(t *testing.T) {
	file := os.Getenv("PETS_SHEET")
	if file == "" {
		t.Skip("PETS_SHEET not set")
	}
	var looks []look
	for i, k := range kinds {
		st := []Stage{Adult, Teen, Kid, Baby, Legend, Adult}[i]
		looks = append(looks,
			look{Kind: k.Key, Color: k.Color, Stage: Adult, Mood: Fine, Hour: 13, Food: 80},
			look{Kind: k.Key, Color: []string{"purple", "white", "pink", "brown", "red", "black"}[i], Item: []string{"scarf", "glasses", "bow", "bow", "crown", "hat"}[i], Stage: st, Mood: Happy, Hour: 19, Food: 100},
			look{Kind: k.Key, Color: k.Color, Stage: Kid, Mood: []Mood{Asleep, Sad, Hungry, Sad, Asleep, Hungry}[i], Hour: 23, Food: 10})
	}
	for i, h := range []float64{0, 0.5, 0.9} {
		looks = append(looks, look{Color: []string{"grey", "purple", "green"}[i], Hour: 12, Hatching: h})
	}
	sheet := image.NewRGBA(image.Rect(0, 0, 3*pictureWidth, (len(looks)+2)/3*pictureHeight))
	for i, l := range looks {
		at := image.Pt(i%3*pictureWidth, i/3*pictureHeight)
		draw.Draw(sheet, image.Rectangle{at, at.Add(image.Pt(pictureWidth, pictureHeight))}, paint(l).img, image.Point{}, draw.Src)
	}
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, sheet); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkPicture(b *testing.B) {
	for b.Loop() {
		data, _ := paint(look{Kind: "dragon", Color: "green", Item: "crown", Stage: Legend, Mood: Happy, Food: 90}).png()
		b.ReportMetric(float64(len(data)), "bytes")
	}
}
