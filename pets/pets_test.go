package pets

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"html/template"
	"image/png"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"strings"
	"testing"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/lib/dstate"
)

var start = time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC)

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestAdvance(t *testing.T) {
	p := newPet(5, "Luna", "fox", "orange", start)
	p.advance(start.Add(6 * time.Hour))
	if p.Stage() != Egg || p.Food != 80 || !near(p.hatching(), 0.5) {
		t.Fatalf("egg: %+v", p)
	}
	// hatches after 6 more hours, then 24 hours as a baby
	p.advance(start.Add(36 * time.Hour))
	if p.Stage() != Baby || !near(p.Food, 80-24*ownFoodPerHour) || !near(p.Joy, 80-24*joyPerHour) || !near(p.Growth, 36) {
		t.Fatalf("baby: %+v", p)
	}
	// alone for a year: hungry and sad, but alive, and it stopped growing when it got hungry
	p.advance(start.Add(24 * 365 * time.Hour))
	if p.Food != 0 || p.Joy != 0 || !near(p.Growth, 12+55/ownFoodPerHour) {
		t.Fatalf("alone: %+v", p)
	}
	old := *p
	if p.advance(start); *p != old {
		t.Fatal("time went backwards")
	}

	s := newPet(0, "Avi", "wolf", "purple", start)
	s.Growth = 50
	s.advance(start.Add(1000 * time.Hour))
	if !near(s.Food, 80-serverFoodPerHour) || !near(s.Growth, 51) {
		t.Fatalf("a downtime should cost one hour: %+v", s)
	}
}

// A pet looked after once a day has to grow up, and steps or one jump have to give the same.
func TestGrowingUp(t *testing.T) {
	p, now := newPet(5, "Luna", "fox", "orange", start), start
	var days []int
	last := Egg
	for day := range 120 {
		now = now.Add(24 * time.Hour)
		p.advance(now)
		for _, a := range actions {
			if p.wants(a) == nil {
				p.receive(a, "x")
			}
		}
		for p.Stage() > last {
			last++
			days = append(days, day)
		}
	}
	if last != Legend || days[4] > 101 {
		t.Fatalf("got %s on days %v", last, days)
	}

	a, b := newPet(5, "", "fox", "", start), newPet(5, "", "fox", "", start)
	for i := range 3000 {
		a.advance(start.Add(time.Duration(i+1) * time.Minute))
	}
	b.advance(start.Add(3000 * time.Minute))
	if !near(a.Food, b.Food) || !near(a.Joy, b.Joy) || !near(a.Growth, b.Growth) {
		t.Fatalf("%+v\n%+v", a, b)
	}
}

func TestServerPetLivesFromChat(t *testing.T) {
	for _, c := range []struct {
		messages int // a day
		low, top float64
	}{{100, 70, 100}, {50, 0, 40}, {0, 0, 1}} {
		conf := defaultConfig()
		p := newPet(0, "Avi", "wolf", "purple", start)
		p.Growth = 20
		for m := 1; m <= 5*24*60; m++ {
			p.advance(start.Add(time.Duration(m) * time.Minute))
			if c.messages > 0 && m%(24*60/c.messages) == 0 {
				p.chat(conf, false)
			}
		}
		if p.Food < c.low || p.Food > c.top {
			t.Errorf("%d messages: food %.1f", c.messages, p.Food)
		}
	}
}

func TestNotice(t *testing.T) {
	conf := defaultConfig()
	p := newPet(0, "Avi", "wolf", "purple", start)
	if s := p.notice(conf, start); s != "" {
		t.Fatal(s)
	}
	p.Growth = 12
	if s := p.notice(conf, start); !strings.Contains(s, "hatched") {
		t.Fatal(s)
	}
	p.Growth = 24 * 3
	if s := p.notice(conf, start); !strings.Contains(s, "Kid") || !strings.Contains(s, "scarf") {
		t.Fatal(s)
	}
	p.Food = 10
	night := time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)
	if s := p.notice(conf, night); s != "" {
		t.Fatal("woke everybody up: " + s)
	}
	if s := p.notice(conf, start); !strings.Contains(s, "hungry") {
		t.Fatal(s)
	}
	if s := p.notice(conf, start.Add(5*time.Hour)); s != "" {
		t.Fatal("told twice: " + s)
	}
	if s := p.notice(conf, start.Add(24*time.Hour)); s == "" {
		t.Fatal("not told the next day")
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{" Mister  Fluff ": "Mister Fluff", "Kätzchen": "Kätzchen", "R2-D2": "R2-D2", "Pip's": "Pip's"} {
		if got, ok := cleanName(in); !ok || got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "  ", "discord.gg/x", "@everyone", "<@123>", "**bold**", "a\u200bb", strings.Repeat("a", 25), "`x`"} {
		if got, ok := cleanName(in); ok {
			t.Errorf("%q should not work, got %q", in, got)
		}
	}
}

func TestButtons(t *testing.T) {
	p := newPet(123456789012345678, "Luna", "fox", "orange", start)
	for _, growth := range []float64{0, 15} {
		p.Growth = growth
		for _, b := range buttons(p)[0].(discordgo.ActionsRow).Components {
			key, owner, ok := parseButton(b.(discordgo.Button).CustomID)
			if !ok || key == "" || owner != p.OwnerID {
				t.Errorf("%+v", b)
			}
		}
	}
	for _, id := range []string{"", "pets:", "pets:feed", "pets:feed:x", "pets:kick:1", "templates-x"} {
		if _, _, ok := parseButton(id); ok {
			t.Errorf("%q should not work", id)
		}
	}
}

