package invitetracker

import (
	"fmt"
	"strings"

	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

// The posts in the log channel: one sentence, and small lines with the usernames and IDs under it.

// joinText: invites is how many the inviter has now, -1 if unknown.
func joinText(user *discordgo.User, info *JoinInfo, inviter string, invites int64) string {
	var line string
	switch info.Type {
	case JoinInvite:
		line = fmt.Sprintf("<@%d> joined using %s", user.ID, info.Describe())
		if info.InviterID != 0 && invites >= 0 {
			line += fmt.Sprintf(", who now has %s", count(invites))
		}
		line += "."
	case JoinVanity:
		line = fmt.Sprintf("<@%d> joined using the vanity invite.", user.ID)
	case JoinOAuth:
		line = fmt.Sprintf("<@%d> was added through %s.", user.ID, info.Describe())
	default:
		line = fmt.Sprintf("<@%d> joined, I couldn't figure out how.", user.ID)
	}
	return line + who(user, info, inviter)
}

func count(invites int64) string {
	if invites == 1 {
		return "**1** invite"
	}
	return fmt.Sprintf("**%d** invites", invites)
}

// leaveText: found is whether we saw them join.
func leaveText(user *discordgo.User, found bool, info *JoinInfo, inviter string, invites int64) string {
	name := user.Globalname
	if name == "" {
		name = user.Username
	}
	line := "**" + escape(name) + "** left. "
	switch {
	case !found:
		line += "I don't know how they joined."
	case info.Type == JoinVanity:
		line += "They joined using the vanity invite."
	case info.Type == JoinInvite && info.InviterID != 0:
		line += fmt.Sprintf("They were invited by <@%d> (`%s`), who now has %s.", info.InviterID, info.Code, count(invites))
	case info.Type == JoinOAuth:
		line += "They joined using OAuth."
	default:
		line += "I couldn't figure out how they joined."
	}
	return line + who(user, info, inviter)
}

func who(user *discordgo.User, info *JoinInfo, inviter string) string {
	out := fmt.Sprintf("\n-# Member: @%s · %d", escape(user.Username), user.ID)
	if info.InviterID == 0 {
		return out
	}
	label := "Invited by"
	if info.Type == JoinOAuth {
		label = "Added by"
	}
	out += "\n-# " + label + ": "
	if inviter != "" {
		out += "@" + escape(inviter) + " · "
	}
	return out + discordgo.StrID(info.InviterID)
}

// names like _x_ would turn italic
var escape = strings.NewReplacer(`\`, `\\`, "_", `\_`, "*", `\*`, "~", `\~`, "`", "\\`", "|", `\|`).Replace

// lookupName returns the current username, or fallback if the user can't be found.
func lookupName(guildID, userID int64, fallback string) string {
	if userID == 0 {
		return ""
	}
	if ms, err := bot.GetMember(guildID, userID); err == nil && ms != nil && ms.User.Username != "" {
		return ms.User.Username
	}
	return fallback
}
