package moderation

// AVARIA: mod log posts in the same style as the event log (the member and what
// happened on top, "By" the moderator, one row per fact, an action icon in the corner). The reason row stays "**Reason:**" so
// the reason command can still change it later.

import (
	"fmt"
	"path"
	"strings"

	"github.com/botlabs-gg/yagpdb/v2/eventlog"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

type modlogStyle struct {
	icon, title, phrase string
	color               int
}

func styleFor(action ModlogAction) modlogStyle {
	switch action.Emoji {
	case MAMute.Emoji:
		return modlogStyle{"member_mute", "Member Muted", "got muted", eventlog.ColorRed}
	case MAUnmute.Emoji:
		return modlogStyle{"member_update", "Member Unmuted", "got unmuted", eventlog.ColorGreen}
	case MAKick.Emoji:
		return modlogStyle{"member_kick", "Member Kicked", "got kicked", eventlog.ColorRed}
	case MABanned.Emoji:
		return modlogStyle{"member_ban", "Member Banned", "got banned", eventlog.ColorRed}
	case MAUnbanned.Emoji:
		return modlogStyle{"member_unban", "Member Unbanned", "got unbanned", eventlog.ColorGreen}
	case MAWarned.Emoji:
		return modlogStyle{"member_warn", "Member Warned", "got warned", eventlog.ColorYellow}
	case MADelwarn.Emoji:
		return modlogStyle{"member_warn", "Warning Removed", "had a warning removed", eventlog.ColorGreen}
	case MAClearWarnings.Emoji:
		return modlogStyle{"member_warn", "Warnings Cleared", "had their warnings cleared", eventlog.ColorGreen}
	case MATimeoutAdded.Emoji:
		if action.Prefix == MATimeoutAdded.Prefix {
			return modlogStyle{"member_timeout", "Member Timed Out", "got timed out", eventlog.ColorYellow}
		}
		return modlogStyle{"member_timeout", "Timeout Removed", "had their timeout removed", eventlog.ColorGreen}
	case MAGiveRole.Emoji:
		return modlogStyle{"member_roles", "Role Given", "got a role", eventlog.ColorBlue}
	case MARemoveRole.Emoji:
		return modlogStyle{"member_roles", "Role Removed", "lost a role", eventlog.ColorBlue}
	}
	return modlogStyle{"member_update", strings.TrimSpace(action.Prefix), "", action.Color}
}

// roleFromPrefix gets the role name out of "Gave the role X to " / "Removed the role X from ".
func roleFromPrefix(prefix string) string {
	for _, p := range []struct{ start, end string }{{"Gave the role ", " to "}, {"Removed the role ", " from "}} {
		if strings.HasPrefix(prefix, p.start) && strings.HasSuffix(prefix, p.end) {
			return strings.TrimSuffix(strings.TrimPrefix(prefix, p.start), p.end)
		}
	}
	return ""
}

// footerRow turns "Expires after: 10 minutes" / "Duration: 1 hour" into a row.
func footerRow(footer string) (label, value string) {
	label, value, ok := strings.Cut(footer, ": ")
	if !ok {
		return "Note", footer
	}
	if label == "Expires after" {
		label = "Duration"
	}
	return label, strings.TrimSpace(value)
}

func avariaModlogMessage(guildID int64, author *discordgo.User, action ModlogAction, target *discordgo.User, reason, logLink string) *discordgo.MessageSend {
	s := styleFor(action)
	if role := roleFromPrefix(action.Prefix); role != "" {
		if action.Emoji == MAGiveRole.Emoji {
			s.phrase = "got the " + role + " role"
		} else {
			s.phrase = "lost the " + role + " role"
		}
	}
	p := eventlog.NewPost(s.icon, s.title, s.color).About(guildID, target, s.phrase).By(guildID, author, "By").UserField("Member", target)
	if author == nil {
		p.Field("By", unknownModerator)
	}
	if role := roleFromPrefix(action.Prefix); role != "" {
		p.Field("Role", "`"+role+"`")
	}
	if action.Footer != "" {
		p.Field(footerRow(action.Footer))
	}
	if reason == "" {
		reason = "(no reason specified)"
	}
	p.Field("Reason", reason)
	if logLink != "" {
		p.Button("Logs", logLink)
	}
	return p.Message()
}

const unknownModerator = "*unknown*"

// avariaUpdateAuthor is the reason command's moderator change for a new-style post:
// it fills in the By row.
func avariaUpdateAuthor(author *discordgo.User, embed *discordgo.MessageEmbed) {
	const marker = "**By:** "
	i := strings.Index(embed.Description, marker)
	if i < 0 {
		return
	}
	start := i + len(marker)
	end := strings.Index(embed.Description[start:], "\n-# \u200b\n")
	if end < 0 {
		end = len(embed.Description) - start
	}
	embed.Description = embed.Description[:start] + eventlog.UserRef(author) + embed.Description[start+end:]
}

// avariaReportMessage is the report command's post for the staff. Only the roles set on the
// dashboard are pinged, above the post.
func avariaReportMessage(guildID int64, reporter, target *discordgo.User, reason, logLink string, channelID int64, pingRoles []int64) *discordgo.MessageSend {
	p := eventlog.NewPost("member_report", "Member Reported", eventlog.ColorPurple).
		About(guildID, target, "got reported").By(guildID, reporter, "Reported by").UserField("Member", target).
		Field("Channel", fmt.Sprintf("<#%d>\n-# %d", channelID, channelID)).
		Field("Reason", reason)
	if logLink != "" {
		p.Button("Logs", logLink)
	}
	send := p.Message()
	for _, r := range pingRoles {
		send.Content += fmt.Sprintf("<@&%d> ", r)
	}
	send.AllowedMentions = discordgo.AllowedMentions{Parse: []discordgo.AllowedMentionType{discordgo.AllowedMentionTypeRoles}}
	return send
}

// reattachIcon points the footer icon back at the post's own file. A post read back from
// Discord has the file's web address there; saved like that, the icon could show up a
// second time as a loose picture above the post.
func reattachIcon(embed *discordgo.MessageEmbed) {
	if embed.Footer == nil || !strings.Contains(embed.Footer.IconURL, "/attachments/") {
		return
	}
	name, _, _ := strings.Cut(embed.Footer.IconURL, "?")
	embed.Footer.IconURL = "attachment://" + path.Base(name)
}

const banAppealPhrase = "wants to come back"

// avariaBanAppealMessage is the post where the staff decides on a ban appeal.
func avariaBanAppealMessage(guildID int64, user *discordgo.User, moderator, banReason, appeal string) *discordgo.MessageSend {
	return eventlog.NewPost("ban_appeal", "Ban Appeal", eventlog.ColorYellow).
		About(guildID, user, banAppealPhrase).UserField("Member", user).
		Field("Banned by", moderator).
		Field("Ban reason", banReason).
		Quote("Appeal", appeal).
		Message()
}

// avariaResolveBanAppeal writes the decision on a new-style appeal post. It returns false
// for an old-style post, which keeps its own layout.
func avariaResolveBanAppeal(embed *discordgo.MessageEmbed, status string) bool {
	if !strings.HasSuffix(embed.Title, " "+banAppealPhrase) {
		return false
	}
	embed.Description = eventlog.SetRow(embed.Description, "Status", status)
	reattachIcon(embed)
	return true
}
