package wrapped

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

func TestLook(t *testing.T) {
	const afk = 9
	in := func(user, channel int64) discordgo.VoiceState {
		return discordgo.VoiceState{UserID: user, ChannelID: channel}
	}
	deaf := in(4, 1)
	deaf.SelfDeaf = true
	m := look([]discordgo.VoiceState{
		in(3, 1), in(1, 1), in(2, 1), deaf, // three talk, one is deafened
		in(5, 2), in(100, 2), // alone with a bot
		in(6, 3), in(7, 3), // 7 turned it off
		in(8, afk), in(10, afk), in(11, 0),
	}, afk, map[int64]bool{7: true}, map[int64]bool{100: true})

	if want := []int64{1, 2, 3, 4, 5, 6}; !slices.Equal(m.users, want) {
		t.Error("users", m.users, want)
	}
	slices.Sort(m.together)
	if want := []int64{1, 2, 3, 6}; !slices.Equal(m.together, want) {
		t.Error("together", m.together, want)
	}
	if !slices.Equal(m.a, []int64{1, 1, 2}) || !slices.Equal(m.b, []int64{2, 3, 3}) {
		t.Error("pairs", m.a, m.b)
	}
	if e := look(nil, 0, nil, nil); len(e.users) != 0 {
		t.Error("nobody is there", e)
	}
}

func TestToday(t *testing.T) {
	// the new year starts in the server's time zone
	if got := today(time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)); got != "2027-01-01" {
		t.Error(got)
	}
}

func TestOverview(t *testing.T) {
	if e := overview(2027, 12, 135, false); !strings.Contains(e.Description, "2 h 15 min") || !strings.Contains(e.Title, "2027") {
		t.Error(e)
	}
	if e := overview(2027, 0, 5, true); !strings.Contains(e.Description, "not counting you") {
		t.Error(e)
	}
}
