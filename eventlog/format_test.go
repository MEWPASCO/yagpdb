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
		c        *discordgo.AuditLogChange
		create   bool
		header   string
		contains string
	}{
		{change("name", "old-name", "new-name"), false, "Name", "Old: old-name"},
		{change("type", nil, float64(2)), true, "Type", "Voice"},
		{change("bitrate", nil, float64(64000)), true, "Bitrate", "64 kbps"},
		{change("user_limit", nil, float64(0)), true, "", ""}, // zero on create is hidden
		{change("nsfw", nil, false), true, "", ""},
		{change("color", float64(0), float64(0xFF2CFF)), false, "Colour", "#FF2CFF"},
		{change("permission_overwrites", nil, []any{map[string]any{}, map[string]any{}}), true, "Permission Overwrites", "2 set"},
		{change("$add", nil, []any{map[string]any{"id": "123", "name": "Mod"}}), false, "Roles Added", "<@&123>"},
		{change("communication_disabled_until", nil, "2026-12-20T10:00:00+00:00"), false, "Timed Out", "Until: <t:"},
		{change("flags", nil, float64(0)), true, "", ""},
	}
	for _, tc := range cases {
		header, lines := describeChange(nil, tc.c, tc.create)
		if header != tc.header {
			t.Errorf("%s: header %q, want %q", *tc.c.Key, header, tc.header)
			continue
		}
		if tc.contains != "" && !strings.Contains(strings.Join(lines, "\n"), tc.contains) {
			t.Errorf("%s: lines %q don't contain %q", *tc.c.Key, lines, tc.contains)
		}
	}
}

func TestBody(t *testing.T) {
	var b body
	b.kv("👤", "Author", "x")
	b.section("Switched", "Old: a", "New: b")
	want := "👤 **Author:** x\n\n**Switched**\n▸ Old: a\n▸ New: b"
	if b.String() != want {
		t.Errorf("got %q, want %q", b.String(), want)
	}
}
