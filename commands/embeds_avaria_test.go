package commands

import (
	"reflect"
	"strings"
	"testing"

	"github.com/botlabs-gg/yagpdb/v2/lib/dcmd"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/lib/dstate"
)

func TestTidyEmbed(t *testing.T) {
	cases := []struct {
		name        string
		in          *discordgo.MessageEmbed
		title, desc string
	}{
		{"rows", &discordgo.MessageEmbed{Title: "Server stats", Color: 5, Timestamp: "x", Description: "[Open](https://a.b)", Fields: []*discordgo.MessageEmbedField{
			{Name: "Members Online", Value: "7", Inline: true}, {Name: "Votes:", Value: "Up: 1\nDown: 2"}, {Name: "\u2800", Value: "loose text\n"}}},
			"Server stats", "[Open](https://a.b)" + RowGap + "**Members Online:** 7" + RowGap + "**Votes**\nUp: 1\nDown: 2" + RowGap + "loose text"},
		{"warnings", &discordgo.MessageEmbed{Title: "Warnings - User : 579327734052814858", Description: "**Total :** `0`"},
			"Warnings", "**Member:** <@579327734052814858>\n-# 579327734052814858" + RowGap + "**Total :** `0`"},
		{"author", &discordgo.MessageEmbed{Author: &discordgo.MessageEmbedAuthor{Name: "Word"}, Description: "d"}, "Word", "d"},
		{"emoji", &discordgo.MessageEmbed{Title: "💱Currency"}, "💱\u2002Currency", ""},
	}
	for _, c := range cases {
		TidyEmbed(c.in)
		if c.in.Title != c.title || c.in.Description != c.desc || c.in.Color != 0 || c.in.Timestamp != "" || c.in.Author != nil || c.in.Fields != nil {
			t.Errorf("%s: got %q, %q, %+v", c.name, c.in.Title, c.in.Description, c.in)
		}
		again := *c.in
		TidyEmbed(&again)
		if !reflect.DeepEqual(&again, c.in) {
			t.Errorf("%s: the second time changed it: %+v", c.name, again)
		}
	}

	// too much for one description: the fields stay
	long := &discordgo.MessageEmbed{Fields: []*discordgo.MessageEmbedField{{Name: "a", Value: strings.Repeat("x", 1000)}, {Name: "b", Value: strings.Repeat("x", 1000)}, {Name: "c", Value: strings.Repeat("x", 1000)}, {Name: "d", Value: strings.Repeat("x", 1000)}, {Name: "e", Value: strings.Repeat("x", 1000)}}}
	if TidyEmbed(long); len(long.Fields) != 5 || long.Description != "" {
		t.Error("a long embed lost its fields")
	}
	long.Title = "Warnings - User : 579327734052814858"
	if TidyEmbed(long); long.Title != "Warnings" || long.Description != "**Member:** <@579327734052814858>\n-# 579327734052814858" || len(long.Fields) != 5 {
		t.Errorf("a long warning list lost its member: %q %q", long.Title, long.Description)
	}
	TidyEmbed(nil)
}

func TestStyledReply(t *testing.T) {
	data := &dcmd.Data{TriggerType: dcmd.TriggerTypeSlashCommands, GuildData: &dcmd.GuildContextData{GS: &dstate.GuildSet{}}}
	cmd := &YAGCommand{Name: "Roll"}

	if e, ok := styledReply(cmd, data, "You rolled 4").(*discordgo.MessageEmbed); !ok || e.Description != "You rolled 4" || e.Color != 0 {
		t.Errorf("plain text: %+v", e)
	}
	for _, keep := range []string{"https://a.b/cat.png", "hey <@123>", "`" + strings.Repeat("x", 90) + "`"} {
		if got := styledReply(cmd, data, keep); got != any(keep) {
			t.Errorf("%q should stay text, got %+v", keep, got)
		}
	}
	if e := styledReply(cmd, data, "Unable to run the command: nope").(*discordgo.MessageEmbed); e.Color != 0 || !strings.HasPrefix(e.Description, "**🙈\u2002Whoops") {
		t.Errorf("problem: %+v", e)
	}
	custom := &discordgo.MessageEmbed{Color: 5, Title: "mine"}
	if styledReply(&YAGCommand{Name: "SimpleEmbed"}, data, custom); custom.Color != 5 {
		t.Error("somebody's own embed was changed")
	}
}
