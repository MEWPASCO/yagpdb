package pets

import (
	"bytes"
	"image/png"
	"math/rand"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.UTC) }

func TestSeasons(t *testing.T) {
	for _, c := range []struct {
		at   time.Time
		want season
	}{
		{date(2026, 12, 24), christmas}, {date(2027, 1, 6), christmas}, {date(2027, 1, 7), always},
		{date(2026, 10, 31), halloween}, {date(2026, 11, 3), always}, {date(2026, 7, 1), always},
		{date(2027, 3, 28), easter}, {date(2027, 4, 4), easter}, {date(2027, 4, 5), always}, {date(2026, 4, 5), easter},
	} {
		if got := seasonAt(c.at); got != c.want {
			t.Errorf("%s: %d, want %d", c.at, got, c.want)
		}
	}
	for y, want := range map[int]string{2024: "03-31", 2025: "04-20", 2026: "04-05", 2027: "03-28", 2038: "04-25"} {
		if got := easterSunday(y, time.UTC).Format("01-02"); got != want {
			t.Errorf("easter %d: %s", y, got)
		}
	}
}

// Everything that can be worn, bought or found needs art, a price that makes sense and a key of its own.
func TestCatalog(t *testing.T) {
	seen := map[string]bool{}
	for _, sh := range shelves {
		for _, it := range sh.list {
			if seen[it.Key] {
				t.Errorf("%s is there twice, buying it would be a guess", it.Key)
			}
			seen[it.Key] = true
			if it.Season != always && it.Price == 0 {
				t.Errorf("%s: seasonal but not sold", it.Key)
			}
		}
	}
	for _, it := range items {
		if _, ok := clothes[it.Key]; !ok {
			t.Errorf("no art for %s", it.Key)
		}
	}
	for _, it := range furniture {
		if _, ok := furnitureArt[it.Key]; !ok && it.Key != "lights" {
			t.Errorf("no art for %s", it.Key)
		}
	}
	for _, k := range kinds {
		for _, pose := range []string{"", " sad", " asleep"} {
			s, ok := sprites[k.Key+pose]
			if !ok {
				t.Errorf("no art for %s%s", k.Key, pose)
				continue
			}
			for _, r := range s.rows {
				if len(r) != len(s.rows[0]) {
					t.Errorf("%s%s: uneven rows", k.Key, pose)
				}
			}
			if want := map[string]int{" asleep": 0}; pose != " asleep" && strings.Count(strings.Join(s.rows, ""), "e") != 4 {
				t.Errorf("%s%s: needs four eye pixels %v", k.Key, pose, want)
			}
		}
		seen := map[string]Stage{}
		for st := Baby; st <= Adult; st++ {
			for _, m := range []Mood{Fine, Sad, Asleep} {
				s := artFor(k.Key, st, m)
				if m != Asleep && strings.Count(strings.Join(s.rows, ""), "e") != 4 {
					t.Errorf("%s %s lost its eyes", k.Key, st)
				}
				for _, r := range s.rows {
					if len(r) != len(s.rows[0]) {
						t.Errorf("%s %s: uneven rows", k.Key, st)
					}
				}
				if m == Fine {
					if other, ok := seen[strings.Join(s.rows, "\n")]; ok {
						t.Errorf("%s looks the same as %s and %s", k.Key, other, st)
					}
					seen[strings.Join(s.rows, "\n")] = st
				}
			}
		}
		if _, ok := legends[k.Key]; !ok {
			t.Errorf("no legend for %s", k.Key)
		}
	}
	if len(items)+1 > 25 || len(furColors) > 25 || len(offers(christmas)) > 25 {
		t.Error("Discord allows 25 choices")
	}
}

func TestOwning(t *testing.T) {
	p := newPet(5, "Luna", "fox", "orange", start)
	p.Growth = 5
	hat, bow, beach := itemByKey("wizard"), itemByKey("bow"), placeByKey("Beach")
	if p.owns(hat, itemKey, nil) || !p.owns(bow, itemKey, nil) || p.owns(beach, placeKey, nil) || p.owns(placeByKey("room"), placeKey, nil) {
		t.Fatal("a baby has a bow and the garden")
	}
	mine := things{itemKey + "wizard": 1, roomKey + "ball": 1}
	p.Item, p.Place = "wizard", "beach"
	if l := p.look(Fine, start, mine); l.Item != "wizard" || l.Place != "" || len(l.Furniture) != 1 {
		t.Fatalf("%+v", l)
	}
	if l := p.look(Fine, start, nil); l.Item != "" {
		t.Fatal("wears something it doesn't have")
	}
	if p.ownsColor(colorByKey("galaxy"), mine) || !p.ownsColor(colorByKey("red"), mine) {
		t.Fatal("colors")
	}
}

