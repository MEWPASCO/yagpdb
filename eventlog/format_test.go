package eventlog

import (
	"strings"
	"testing"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

func change(key string, old, new any) *discordgo.AuditLogChange {
	k := discordgo.AuditLogChangeKey(key)
	return &discordgo.AuditLogChange{Key: &k, OldValue: old, NewValue: new}
}

func TestDescribeChange(t *testing.T) {
	cases := []struct {
		c     *discordgo.AuditLogChange
		v     verb
		label string
		want  string
	}{
		{change("name", "old-name", "new-name"), verbUpdate, "Name", "old-name → new-name"},
		{change("name", nil, "x"), verbCreate, "", ""}, // already the target line
		{change("type", nil, float64(2)), verbCreate, "Type", "Voice"},
		{change("type", float64(0), float64(5)), verbUpdate, "", ""},
		{change("bitrate", nil, float64(64000)), verbCreate, "Bitrate", "64 kbps"},
		{change("user_limit", nil, float64(0)), verbCreate, "", ""},
		{change("nsfw", nil, false), verbCreate, "", ""},
		{change("nsfw", false, true), verbUpdate, "NSFW", "off → on"},
		{change("rate_limit_per_user", float64(0), float64(30)), verbUpdate, "Slowmode", "0 → 30s"},
		{change("color", float64(0), float64(0xFF2CFF)), verbUpdate, "Colour", "none → #FF2CFF"},
		{change("permission_overwrites", nil, []any{1, 2}), verbCreate, "", ""},
		{change("$add", nil, []any{map[string]any{"id": "123", "name": "Mod"}}), verbUpdate, "Roles added", "<@&123>"},
		{change("communication_disabled_until", nil, "2026-12-20T10:00:00+00:00"), verbUpdate, "Timed out until", "<t:"},
		{change("allow", "0", "3072"), verbUpdate, "Allowed", "none → "},
		{change("topic", "a", nil), verbUpdate, "Topic", "~~a~~"},
		{change("bitrate", float64(64000), nil), verbDelete, "Bitrate", "64 kbps"},
		{change("flags", nil, float64(0)), verbCreate, "", ""},
	}
	for _, tc := range cases {
		label, value := describeChange(nil, tc.c, tc.v)
		if label != tc.label || !strings.Contains(value, tc.want) {
			t.Errorf("%s: got %q %q, want %q containing %q", *tc.c.Key, label, value, tc.label, tc.want)
		}
	}
}

func TestLayout(t *testing.T) {
	u := &discordgo.User{ID: 5, Username: "mewpasco"}
	l := newLog("voice_switch", "Voice Switched", colorPurple).by(0, u)
	l.field("Member", userRef(u)).field("From", "<#1>").field("To", "<#2>").field("Empty", "")
	e := l.embed()
	want := "**Member:** <@5>\n-# @mewpasco · 5" + rowGap + "**From:** <#1>" + rowGap + "**To:** <#2>"
	if e.Description != want {
		t.Errorf("description %q, want %q", e.Description, want)
	}
	if e.Title != "mewpasco switched voice channels" || e.Author != nil || !strings.Contains(e.Thumbnail.URL, "/avatars/") && !strings.Contains(e.Thumbnail.URL, "/embed/avatars/") || e.Footer.Text != "Voice Switched" || e.Footer.IconURL != "attachment://voice_switch.png" {
		t.Errorf("bad embed: %+v %+v %+v", e.Author, e.Thumbnail, e.Footer)
	}
	// someone else did it: a By row right after the subject
	mod := &discordgo.User{ID: 9, Username: "boss"}
	m := newLog("voice_move", "Member Moved", colorPurple).by(0, mod).about(0, u).field("Member", userRef(u)).field("To", "<#2>")
	wantM := "**Member:** <@5>\n-# @mewpasco · 5" + rowGap + "**By:** <@9>\n-# @boss · 9" + rowGap + "**To:** <#2>"
	if got := m.embed().Description; got != wantM {
		t.Errorf("by row: %q, want %q", got, wantM)
	}
	if me := m.embed(); me.Title != "mewpasco was moved to another voice channel" || !strings.Contains(me.Thumbnail.URL, "/5/") && !strings.Contains(me.Thumbnail.URL, "avatars") {
		t.Errorf("the moved member should be on top: %+v %+v", me.Title, me.Thumbnail)
	}
	if e := newLog("message_delete", "Message Deleted", colorRed).embed(); e.Title != "Message Deleted" || e.Thumbnail != nil || e.Footer == nil || e.Footer.IconURL != "attachment://message_delete.png" {
		t.Errorf("nobody known: title expected: %+v", e)
	}
	var q logEntry
	q.quote("Content", "line1\nline2")
	if q.lines[0] != "**Content:**\n> line1\n> line2" {
		t.Errorf("quote %q", q.lines[0])
	}
}

func TestLineIcons(t *testing.T) {
	for _, label := range []string{"Member", "Channel", "Reason", "something new"} {
		if _, err := lineIconFS.ReadFile("assets/lineicons/" + lineIconFor(label) + ".png"); err != nil {
			t.Errorf("%s: %v", label, err)
		}
	}
	for _, n := range []string{"user", "users", "hashtag", "clock", "calendar", "comment", "comments", "clip", "image", "signin", "arrow", "envelope", "tag", "info", "shield", "check", "times", "folder", "layers", "volume", "pen", "dot"} {
		if _, err := lineIconFS.ReadFile("assets/lineicons/" + n + ".png"); err != nil {
			t.Error(err)
		}
	}
}

func TestMovePairing(t *testing.T) {
	noteMove(1, 10, 99, 2)
	if claimMove(1, 11) != 0 || claimMove(1, 10) != 99 || claimMove(1, 10) != 99 || claimMove(1, 10) != 0 {
		t.Error("move pairing wrong")
	}
	noteMove(1, 0, 7, 1)
	if claimMove(1, 0) != 7 {
		t.Error("disconnect pairing wrong")
	}
}

func TestHop(t *testing.T) {
	h := &voiceHop{from: 0, to: 50}
	holdHop(1, 2, h)
	if takeHop(1, 2, 51) != nil {
		t.Error("wrong channel merged")
	}
	if takeHop(1, 2, 50) != h {
		t.Error("hop not merged")
	}
	if releaseHop(1, 2, h) {
		t.Error("merged hop would be posted twice")
	}
	h2 := &voiceHop{to: 60}
	holdHop(1, 2, h2)
	if !releaseHop(1, 2, h2) {
		t.Error("unmerged hop not posted")
	}
}

// every icon named in the code must exist
func TestIconsExist(t *testing.T) {
	names := []string{"message_edit", "message_delete", "message_bulk", "member_join", "member_leave", "voice_join", "voice_leave", "voice_switch", "member_timeout"}
	for _, a := range auditActions {
		names = append(names, a.icon)
	}
	for _, n := range names {
		if _, err := iconFS.ReadFile("assets/icons/" + n + ".png"); err != nil {
			t.Errorf("missing icon %s", n)
		}
	}
}

func TestTitlePhrases(t *testing.T) {
	boss := &discordgo.User{ID: 9, Username: "boss"}
	cases := []struct {
		l    *logEntry
		want string
	}{
		{newLog("message_delete", "Message Deleted", colorRed).by(0, boss), "boss's message was deleted"},
		{newLog("channel_create", "Channel Created", colorGreen).by(0, boss), "boss created a channel"},
		{newLog("member_roles", "Member Roles Updated", colorYellow).by(0, boss), "boss changed a member's roles"},
		{newLog("member_roles", "Member Roles Updated", colorYellow).by(0, boss).about(0, &discordgo.User{ID: 5, Username: "x"}), "x had their roles changed"},
		{newLog("server_update", "Something New", colorYellow).by(0, boss), "boss · Something New"},
	}
	for _, c := range cases {
		if got := c.l.embed().Title; got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
	for _, info := range auditActions {
		if _, ok := titlePhrases[info.title]; !ok {
			t.Errorf("no phrase for %q", info.title)
		}
	}
}
