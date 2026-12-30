package pets

import (
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

func TestShape(t *testing.T) {
	p := newPet(5, "Pip", "fox", "orange", start)
	check := func(want string) {
		t.Helper()
		if s, owner := shape(buttons(p)); s != want || owner != 5 {
			t.Errorf("%q %d, not %q", s, owner, want)
		}
		// and how it comes back from Discord
		data, _ := json.Marshal(map[string]any{"id": "1", "channel_id": "2", "components": buttons(p)})
		m := &discordgo.Message{}
		if err := json.Unmarshal(data, m); err != nil {
			t.Fatal(err)
		}
		if s, owner := shape(m.Components); s != want || owner != 5 {
			t.Errorf("from Discord: %q %d, not %q", s, owner, want)
		}
	}
	check("egg")
	p.Growth = 15
	check("home")
	p.Walking = true
	check("walk")

	if s, _ := shape(guideCard("-", guidePages).Buttons); s != "" {
		t.Error("the guide is no pet: " + s)
	}
	if s, _ := shape(adoptCard(nil).Buttons); s != "" {
		t.Error("an egg to adopt is no pet yet: " + s)
	}
}

func TestOutdated(t *testing.T) {
	now := time.Now()
	id := func(ago time.Duration) int64 { return (now.Add(-ago).UnixMilli() - 1420070400000) << 22 }
	p := newPet(5, "Pip", "fox", "orange", now)
	p.Growth = 15
	young, old := id(2*time.Hour), id(50*time.Hour)
	for i, x := range []struct {
		m    liveMessage
		same bool
		want int
	}{
		{liveMessage{1, young, now, "egg"}, true, 1},                      // hatched: always
		{liveMessage{1, old, now, "egg"}, true, 1},                        // also an old one
		{liveMessage{1, young, now.Add(-2 * time.Hour), "home"}, true, 0}, // nothing new
		{liveMessage{1, young, now.Add(-2 * time.Hour), "home"}, false, 1},
		{liveMessage{1, young, now.Add(-time.Minute), "home"}, false, 0}, // somebody just clicked
		{liveMessage{1, old, now.Add(-2 * time.Hour), "home"}, false, 0},
	} {
		if got := outdated([]liveMessage{x.m}, p, now, x.same); len(got) != x.want {
			t.Errorf("%d: %d messages", i, len(got))
		}
	}
	all := parseLive(map[string]string{"7:10": "100 egg", "7:30": "100 home", "8:20": "100 walk", "x": "y"})
	if len(all) != 3 || all[0].id != 30 || all[1].channelID != 8 || all[2].shape != "egg" {
		t.Error(all)
	}
}

func TestFreeNames(t *testing.T) {
	r, used := rand.New(rand.NewSource(1)), map[string]bool{}
	for range len(babyNames)*2 + 5 {
		name := freeName(r, used)
		if _, ok := cleanName(name); !ok || used[strings.ToLower(name)] {
			t.Fatal(name)
		}
		used[strings.ToLower(name)] = true
	}
	used = map[string]bool{"luna": true, "retro": true}
	if checkName("LUNA", used, r) == nil || checkName("Retro", used, r) != nil || checkName("Mia", used, r) != nil {
		t.Error("wrong names")
	}
	if len(used) != 2 {
		t.Error("the ideas are not taken yet")
	}
}

func TestNameWindow(t *testing.T) {
	w := nameWindow()
	key, _, ok := parseButton(w.Data.CustomID)
	label := w.Data.Components[0].(discordgo.Label)
	if !ok || key != "adopt" || len(label.Label) > 45 || len(label.Description) > 100 || len(w.Data.Title) > 45 {
		t.Error("Discord won't take that")
	}
	for _, row := range guideCard("-", guidePages).Buttons {
		if len(row.(discordgo.ActionsRow).Components) > 5 {
			t.Error("too many buttons in a row")
		}
	}
}

func TestFeeling(t *testing.T) {
	p := newPet(5, "Pip", "fox", "orange", start)
	for _, m := range []Mood{Fine, Happy, Hungry, Sad, Asleep} {
		if p.feeling(m) == "" {
			t.Error("no words for a mood", m)
		}
	}
	p.Food = 5
	if a, b := p.feeling(Asleep), p.feeling(Happy); a == "😴 Asleep" || a == b {
		t.Error(a, b)
	}
	p.trick = "Backflip"
	if !strings.Contains(p.feeling(Happy), "Backflip") {
		t.Error("the trick has no name")
	}
}