func TestForm(t *testing.T) {
	p := newPet(1, "Luna", "fox", "orange", start)
	p.Growth = 15
	c := &card{Embed: &discordgo.MessageEmbed{Title: "x"}, Buttons: buttons(p)}
	contentType, body, err := c.form()
	if err != nil || contentType != "application/json" || !bytes.Contains(body, []byte(`"attachments":[]`)) {
		t.Fatal(contentType, string(body), err)
	}

	c.Picture = []byte("picture")
	contentType, body, err = c.form()
	if err != nil {
		t.Fatal(err)
	}
	_, params, _ := mime.ParseMediaType(contentType)
	r := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	first, _ := r.NextPart()
	var payload struct {
		Attachments []struct{ Filename string }
		Components  []struct {
			Type       int
			Components []struct {
				CustomID string `json:"custom_id"`
			}
		}
	}
	if err := json.NewDecoder(first).Decode(&payload); err != nil || len(payload.Attachments) != 1 || payload.Components[0].Type != 1 || payload.Components[0].Components[0].CustomID != "pets:feed:1" {
		t.Fatalf("%+v %v", payload, err)
	}
	second, _ := r.NextPart()
	data, err := io.ReadAll(second)
	if err != nil {
		t.Fatal(err)
	}
	if second.FormName() != "files[0]" || second.FileName() != pictureName || string(data) != "picture" {
		t.Fatal(second.Header, string(data))
	}
	if _, err := r.NextPart(); err != io.EOF { // without the end Discord takes it for an empty message
		t.Fatal("the form has no end:", err)
	}
}

// Every pet has to be paintable, and everything saved has to be something the database understands.
func TestEverythingPaints(t *testing.T) {
	for _, k := range kinds {
		if colorByKey(k.Color) == nil {
			t.Errorf("%s has no color", k.Key)
		}
		for m := Fine; m <= Asleep; m++ {
			for _, s := range []Stage{Stage(m), Legend} {
				data, err := paint(look{Kind: k.Key, Color: k.Color, Item: items[int(m)].Key, Place: places[int(m)].Key, Stage: s, Mood: m, Hatching: 1, Hour: int(m) * 5}).png()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := png.Decode(bytes.NewReader(data)); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for _, f := range append(newPet(1, "a", "b", "c", start).fields(), defaultConfig().fields()...) {
		if _, err := driver.DefaultParameterConverter.ConvertValue(f); err != nil {
			t.Errorf("%T: %v", f, err)
		}
	}
}

func TestCheck(t *testing.T) {
	c := defaultConfig()
	c.Pictures = " https://a.b/1.png \n\n https://a.b/2.png "
	if s := c.check(); s != "" || c.picture(Egg) != "https://a.b/1.png" || c.picture(Legend) != "https://a.b/2.png" {
		t.Fatal(s, c.Pictures)
	}
	for _, change := range []func(c *Config){
		func(c *Config) { c.Pictures = "http://a.b/1.png" }, func(c *Config) { c.Kind = "x" }, func(c *Config) { c.Item = "x" }, func(c *Config) { c.Place = "x" },
		func(c *Config) { c.Timezone = "Mars" }, func(c *Config) { c.Name = "@everyone" }, func(c *Config) { c.Pictures = strings.Repeat("https://a.b/1 ", 7) },
	} {
		c := defaultConfig()
		if change(c); c.check() == "" {
			t.Errorf("should not work: %+v", c)
		}
	}
}

func TestPage(t *testing.T) {
	tmpl, err := template.New("").Funcs(template.FuncMap{
		"checkbox":               func(name, id, desc string, on bool) template.HTML { return template.HTML(fmt.Sprint(id, on)) },
		"textOnlyChannelOptions": func([]dstate.ChannelState, int64, bool, string) string { return "" },
	}).Parse(pageHTML + `{{define "cp_head"}}{{end}}{{define "cp_alerts"}}{{end}}{{define "cp_footer"}}{{end}}`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	err = tmpl.ExecuteTemplate(&out, "cp_pets", map[string]any{
		"Pets": defaultConfig(), "PetKinds": kinds, "PetColors": furColors, "PetItems": items, "PetStages": stageNames, "PetPlaces": places, "PetCount": 3,
		"ActiveGuild": struct {
			ID       int64
			Channels []dstate.ChannelState
		}{ID: 42},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`value="wolf" selected`, `value="purple" selected`, `"/manage/42/pets/preview.png?`, `from Legend`, `value="garden" selected`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
}

// A step is skipped as soon as its first column or table is there, so every step may only add one
// thing. And every column of a pet has to be added somewhere, for both tables.
func TestSchema(t *testing.T) {
	all := ""
	for _, s := range dbSchemas {
		if strings.Count(s, "ADD COLUMN")+strings.Count(s, "CREATE TABLE")+strings.Count(s, "CREATE INDEX") > 1 {
			t.Error("more than one thing in a step: " + s)
		}
		all += s
	}
	for _, table := range []string{"pets", "pets_stable"} {
		_, create, _ := strings.Cut(all, "CREATE TABLE IF NOT EXISTS "+table+" (")
		create, _, _ = strings.Cut(create, ");")
		for _, c := range strings.Split(petColumns, ", ") {
			if !strings.Contains(create, "\t"+c+" ") && !strings.Contains(all, "ALTER TABLE "+table+" ADD COLUMN IF NOT EXISTS "+c+" ") {
				t.Errorf("%s has no column %s", table, c)
			}
		}
	}
}
