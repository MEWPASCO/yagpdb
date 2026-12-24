package invitetracker

import (
	"testing"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

func TestTexts(t *testing.T) {
	u := &discordgo.User{ID: 11, Username: "_new_guy", Globalname: "New Guy"}
	inv := &JoinInfo{Type: JoinInvite, Code: "abc", InviterID: 22}
	const me = "\n-# Member: @\\_new\\_guy · 11"
	cases := []struct{ got, want string }{
		{joinText(u, inv, "wolfy", 3), "<@11> joined using invite `abc` from <@22>, who now has **3** invites." + me + "\n-# Invited by: @wolfy · 22"},
		{joinText(u, inv, "", 1), "<@11> joined using invite `abc` from <@22>, who now has **1** invite." + me + "\n-# Invited by: 22"},
		{joinText(u, inv, "", -1), "<@11> joined using invite `abc` from <@22>." + me + "\n-# Invited by: 22"},
		{joinText(u, &JoinInfo{Type: JoinInvite, Code: "abc"}, "", -1), "<@11> joined using invite `abc`." + me},
		{joinText(u, &JoinInfo{Type: JoinVanity}, "", -1), "<@11> joined using the vanity invite." + me},
		{joinText(u, &JoinInfo{Type: JoinOAuth, InviterID: 22}, "wolfy", -1), "<@11> was added through OAuth, added by <@22>." + me + "\n-# Added by: @wolfy · 22"},
		{joinText(u, &JoinInfo{Type: JoinUnknown}, "", -1), "<@11> joined, I couldn't figure out how." + me},
		{leaveText(u, true, inv, "wolfy", 2), "**New Guy** left. They were invited by <@22> (`abc`), who now has **2** invites." + me + "\n-# Invited by: @wolfy · 22"},
		{leaveText(u, false, &JoinInfo{}, "", 0), "**New Guy** left. I don't know how they joined." + me},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got\n%s\nwant\n%s", c.got, c.want)
		}
	}
}

func TestUsedUp(t *testing.T) {
	for _, c := range []struct {
		uses, max int
		want      bool
	}{{0, 0, false}, {5, 0, false}, {0, 1, true}, {3, 5, false}, {4, 5, true}} {
		if got := (knownInvite{Uses: c.uses, MaxUses: c.max}).usedUp(); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
