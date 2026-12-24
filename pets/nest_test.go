package pets

import (
	"math/rand"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

func TestEggOfTwo(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	a, b := newPet(1, "Rex", "wolf", "ocean", start), newPet(2, "Mochi", "cat", "pink", start)
	a.Pattern, a.Family = "spots", "🐺 Old|🐺 Older|||🐺 x|🐺 y"
	other, mixed, spots, shiny := 0, 0, 0, 0
	const n = 20000
	for range n {
		p := egg(r, a, b, 2, map[string]bool{"pebble": true}, start)
		if p.Name == "Pebble" || p.OwnerID != 2 || kindByKey(p.Kind) == nil || colorByKey(p.Color) == nil || p.BirthColor != p.Color || p.Stage() != Egg || p.hatching() != 0 {
			t.Fatalf("%+v", p)
		}
		if _, ok := cleanName(p.Name); !ok {
			t.Fatal(p.Name)
		}
		if f := p.family(); len(f) != 6 || f[0] != "🐺 Rex" || f[1] != "🐱 Mochi" || f[2] != "🐺 Old" || f[4] != "" {
			t.Fatal(f)
		}
		other += b2i(p.Kind != "wolf" && p.Kind != "cat")
		mixed += b2i(strings.HasPrefix(p.Color, mixPrefix))
		spots += b2i(p.Pattern == "spots")
		shiny += b2i(p.Shiny)
	}
	if other < n*3/100 || other > n*6/100 || mixed < n*28/100 || mixed > n*32/100 || spots < n*40/100 || spots > n*45/100 || shiny < n/200 || shiny > n*2/100 {
		t.Error(other, mixed, spots, shiny)
	}
	// mixed parents still give colors that exist
	a.Color, b.Color = "mix-ocean-pink", "mix-lava-ice"
	for range 1000 {
		if c := egg(r, a, b, 1, nil, start).Color; colorByKey(c) == nil {
			t.Fatal(c)
		}
	}
	for _, bad := range []string{"mix-", "mix-ocean", "mix-ocean-x", "mix-ocean-pink-red", "mix-mix-a"} {
		if colorByKey(bad) != nil {
			t.Error(bad)
		}
	}
	if newPet(1, "", "cat", "", start).ownsColor(colorByKey("mix-ocean-pink"), nil) {
		t.Error("everybody could pick a mixed color")
	}
}

func TestNestTime(t *testing.T) {
	p := egg(rand.New(rand.NewSource(1)), newPet(1, "a", "cat", "red", start), newPet(2, "b", "cat", "red", start), 1, nil, start)
	p.nap(start.Add(36 * time.Hour))
	if !near(p.hatching(), .5) || p.Stage() != Egg {
		t.Fatal(p.hatching())
	}
	p.nap(start.Add(1000 * time.Hour)) // doesn't grow up alone
	if p.Growth != eggHours || p.Stage() != Baby || !strings.Contains(p.napText(start), "Ready") {
		t.Fatalf("%+v", p)
	}
}

func TestAdopting(t *testing.T) {
	r, kindsSeen, colorsSeen := rand.New(rand.NewSource(1)), map[string]bool{}, map[string]bool{}
	for range 2000 {
		p := surpriseEgg(r, 1, "Luna", nil, start)
		kindsSeen[p.Kind], colorsSeen[p.Color] = true, true
		if g := kindByKey(p.Kind).Goal; g != "" || colorByKey(p.Color).Special {
			t.Fatal("has to be unlocked", p.Kind, p.Color)
		}
	}
	if len(kindsSeen) != 7 || len(colorsSeen) != 11 {
		t.Error(kindsSeen, colorsSeen)
	}
	duck := false
	for range 200 {
		duck = duck || surpriseEgg(r, 1, "Luna", things{kindKey + "duck": 1}, start).Kind == "duck"
	}
	if !duck {
		t.Error("an unlocked animal never comes")
	}

	small, big, born := newPet(1, "a", "cat", "red", start), newPet(1, "b", "cat", "red", start), newPet(1, "c", "cat", "red", start)
	big.Growth, born.Family = 30*24, "x|y||||"
	if stillGrowing([]*Pet{big, small}) != small || stillGrowing([]*Pet{big, born}) != nil || stillGrowing(nil) != nil {
		t.Error("one at a time")
	}
	if restLeft(things{nestKey: 100}, 110) != 20 || restLeft(things{nestKey: 100}, 130) != 0 || restLeft(nil, 100) != 0 {
		t.Error("rest")
	}
	if u, f, ok := parseAsk("12:34"); !ok || u != 12 || f != 34 {
		t.Error("ask")
	}
	if _, _, ok := parseAsk(""); ok {
		t.Error("empty ask")
	}
}

func TestCollection(t *testing.T) {
	mine := things{hadKey + "cat": 1}
	if mine.dexCount() != 1 || dexSize() != 96 {
		t.Fatal(mine.dexCount(), dexSize())
	}
	p := newPet(1, "a", "wolf", "red", start)
	p.Pattern, p.Shiny = "heart", true
	for _, k := range p.dexKeys() {
		mine[k] = 1
	}
	if mine.dexCount() != 3 || mine.patternCount() != 1 || mine.shinyCount() != 1 {
		t.Fatal(mine.dexCount())
	}
	for _, key := range []string{"egg", "birth"} {
		if _, _, ok := parseButton(buttonPrefix + key + ":5"); !ok {
			t.Error(key)
		}
	}
}

// Every command in the guide has to exist, and every page has to fit and be reachable.
func TestGuide(t *testing.T) {
	src := ""
	for _, f := range []string{"commands.go", "nest.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src += strings.ToLower(string(b))
	}
	for _, a := range actions {
		src += `"` + a.Key + `"`
	}
	for _, p := range append(slices.Clone(guidePages), alone) {
		if len([]rune(p.title)) > 100 || len([]rune(p.short)) > 100 {
			t.Error("too long for the menu", p.title)
		}
	}
	cards := []*card{}
	for _, all := range [][]page{pagesFor(true), pagesFor(false)} {
		cards = append(cards, guideCard("--", all))
		for n := range all {
			cards = append(cards, guidePage(n, "--", all))
		}
	}
	if last := guidePage(99, "--", pagesFor(false)); strings.Contains(strings.ToLower(last.Embed.Title+last.Embed.Description), "server") || guidePages[len(guidePages)-1].title != "The server pet" {
		t.Error("the page of the server pet", last.Embed)
	}
	for _, c := range cards {
		text := c.Embed.Description
		if len([]rune(text)) > 4096 || strings.ContainsAny(text, "«»") || strings.Contains(text, `\u`) || strings.Count(text, "`")%2 != 0 {
			t.Error(text)
		}
		for _, m := range regexp.MustCompile("`--(?:(?:mypet|nest|pet) )?([a-z]+)").FindAllStringSubmatch(text, -1) {
			if m[1] != "mypet" && m[1] != "nest" && m[1] != "pet" && !strings.Contains(src, `"`+m[1]+`"`) {
				t.Error("no command", m[0])
			}
		}
		ids := map[string]bool{}
		for _, row := range c.Buttons {
			for _, x := range row.(discordgo.ActionsRow).Components {
				id, off := "", false
				switch x := x.(type) {
				case discordgo.Button:
					id, off = x.CustomID, x.Disabled
				case discordgo.SelectMenu:
					id = x.CustomID
					if len(x.Options) != len(guidePages) || len(x.Options) > 25 {
						t.Error("menu")
					}
				}
				if _, _, ok := parseButton(id); !ok && !off || ids[id] {
					t.Error("button", id)
				}
				ids[id] = true
			}
		}
	}
}

func TestWildEgg(t *testing.T) {
	locked, rare, pattern, shiny := 0, 0, 0, 0
	const n = 20000
	for i := range int64(n) {
		p, other := wildEgg(i, 1, "a", nil, start), wildEgg(i, 2, "b", things{kindKey + "duck": 1}, start)
		if p.Color != other.Color {
			t.Fatal("the picture would show the wrong color")
		}
		if left := eggHours - p.Growth; left < 8 || left > 24 || p.hatching() != 0 {
			t.Fatal("hatches after", left)
		}
		c := colorByKey(p.Color)
		if c.Goal != "" || c.Season != always {
			t.Fatal(p.Color)
		}
		locked += b2i(kindByKey(p.Kind).Goal != "")
		rare += b2i(c.Special)
		pattern += b2i(p.Pattern != "")
		shiny += b2i(p.Shiny)
	}
	if locked < n*4/100 || locked > n*9/100 || rare < n*13/100 || rare > n*17/100 || pattern < n*33/100 || pattern > n*37/100 || shiny < n*2/100 || shiny > n*4/100 {
		t.Error(locked, rare, pattern, shiny)
	}
}

func TestCharacters(t *testing.T) {
	a, lazy, shy := newPet(1, "a", "cat", "red", start), newPet(1, "b", "cat", "red", start), newPet(1, "c", "cat", "red", start)
	lazy.Trait, shy.Trait = "lazy", "shy"
	for _, p := range []*Pet{a, lazy, shy} {
		p.Growth, p.Joy = 100, 30
		p.advance(start.Add(24 * time.Hour))
		p.receive(actionByKey("cuddle"), "x")
	}
	if lazy.Food <= a.Food || shy.Joy <= a.Joy {
		t.Error(a, lazy, shy)
	}
	for _, x := range traits {
		if x.bonus == "" || len(x.texts) < 3 || traitByKey(x.Key) == nil {
			t.Error(x.Key)
		}
	}
	r := rand.New(rand.NewSource(1))
	for range 1000 {
		if d := momentPause(r, "lazy"); d < 48*time.Hour || d > 120*time.Hour {
			t.Fatal(d)
		}
	}
	for _, m := range moments {
		if m.potion != "" && potionByKey(m.potion) == nil || !strings.Contains(m.text, "{pet}") {
			t.Error(m.text)
		}
	}
	// the hints of an egg change while it waits
	egg, seen := surpriseEgg(r, 1, "Luna", nil, start), map[string]bool{}
	for h := range 30 {
		egg.advance(start.Add(time.Duration(h) * time.Hour))
		if egg.Stage() == Egg {
			seen[egg.hint()] = true
		}
	}
	if len(seen) != 4 || egg.Stage() != Baby {
		t.Error(seen, egg.Stage())
	}
}

func TestMarksSheet(t *testing.T) {
	dir := os.Getenv("PETS_SHEET")
	if dir == "" {
		t.Skip()
	}
	c := newCanvas(8*27, len(kinds)*28, 4)
	c.rect(0, 0, c.w, c.h, rgb(0x8FCB6B))
	for y, k := range kinds {
		for x := range 8 {
			l := look{Kind: k.Key, Color: k.Color, Stage: []Stage{Kid, Adult, Baby, Teen}[(x+y)%4], Mood: []Mood{Fine, Happy}[x%2], Shiny: x >= 6}
			if x < 6 {
				l.Pattern = patterns[x].Key
			} else if x == 7 {
				l.Pattern, l.Color, l.Mood, l.Stage = "stripes", "mix-ocean-pink", Asleep, Legend
			}
			c.pet(12+x*27, 26+y*28, l)
		}
	}
	d, _ := c.png()
	os.WriteFile(dir+"/marks.png", d, 0o644)

	out := newCanvas(80*4, 43*len(places), 4)
	for y, p := range places {
		for x, l := range []look{{Kind: "cat", Color: "black"}, {Kind: "bunny", Color: "white"}, {Kind: "wolf", Color: "grey", Hour: 22}, {Kind: "fox", Color: "brown", Hour: 19}} {
			l.Place, l.Stage, l.Food = p.Key, Adult, 80
			if x < 2 {
				l.Hour = 13
			}
			q := paint(l)
			for j := range 43 {
				for i := range 80 {
					out.set(x*80+i, y*43+j, q.img.NRGBAAt(i, j))
				}
			}
		}
	}
	d, _ = out.png()
	os.WriteFile(dir+"/clear.png", d, 0o644)
	mine := things{}
	for i, k := range kinds {
		if i%3 != 2 {
			mine[hadKey+k.Key] = 1
			mine[dexKey+k.Key+":"+patterns[i%6].Key] = 1
		}
	}
	mine[dexKey+"fox:shiny"] = 1
	d, _ = paintDex(mine).png()
	os.WriteFile(dir+"/dex.png", d, 0o644)
}

// The color in the picture of a wild egg has to be the one that hatches.
func TestRareColorStays(t *testing.T) {
	for color, want := range map[string]bool{"red": true, "ocean": false, "mix-ocean-pink": false} {
		if got := newPet(1, "a", "cat", color, start).canBeLucky(); got != want {
			t.Error(color, got)
		}
	}
	p := newPet(1, "a", "cat", "red", start)
	p.Family = "a|b||||"
	if p.canBeLucky() {
		t.Error("a baby has its color from the parents")
	}
}

// Discord takes 4096 characters, with nothing and with everything reached.
func TestLongCards(t *testing.T) {
	all := things{}
	for _, g := range goals {
		all[goalKey+g.Key] = 1
	}
	for _, f := range finds {
		all[findKey+f.Key] = 100
	}
	for _, f := range fishes {
		all[fishKey+f.Key] = 100
	}
	for _, c := range furColors {
		all[colorKey+c.Key] = 1
	}
	for name, mine := range map[string]things{"nothing": {}, "everything": all} {
		for what, text := range map[string]string{"goals": goalsCard(1, mine, "").Embed.Description, "album": album(mine, "x").Description, "shop": shopCard(1, mine, christmas, "").Embed.Description} {
			if n := len([]rune(text)); n > 4000 {
				t.Errorf("%s with %s: %d", what, name, n)
			}
		}
	}
}
