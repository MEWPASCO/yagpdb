package pets

import (
	"bytes"
	"fmt"
	"image/gif"
	"math/rand"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

// Everything that is unlocked needs a goal that gives exactly that, and the other way round.
func TestGoals(t *testing.T) {
	gives := map[string]string{}
	seen := map[string]bool{}
	for _, g := range goals {
		if seen[g.Key] || g.need < 1 || len(g.rewards) == 0 {
			t.Errorf("%s: twice, or without a need or a reward", g.Key)
		}
		seen[g.Key] = true
		for _, r := range g.rewards {
			if thingName(r) == "" {
				t.Errorf("%s: unknown reward %s", g.Key, r)
			}
			gives[r] = g.Key
		}
	}
	check := func(key, goal string) {
		if goal != "" && gives[key] != goal {
			t.Errorf("%s should come from %s, but comes from %q", key, goal, gives[key])
		}
		if goal == "" && gives[key] != "" && !strings.HasPrefix(key, potionKey) {
			t.Errorf("%s doesn't know its goal %s", key, gives[key])
		}
	}
	for _, it := range items {
		check(itemKey+it.Key, it.Goal)
	}
	for _, it := range places {
		check(placeKey+it.Key, it.Goal)
	}
	for _, c := range furColors {
		check(colorKey+c.Key, c.Goal)
	}
	for _, k := range kinds {
		check(kindKey+k.Key, k.Goal)
	}
	if len(kinds) > 25 || len(goals) > 60 {
		t.Error("too many")
	}
}

// Every number a goal looks at has to be reachable.
func TestStats(t *testing.T) {
	mine := things{}
	for _, f := range finds {
		mine[findKey+f.Key] = 1
	}
	for _, f := range fishes {
		mine[fishKey+f.Key] = 1
	}
	for _, x := range tricks {
		mine[trickKey+x.Key] = 1
	}
	for _, f := range furniture {
		mine[roomKey+f.Key] = 1
	}
	for _, k := range kinds {
		mine[hadKey+k.Key] = 1
		mine[dexKey+k.Key+":shiny"] = 1
		for _, p := range patterns {
			mine[dexKey+k.Key+":"+p.Key] = 1
		}
	}
	got := map[string]bool{}
	for _, g := range reached(mine) {
		got[g.Key] = true
	}
	for _, key := range []string{"collector", "aquarium", "superstar", "decorator", "zoo", "friend", "myth"} {
		if !got[key] {
			t.Errorf("%s isn't reached with everything", key)
		}
	}
	for _, g := range goals {
		mine[statKey+g.stat] = 5000
	}
	if n := len(reached(mine)); n != len(goals) {
		t.Errorf("%d of %d goals", n, len(goals))
	}
	for _, g := range goals {
		mine[goalKey+g.Key] = 1
	}
	if len(reached(mine)) != 0 {
		t.Error("reached twice")
	}

	mine[titleKey+"racer"] = 1
	for _, m := range []things{nil, mine} {
		c := goalsCard(5, m, "news")
		if n := len([]rune(c.Embed.Description)); n > 4096 {
			t.Error("too long", n)
		}
		for _, b := range c.Buttons {
			menu := b.(discordgo.ActionsRow).Components[0].(discordgo.SelectMenu)
			if len(menu.Options) > 25 {
				t.Error("menu", len(menu.Options))
			}
		}
	}
	if !strings.Contains(mine.title(), "Speedster") {
		t.Error("title")
	}
	if text := goalsCard(5, nil, "").Embed.Description; strings.Contains(text, "Retro") || !strings.Contains(text, "0 of 4 found") {
		t.Error("secrets should stay secret")
	}
	if n := len([]rune(album(mine, "x").Description)); n > 4096 {
		t.Error("album too long", n)
	}
}

func TestQuests(t *testing.T) {
	used := map[string]bool{}
	for d := range 300 { // without a server pet nobody has to look after it, and the others stay the same
		at := start.AddDate(0, 0, d)
		with, without := questsAt(1, at, true), questsAt(1, at, false)
		if without[2].stat == serverQuest || with[2].stat != serverQuest && fmt.Sprint(with) != fmt.Sprint(without) || with[0] != without[0] || with[1] != without[1] {
			t.Fatal(with, without)
		}
	}
	for d := range 300 {
		at := start.AddDate(0, 0, d)
		q := questsAt(1, at, true)
		if len(q) != 3 || q[0].stat == q[1].stat || q[1].stat == q[2].stat || fmt.Sprint(q) != fmt.Sprint(questsAt(1, at.Add(5*time.Hour), true)) {
			t.Fatal(q)
		}
		for _, x := range q {
			used[x.stat] = true
		}
	}
	if len(used) != len(soloQuests)+len(socialQuests) {
		t.Error("some never come", used)
	}
}

func TestStreak(t *testing.T) {
	if nextStreak(1, 0, 20000) != 1 || nextStreak(19999, 6, 20000) != 7 || nextStreak(20000, 6, 20000) != 0 || nextStreak(19998, 6, 20000) != 1 {
		t.Fatal("streak")
	}
	berlin, _ := time.LoadLocation("Europe/Berlin")
	a, b := time.Date(2027, 3, 27, 23, 59, 0, 0, berlin), time.Date(2027, 3, 28, 23, 59, 0, 0, berlin) // the clock changes
	if dayNumber(b)-dayNumber(a) != 1 {
		t.Fatal("days")
	}
	if dailyCoins(1) != 12 || dailyCoins(500) != 30 {
		t.Fatal("coins")
	}
}

func TestFish(t *testing.T) {
	r, got := rand.New(rand.NewSource(1)), map[string]int{}
	for range 20000 {
		got[pickFish(r).Key]++
	}
	for _, f := range fishes {
		if got[f.Key] == 0 {
			t.Errorf("never: %s", f.Key)
		}
	}
	if got["golden"] > got["koi"] || got["koi"] > got["sardine"] {
		t.Error(got)
	}
}

func TestDigging(t *testing.T) {
	board := newBoard(rand.New(rand.NewSource(3)))
	if len(board) != 10 || strings.Count(board, "T") != 1 {
		t.Fatal(board)
	}
	for i, n := range []int{4, 0, 8} {
		after, s, over, err := digAt(board, n)
		if err != nil || s.emoji == "" || over != (i == 2) {
			t.Fatal(i, err, s, over)
		}
		if _, _, _, err := digAt(after, n); err == nil {
			t.Fatal("dug twice at the same spot")
		}
		if i < 2 {
			card := digCard(5, "Luna", after, "x")
			for y, row := range card.Buttons {
				for x, b := range row.(discordgo.ActionsRow).Components {
					b := b.(discordgo.Button)
					if key, owner, ok := parseButton(b.CustomID); !ok || owner != 5 || digSpot(key) != y*3+x {
						t.Error(b.CustomID)
					}
					if !b.Disabled && b.Emoji.Name != "🟫" {
						t.Error("that gives it away")
					}
				}
			}
		}
		board = after
	}
	if _, _, _, err := digAt(board, 1); err == nil {
		t.Fatal("a fourth try")
	}
	if _, _, _, err := digAt("", 1); err == nil {
		t.Fatal("no board")
	}
}

func TestPotionsAndTricks(t *testing.T) {
	for _, p := range potions {
		if potionTexts[p.Key] == "" || potionByKey(p.Name) == nil || potionByKey(p.Key) == nil {
			t.Error(p.Key)
		}
	}
	p := newPet(5, "Luna", "fox", "orange", start)
	p.Growth, p.Potion, p.PotionUntil = 100, "giant", start.Add(time.Hour)
	if p.look(Fine, start, nil).Effect != "giant" || p.look(Fine, start.Add(2*time.Hour), nil).Effect != "" {
		t.Error("potion")
	}
	p.stunt, p.stuntPlace = "fly", "space"
	if l := p.look(Fine, start, nil); l.Effect != "fly" || l.Place != "space" {
		t.Error("trick")
	}
	// drawing must work for everything, whatever is combined
	for _, k := range kinds {
		for st := Egg; st <= Legend; st++ {
			for _, e := range []string{"giant", "upside", "side", "mirror", "fly", "jump", "ghost", "invisible", "rainbow", "clone", "disco"} {
				if _, err := paint(look{Kind: k.Key, Color: k.Color, Stage: st, Effect: e, Mood: Mood(int(st) % 5), Item: "wizard"}).png(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestRace(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	wins := map[string]int{}
	var all []*runner
	for range 2000 {
		all = nil
		for i, n := range strangers[:raceMin] {
			s := stranger(r, n)
			if i == 0 {
				s.look.Mood = Happy
			}
			all = append(all, s)
		}
		order := run(r, all)
		wins[order[0].name]++
		for i, x := range order {
			if x.at[raceFrames] < 1 || x.at[0] != 0 {
				t.Fatal("somebody never arrives", x.at)
			}
			if i > 0 && x.time < order[i-1].time {
				t.Fatal("order")
			}
		}
	}
	for n, w := range wins {
		if w < 300 || w > 900 {
			t.Errorf("not fair: %s %d", n, w)
		}
	}
	for i, k := range []string{"unicorn", "robot"} {
		all = append(all, &runner{name: k, look: look{Kind: k, Color: []string{"rainbow", "lava"}[i], Stage: []Stage{Legend, Adult}[i], Item: "crown"}})
	}
	run(r, all)
	data, err := raceGif(all)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) != raceFrames+1 {
		t.Fatal(err)
	}
	t.Logf("%d KB, %v", len(data)/1024, g.Config)
	if len(data) > 4<<20 {
		t.Error("too big")
	}
	if dir := os.Getenv("PETS_SHEET"); dir != "" {
		os.WriteFile(dir+"/race.gif", data, 0o644)
		for _, f := range []int{0, 18, raceFrames} {
			d, _ := paintRace(all, f).png()
			os.WriteFile(fmt.Sprintf("%s/race%d.png", dir, f), d, 0o644)
		}
	}
}

func TestSurprises(t *testing.T) {
	for _, s := range surprises {
		if s.coins == 0 && !s.find && !s.potion {
			t.Error("nothing in it: " + s.title)
		}
	}
	if key, _, ok := parseButton(buttonPrefix + "catch:9223372036854775807"); !ok || key != "catch" {
		t.Error("button")
	}
}

func TestSubcommands(t *testing.T) {
	src, err := os.ReadFile("commands.go")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(src), "own := []*commands.YAGCommand{")
	list, _, _ := strings.Cut(rest, "}")
	if n := strings.Count(list, "cmd") + len(actions); n > 25 {
		t.Errorf("%d subcommands, Discord allows 25", n)
	}
}
