package logs

import (
	"strings"
	"testing"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/lib/dstate"
)

func TestWhoisEmbed(t *testing.T) {
	gs := &dstate.GuildSet{Roles: []discordgo.Role{{ID: 1, Name: "low", Position: 1}, {ID: 2, Name: "━━━◇◆◇ ◆ C O L O R ◆ ◇◆◇━━━", Position: 5}, {ID: 3, Name: "top", Position: 9}, {ID: 4, Name: "not theirs", Position: 10}}}
	m := &dstate.MemberState{User: discordgo.User{ID: 579327734052814858, Username: "mewpasco", Globalname: "Wolfÿ"},
		Member:   &dstate.MemberFields{Roles: []int64{1, 2, 3}, JoinedAt: "2023-09-21T06:29:00Z"},
		Presence: &dstate.PresenceFields{Game: &dstate.LightGame{Type: 4, Name: "Custom Status", State: "big giveaway"}}}
	e := whoisEmbed(gs, m, &discordgo.MessageEmbed{Fields: []*discordgo.MessageEmbedField{{Name: "Usernames", Value: "Username tracking disabled"}, {Name: "5 last nicknames", Value: "```\nx\n```"}}})
	t.Log(e.Title + "\n" + e.Description)
	for _, want := range []string{"**Member:** <@579327734052814858>\n-# @mewpasco · 579327734052814858", "**Joined:** <t:1695277740:D>", "**Status:** big giveaway", "**Roles (2):**\n<@&3> <@&1>", "**Last nicknames**\n```"} {
		if !strings.Contains(e.Description, want) {
			t.Errorf("missing %q", want)
		}
	}
	if e.Title != "All about Wolfÿ" || strings.Contains(e.Description, "tracking disabled") || strings.HasSuffix(e.Description, "\u200b\n") {
		t.Errorf("got %q\n%s", e.Title, e.Description)
	}

	// somebody who is not fully loaded must not crash it
	whoisEmbed(gs, &dstate.MemberState{User: discordgo.User{ID: 1, Username: "x"}}, &discordgo.MessageEmbed{})
}
