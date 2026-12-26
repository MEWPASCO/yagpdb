package birthdays

import (
	"strings"
	"testing"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/lib/dcmd"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

func at(y int, m time.Month, d int) time.Time {
	loc, err := time.LoadLocation(defaultTimezone)
	if err != nil {
		panic(err)
	}
	return time.Date(y, m, d, 9, 30, 0, 0, loc)
}

func TestParseDate(t *testing.T) {
	now := at(2026, 12, 23)
	good := map[string]Birthday{
		"24 March": {Day: 24, Month: 3}, "March 24th, 1999": {Day: 24, Month: 3, Year: 1999}, "24.3.": {Day: 24, Month: 3},
		"24/03/1999": {Day: 24, Month: 3, Year: 1999}, "1999-03-24": {Day: 24, Month: 3, Year: 1999}, "1. März 2000": {Day: 1, Month: 3, Year: 2000},
		"the 2nd of dez": {Day: 2, Month: 12}, "29.2.": {Day: 29, Month: 2}, "29 Feb 2004": {Day: 29, Month: 2, Year: 2004}, "1999 March 24": {Day: 24, Month: 3, Year: 1999},
	}
	for in, want := range good {
		if got, err := parseDate(in, now); err != nil || got != want {
			t.Errorf("%q: got %+v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "tomorrow", "24", "March", "31.4.", "29 Feb 2003", "3/24", "24.3.99", "24.3.2020", "24.3.2027", "0.1.", "24 March April", "1 2 3 4", "99999999999999999999 March"} {
		if got, err := parseDate(in, now); err == nil {
			t.Errorf("%q should not work, got %+v", in, got)
		}
	}
}

func TestNext(t *testing.T) {
	for _, c := range []struct {
		b    Birthday
		now  time.Time
		days int
		age  int
	}{
		{Birthday{Day: 23, Month: 12, Year: 2000}, at(2026, 12, 23), 0, 26},
		{Birthday{Day: 22, Month: 12, Year: 2000}, at(2026, 12, 23), 364, 27},
		{Birthday{Day: 1, Month: 1}, at(2026, 12, 31), 1, 0},
		{Birthday{Day: 29, Month: 2, Year: 2004}, at(2027, 2, 27), 1, 23},
		{Birthday{Day: 29, Month: 2, Year: 2004}, at(2028, 2, 28), 1, 24},
		{Birthday{Day: 1, Month: 4}, at(2027, 3, 27), 5, 0}, // the clocks change in between
	} {
		day, age := c.b.next(c.now)
		if n := daysUntil(c.now, day); n != c.days || age != c.age {
			t.Errorf("%s on %s: got %d days, age %d", c.b.dateText(), c.now, n, age)
		}
	}
	if d := daysToCelebrate(at(2027, 2, 28)); len(d) != 2 || d[1].Day != 29 {
		t.Error("29 February is forgotten in normal years")
	}
	if d := daysToCelebrate(at(2028, 2, 28)); len(d) != 1 {
		t.Error("29 February is celebrated twice in leap years")
	}
}

func TestPost(t *testing.T) {
	conf := defaultConfig()
	conf.XP = 500
	one := buildPost(conf, []guest{{&discordgo.User{ID: 5, Username: "a", Globalname: "Anna"}, 25}}, at(2026, 12, 23))
	t.Log(one.Content + "\n" + one.Embeds[0].Title + "\n" + one.Embeds[0].Description)
	if one.Content != "<@5>" || !strings.Contains(one.Embeds[0].Title, "Anna") || !strings.Contains(one.Embeds[0].Description, "**Turns:** 25") || one.Embeds[0].Thumbnail == nil {
		t.Errorf("%+v", one)
	}
	conf.Ping, conf.XP = false, 0
	more := buildPost(conf, []guest{{&discordgo.User{ID: 5, Username: "anna"}, 0}, {&discordgo.User{ID: 6, Username: "ben"}, 30}, {&discordgo.User{ID: 7, Username: "cem"}, 0}}, at(2026, 12, 23))
	t.Log(more.Embeds[0].Title + "\n" + more.Embeds[0].Description)
	if more.Content != "" || !strings.Contains(more.Embeds[0].Description, "<@5>, <@6> and <@7>") || !strings.Contains(more.Embeds[0].Description, "**ben turns:** 30") || strings.Contains(more.Embeds[0].Description, "anna turns") {
		t.Errorf("%+v", more)
	}
}

func TestList(t *testing.T) {
	list := []Birthday{{1, 1, 1, 0}, {2, 23, 12, 1990}, {3, 22, 12, 0}, {4, 24, 12, 0}}
	text := listText(list, at(2026, 12, 23))
	t.Log(text)
	if list[0].UserID != 2 || list[1].UserID != 4 || list[2].UserID != 1 || list[3].UserID != 3 || !strings.Contains(text, "tomorrow") {
		t.Errorf("wrong order: %+v", list)
	}
}

func TestYear(t *testing.T) {
	now := at(2027, 2, 28)
	list := []Birthday{{4, 24, 12, 0}, {3, 1, 3, 1990}, {2, 24, 12, 0}, {1, 29, 2, 0}, {5, 3, 3, 0}}
	pages := yearPages(list, now, pageLength)
	t.Log(pages[0])
	want := "**February**\n`29`\u2002🎉 <@1>" + commands.RowGap + "**March**\n` 1`\u2002<@3>\n` 3`\u2002<@5>" + commands.RowGap + "**December**\n`24`\u2002<@2>, <@4>"
	if len(pages) != 1 || pages[0] != want {
		t.Errorf("%q", pages)
	}
	if list[0].UserID != 4 {
		t.Error("the list of the caller changed")
	}

	// a server where everybody told their birthday, and one day with very many
	list = nil
	for i := range 1500 {
		b := Birthday{UserID: 936383427215785985 + int64(i), Day: i%28 + 1, Month: time.Month(i%12 + 1)}
		if i%3 == 0 {
			b.Day, b.Month = 1, 1
		}
		list = append(list, b)
	}
	pages = yearPages(list, now, pageLength)
	all := strings.Join(pages, "\n")
	for _, p := range pages {
		if n := len([]rune(p)); n > pageLength || !strings.HasPrefix(p, "**") {
			t.Errorf("%d characters: %.40q", n, p)
		}
	}
	for _, b := range list {
		if strings.Count(all, mention(b.UserID)) != 1 {
			t.Fatal("missing or twice:", b)
		}
	}
	t.Log(len(pages), "pages")
}

func TestWordsAfterBirthday(t *testing.T) {
	c := &dcmd.Container{}
	for _, cmd := range []*commands.YAGCommand{cmdShow, cmdSet, cmdRemove, cmdYear, cmdSetFor, cmdRemoveFor} {
		c.AddCommand(cmd, dcmd.NewTrigger(cmd.Name, cmd.Aliases...))
	}
	for text, want := range map[string]*commands.YAGCommand{"list": cmdYear, "year": cmdYear, "": cmdShow, "luna": cmdShow, "set 24 March": cmdSet} {
		if found, _ := c.FindCommand(text); found == nil || found.Command != want {
			t.Errorf("birthday %s runs the wrong command", text)
		}
	}
}
