package moderation

import (
	"strings"
	"testing"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

const gap = "\n-# \u200b\n"

func TestAvariaModlog(t *testing.T) {
	mod := &discordgo.User{ID: 1, Username: "mewpasco"}
	target := &discordgo.User{ID: 2, Username: "goober", Globalname: "Goober"}

	timeout := MATimeoutAdded
	timeout.Footer = "Expires after: 10 minutes"
	give := MAGiveRole
	give.Prefix = "Gave the role Trial Mod to "
	give.Footer = "Duration: 1 hour"

	cases := []struct {
		action ModlogAction
		top    string
		want   []string
	}{
		{MAWarned, "Goober got warned", []string{"**Member:** <@2>\n-# @goober · 2" + gap + "**By:** <@1>\n-# @mewpasco · 1" + gap + "**Reason:** goofy goober"}},
		{timeout, "Goober got timed out", []string{"**Duration:** 10 minutes"}},
		{MATimeoutRemoved, "Goober had their timeout removed", nil},
		{give, "Goober got the Trial Mod role", []string{"**Role:** `Trial Mod`", "**Duration:** 1 hour"}},
		{MABanned, "Goober got banned", nil},
	}
	for _, c := range cases {
		send := avariaModlogMessage(0, mod, c.action, target, "goofy goober", "https://example.com/logs")
		e := send.Embeds[0]
		if e.Title != c.top || e.Author != nil || e.Thumbnail == nil || !strings.Contains(e.Thumbnail.URL, "avatars") {
			t.Errorf("title %q author %+v thumb %+v, want %q", e.Title, e.Author, e.Thumbnail, c.top)
		}
		if !strings.HasPrefix(e.Description, "**Member:** <@2>") {
			t.Errorf("%s: member is not the first row: %q", c.top, e.Description)
		}
		for _, w := range c.want {
			if !strings.Contains(e.Description, w) {
				t.Errorf("%s: %q missing in %q", c.top, w, e.Description)
			}
		}
		if !strings.HasSuffix(e.Description, "**Reason:** goofy goober") {
			t.Errorf("%s: reason is not the last row: %q", c.top, e.Description)
		}
		if e.Footer == nil || !strings.HasPrefix(e.Footer.IconURL, "attachment://member_") {
			t.Errorf("%s: footer with the action icon expected: %+v", c.top, e.Footer)
		}
		if len(send.Files) != 1 || len(send.Components) != 1 {
			t.Errorf("%s: want icon file and Logs button, got %d files, %d rows", c.top, len(send.Files), len(send.Components))
		}
	}

	// unknown moderator, then the reason command fills it in
	send := avariaModlogMessage(0, nil, MABanned, target, "", "")
	e := send.Embeds[0]
	if !strings.Contains(e.Description, "**By:** "+unknownModerator) || len(send.Components) != 0 {
		t.Fatalf("unknown moderator row expected: %q", e.Description)
	}
	if e.Title != "Goober got banned" {
		t.Fatalf("unknown moderator: title expected, got %q", e.Title)
	}
	updateEmbedReason(nil, "placeholder", e)
	updateEmbedReason(mod, "raiding", e)
	if !strings.HasSuffix(e.Description, "**Reason:** raiding") || strings.Count(e.Description, "Reason") != 1 {
		t.Errorf("reason edit: %q", e.Description)
	}
	if !strings.Contains(e.Description, "**By:** <@1>\n-# @mewpasco · 1"+gap) || strings.Contains(e.Description, unknownModerator) {
		t.Errorf("reason edit moderator: %q", e.Description)
	}
	if e.Title != "Goober got banned" {
		t.Errorf("reason edit changed the title: %q", e.Title)
	}

	// an old-style post still works
	old := &discordgo.MessageEmbed{Description: "**⚠Warned** x *(ID 2)*\n📄**Reason:** a ([Logs](https://l))"}
	updateEmbedReason(mod, "b", old)
	if old.Description != "**⚠Warned** x *(ID 2)*\n📄**Reason:** b ([Logs](https://l))" || old.Author == nil {
		t.Errorf("old style: %q %+v", old.Description, old.Author)
	}
}
