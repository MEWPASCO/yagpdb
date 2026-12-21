package moderation

import (
	"strings"
	"testing"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

const gap = "\n-# \u200b\n"

func TestAvariaModlog(t *testing.T) {
	mod := &discordgo.User{ID: 1, Username: "mewpasco"}
	target := &discordgo.User{ID: 2, Username: "goober"}

	timeout := MATimeoutAdded
	timeout.Footer = "Expires after: 10 minutes"
	give := MAGiveRole
	give.Prefix = "Gave the role Trial Mod to "
	give.Footer = "Duration: 1 hour"

	cases := []struct {
		action ModlogAction
		title  string
		want   []string
	}{
		{MAWarned, "Member Warned", []string{"**Member:** <@2>\n-# @goober · 2" + gap + "**Moderator:** <@1>\n-# @mewpasco · 1" + gap + "**Reason:** goofy goober"}},
		{timeout, "Member Timed Out", []string{"**Duration:** 10 minutes"}},
		{MATimeoutRemoved, "Timeout Removed", nil},
		{give, "Role Given", []string{"**Role:** `Trial Mod`", "**Duration:** 1 hour"}},
		{MABanned, "Member Banned", nil},
	}
	for _, c := range cases {
		send := avariaModlogMessage(mod, c.action, target, "goofy goober", "https://example.com/logs")
		e := send.Embeds[0]
		if e.Title != c.title {
			t.Errorf("title %q, want %q", e.Title, c.title)
		}
		if !strings.HasPrefix(e.Description, "**Member:** <@2>") {
			t.Errorf("%s: member is not the first row: %q", c.title, e.Description)
		}
		for _, w := range c.want {
			if !strings.Contains(e.Description, w) {
				t.Errorf("%s: %q missing in %q", c.title, w, e.Description)
			}
		}
		if !strings.HasSuffix(e.Description, "**Reason:** goofy goober") {
			t.Errorf("%s: reason is not the last row: %q", c.title, e.Description)
		}
		if e.Author != nil || e.Footer != nil {
			t.Errorf("%s: no top line or footer expected: %+v %+v", c.title, e.Author, e.Footer)
		}
		if len(send.Files) != 1 || len(send.Components) != 1 {
			t.Errorf("%s: want icon file and Logs button, got %d files, %d rows", c.title, len(send.Files), len(send.Components))
		}
	}

	// unknown moderator, then the reason command fills it in
	send := avariaModlogMessage(nil, MABanned, target, "", "")
	e := send.Embeds[0]
	if !strings.Contains(e.Description, "**Moderator:** "+unknownModerator) || len(send.Components) != 0 {
		t.Fatalf("unknown moderator row expected: %q", e.Description)
	}
	updateEmbedReason(nil, "placeholder", e)
	updateEmbedReason(mod, "raiding", e)
	if !strings.HasSuffix(e.Description, "**Reason:** raiding") || strings.Count(e.Description, "Reason") != 1 {
		t.Errorf("reason edit: %q", e.Description)
	}
	if !strings.Contains(e.Description, "**Moderator:** <@1>\n-# @mewpasco · 1"+gap) || strings.Contains(e.Description, unknownModerator) {
		t.Errorf("reason edit moderator: %q", e.Description)
	}

	// an old-style post still works
	old := &discordgo.MessageEmbed{Description: "**⚠Warned** x *(ID 2)*\n📄**Reason:** a ([Logs](https://l))"}
	updateEmbedReason(mod, "b", old)
	if old.Description != "**⚠Warned** x *(ID 2)*\n📄**Reason:** b ([Logs](https://l))" || old.Author == nil {
		t.Errorf("old style: %q %+v", old.Description, old.Author)
	}
}
