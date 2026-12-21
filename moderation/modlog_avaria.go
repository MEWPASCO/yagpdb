package moderation

// AVARIA: mod log posts in the same style as the event log (who did it on top, a title,
// one row per fact, an action icon in the corner). The reason row stays "**Reason:**" so
// the reason command can still change it later.

import (
	"fmt"
	"strings"

	"github.com/botlabs-gg/yagpdb/v2/eventlog"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

type modlogStyle struct {
	icon, title string
	color       int
}

func styleFor(action ModlogAction) modlogStyle {
	switch action.Emoji {
	case MAMute.Emoji:
		return modlogStyle{"member_mute", "Member Muted", eventlog.ColorRed}
	case MAUnmute.Emoji:
		return modlogStyle{"member_update", "Member Unmuted", eventlog.ColorGreen}
	case MAKick.Emoji:
		return modlogStyle{"member_kick", "Member Kicked", eventlog.ColorRed}
	case MABanned.Emoji:
		return modlogStyle{"member_ban", "Member Banned", eventlog.ColorRed}
	case MAUnbanned.Emoji:
		return modlogStyle{"member_unban", "Member Unbanned", eventlog.ColorGreen}
	case MAWarned.Emoji:
		return modlogStyle{"member_warn", "Member Warned", eventlog.ColorYellow}
	case MADelwarn.Emoji:
		return modlogStyle{"member_warn", "Warning Removed", eventlog.ColorGreen}
	case MAClearWarnings.Emoji:
		return modlogStyle{"member_warn", "Warnings Cleared", eventlog.ColorGreen}
	case MATimeoutAdded.Emoji:
		if action.Prefix == MATimeoutAdded.Prefix {
			return modlogStyle{"member_timeout", "Member Timed Out", eventlog.ColorYellow}
		}
		return modlogStyle{"member_timeout", "Timeout Removed", eventlog.ColorGreen}
	case MAGiveRole.Emoji:
		return modlogStyle{"member_roles", "Role Given", eventlog.ColorBlue}
	case MARemoveRole.Emoji:
		return modlogStyle{"member_roles", "Role Removed", eventlog.ColorBlue}
	}
	return modlogStyle{"member_update", strings.TrimSpace(action.Prefix), action.Color}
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

func avariaModlogMessage(author *discordgo.User, action ModlogAction, target *discordgo.User, reason, logLink string) *discordgo.MessageSend {
	s := styleFor(action)
	p := eventlog.NewPost(s.icon, s.title, s.color).By(author).UserField("Member", target)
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
	if author != nil {
		p.ID("Moderator", author.ID)
	}
	return p.Message()
}

// avariaUpdateAuthor is the reason command's author change for a new-style post.
func avariaUpdateAuthor(author *discordgo.User, embed *discordgo.MessageEmbed) {
	embed.Author = eventlog.AuthorFor(author)
	if embed.Footer == nil || embed.Footer.Text == "" {
		embed.Footer = &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Moderator ID: %d", author.ID)}
	} else if !strings.Contains(embed.Footer.Text, "Moderator ID") {
		embed.Footer.Text += fmt.Sprintf(" • Moderator ID: %d", author.ID)
	}
}
