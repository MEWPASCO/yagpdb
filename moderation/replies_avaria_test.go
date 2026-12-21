package moderation

import (
	"strings"
	"testing"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

func TestModerationReply(t *testing.T) {
	u := &discordgo.User{ID: 2, Username: "_goober_", Discriminator: "0"}
	give, take := MAGiveRole, MARemoveRole
	give.Prefix, take.Prefix = "Gave the role Mod to be to ", "Removed the role VIP from "
	name := "`" + u.String() + "`"
	cases := []struct{ cmd, text, fact string }{
		{"Ban", GenericCmdResp(MABanned, u, 24*time.Hour, true, false), "🔨 " + name + " got banned for `1 day`"},
		{"Ban", GenericCmdResp(MABanned, u, 0, true, false), "🔨 " + name + " got banned indefinitely"},
		{"Unban", GenericCmdResp(MAUnbanned, u, 0, true, true), "🔓 " + name + " got unbanned"},
		{"Kick", GenericCmdResp(MAKick, u, 0, true, true), "👢 " + name + " got kicked"},
		{"Mute", GenericCmdResp(MAMute, u, time.Hour, true, false), "🔇 " + name + " got muted for `1 hour`"},
		{"Unmute", GenericCmdResp(MAUnmute, u, 0, false, true), "🔊 " + name + " got unmuted"},
		{"Timeout", GenericCmdResp(MATimeoutAdded, u, time.Hour, true, false), "⏱️ " + name + " got a timeout for `1 hour`"},
		{"RemoveTimeout", GenericCmdResp(MATimeoutRemoved, u, 0, false, true), "⏱️ " + name + " is out of timeout"},
		{"Warn", GenericCmdResp(MAWarned, u, 0, false, true), "⚠️ " + name + " got warned"},
		{"GiveRole", GenericCmdResp(give, u, time.Hour, true, false), "🎽 " + name + " got the role `Mod to be` for `1 hour`"},
		{"RemoveRole", GenericCmdResp(take, u, 0, true, true), "🧺 " + name + " lost the role `VIP`"},
		{"Reason", "👌", "📝 Reason updated!"},
		{"DelWarning", "👌", "🧽 Warning removed!"},
		{"ClearWarnings", "Deleted 3 warnings.", "🧽 Warnings cleared: 3"},
		{"Report", "User reported to the proper authorities!", "🚩 Report delivered!"},
		{"DelWarning", "Could not find warning with ID `4`", "Could not find warning with ID `4`"},
	}
	for _, c := range cases {
		if got := moderationReply(c.cmd, c.text).Description; !strings.HasPrefix(got, "**"+c.fact+"**\n") {
			t.Errorf("%s %q: got %q, want %q", c.cmd, c.text, got, c.fact)
		}
	}
	if got := moderationReply("Mute", "No mute role set up").Description; got != "No mute role set up" {
		t.Errorf("unknown replies keep their text: %q", got)
	}
}