func TestWalk(t *testing.T) {
	conf := defaultConfig()
	p := newPet(5, "Luna", "fox", "orange", start)
	if p.walk(conf, start) == nil {
		t.Fatal("an egg went for a walk")
	}
	p.Growth = 5
	if p.walk(conf, date(2026, 12, 1).Add(12*time.Hour)) == nil {
		t.Fatal("walk at night")
	}
	if err := p.walk(conf, start); err != nil || !p.Walking {
		t.Fatal(err)
	}
	if p.walk(conf, start) == nil {
		t.Fatal("two walks at once")
	}
	p.Walking = false
	if p.walk(conf, start.Add(walkTime+walkRest-time.Minute)) == nil || p.walk(conf, start.Add(walkTime+walkRest)) != nil {
		t.Fatal("rest")
	}
}

func TestFinds(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	rare, gifts, found, sum := 0, 0, map[string]int{}, 0
	const n = 20000
	for range n {
		l := findThings(r, nil, always, false)
		sum += l.coins
		switch {
		case l.color != nil:
			rare++
			if l.color.Season != always {
				t.Fatal("wrong season: " + l.color.Key)
			}
		case l.offer != nil:
			gifts++
		case l.find != nil:
			found[l.find.Key]++
			if l.find.Season != always {
				t.Fatal("wrong season: " + l.find.Key)
			}
		}
	}
	if rare < n*3/100 || rare > n*5/100 || gifts < n*5/100 || gifts > n*7/100 || sum/n < 16 || sum/n > 19 {
		t.Fatalf("rare %d, gifts %d, coins %d", rare, gifts, sum/n)
	}
	for _, f := range finds {
		if f.Legend && found[f.Key] > 0 {
			t.Errorf("only for legends: %s", f.Key)
		}
		if f.Season == always && !f.Legend && found[f.Key] == 0 {
			t.Errorf("never found: %s", f.Key)
		}
	}
	seen := map[string]bool{}
	for range 2000 {
		seen[pickFind(r, always, true).Key] = true
	}
	if !seen["phoenix"] || !seen["moonshard"] || !seen["pearl"] || !seen["stick"] {
		t.Error("a legend didn't find everything", seen)
	}
	// somebody with everything still gets something
	all := things{}
	for _, c := range furColors {
		all[colorKey+c.Key] = 1
	}
	for _, o := range offers(christmas) {
		all[o.prefix+o.Key] = 1
	}
	for range 2000 {
		if l := findThings(r, all, christmas, false); l.color != nil || l.offer != nil || l.coins == 0 {
			t.Fatal("got something twice")
		}
	}
	if c := rollEgg(r, christmas); c == nil || c.Key != "candy" {
		t.Fatal("no candy at Christmas")
	}
}

func TestShop(t *testing.T) {
	c := shopCard(5, things{coinsKey: 77, itemKey + "flower": 1}, always, "news")
	text := c.Embed.Description
	for _, want := range []string{"77", "Flower\u2002✅", "Moon", "Aquarium", "news"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(text, "Santa") || !strings.Contains(shopCard(5, nil, christmas, "").Embed.Description, "Santa") {
		t.Error("Santa hat at the wrong time")
	}
	menu := c.Buttons[0].(discordgo.ActionsRow).Components[0].(discordgo.SelectMenu)
	if key, id, ok := parseButton(menu.CustomID); !ok || key != "buy" || id != 5 || len(menu.Options) != len(offers(always))-1 {
		t.Error(menu)
	}
	if offerByKey("santa hat", always) != nil || offerByKey(" Santa Hat ", christmas) == nil || offerByKey("bow", christmas) != nil {
		t.Error("offers")
	}
	all := things{}
	for _, o := range offers(always) {
		all[o.prefix+o.Key] = 1
	}
	menu = shopCard(5, all, always, "").Buttons[0].(discordgo.ActionsRow).Components[0].(discordgo.SelectMenu)
	if len(menu.Options) != len(potions) {
		t.Error("only potions can be bought again")
	}
}

func TestAlbum(t *testing.T) {
	text := album(things{findKey + "gem": 2, findKey + "key": 1, colorKey + "ocean": 1}, "Kim").Description
	for _, want := range []string{"2 of 24", "A real gem ×2", "An old key", "Ocean", "**Rare colors:** 1 of 14"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	full := things{}
	for _, f := range finds {
		full[findKey+f.Key] = 1000
	}
	if n := len([]rune(album(full, "x").Description)); n > 4000 {
		t.Error("too long", n)
	}
}

func TestRankCard(t *testing.T) {
	for link, ok := range map[string]bool{
		"https://rankcard-iota.vercel.app/rank.png?level=1": true, "http://rankcard-iota.vercel.app/x": false, "https://localhost/": false,
		"https://rankcard-iota.vercel.app@evil.example/": false, "https://rankcard-iota.vercel.app.evil.example/": false, "https://rankcard-iota.vercel.app:8080/": false,
	} {
		if (checkRankLink(link) == nil) != ok {
			t.Error(link)
		}
	}
	file := os.Getenv("PETS_RANK")
	if file == "" {
		t.Skip("PETS_RANK not set")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	out, err := onCard(img, look{Kind: "dog", Color: "ocean", Item: "santa", Stage: Adult, Mood: Happy})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(strings.TrimSuffix(file, ".png")+"-pet.png", out, 0o644); err != nil {
		t.Fatal(err)
	}
}
