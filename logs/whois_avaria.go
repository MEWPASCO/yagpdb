package logs

// AVARIA: whois in the same layout as our "user" custom command.

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/lib/dstate"
)

const whoisMaxRoles = 30

// roles that only divide the role list into parts, like "━━━◇◆◇ ◆ C O L O R ◆ ◇◆◇━━━"
var dividerRole = regexp.MustCompile(`[◇◆━]`)

// whoisEmbed takes the past names from the original embed, everything else is written anew.
func whoisEmbed(gs *dstate.GuildSet, member *dstate.MemberState, original *discordgo.MessageEmbed) *discordgo.MessageEmbed {
	user := &member.User
	name := user.Globalname
	if name == "" {
		name = user.Username
	}

	rows := []string{fmt.Sprintf("**Member:** <@%d>\n-# @%s · %d", user.ID, user.Username, user.ID)}
	if member.Member != nil {
		if joined, err := member.Member.JoinedAt.Parse(); err == nil && !joined.IsZero() {
			rows = append(rows, fmt.Sprintf("**Joined:** <t:%[1]d:D> (<t:%[1]d:R>)", joined.Unix()))
		}
	}
	rows = append(rows, fmt.Sprintf("**Account created:** <t:%[1]d:D> (<t:%[1]d:R>)", bot.SnowflakeToTime(user.ID).Unix()))

	if status := whoisStatus(member); status != "" {
		rows = append(rows, "**Status:** "+status)
	}
	if member.Member != nil {
		rows = append(rows, whoisRoles(gs, member.Member.Roles))
	}
	if user.Bot {
		rows = append(rows, "**Bot:** yes, beep boop")
	}
	for _, f := range original.Fields {
		if strings.HasPrefix(f.Name, "5 last ") {
			rows = append(rows, "**Last "+strings.TrimPrefix(f.Name, "5 last ")+"**\n"+f.Value)
		}
	}

	return &discordgo.MessageEmbed{
		Title:       "All about " + name,
		Description: strings.Join(rows, commands.RowGap),
		Thumbnail:   &discordgo.MessageEmbedThumbnail{URL: user.AvatarURL("256")},
	}
}

func whoisStatus(member *dstate.MemberState) string {
	if member.Presence == nil || member.Presence.Game == nil {
		return ""
	}
	game := member.Presence.Game
	switch game.Type {
	case 0:
		return "playing " + game.Name
	case 1:
		return "streaming " + game.Name
	case 2:
		return "listening to " + game.Name
	case 3:
		return "watching " + game.Name
	case 5:
		return "competing in " + game.Name
	}
	return game.State // the text somebody wrote themselves
}

// whoisRoles lists the highest role first.
func whoisRoles(gs *dstate.GuildSet, ids []int64) string {
	var roles []discordgo.Role
	for _, r := range gs.Roles {
		if slices.Contains(ids, r.ID) && !dividerRole.MatchString(r.Name) {
			roles = append(roles, r)
		}
	}
	slices.SortFunc(roles, func(a, b discordgo.Role) int { return cmp.Compare(b.Position, a.Position) })

	list := make([]string, 0, len(roles))
	for i, r := range roles {
		if i == whoisMaxRoles {
			list = append(list, fmt.Sprintf("and %d more", len(roles)-i))
			break
		}
		list = append(list, fmt.Sprintf("<@&%d>", r.ID))
	}
	if len(list) == 0 {
		list = append(list, "none")
	}
	return fmt.Sprintf("**Roles (%d):**\n%s", len(roles), strings.Join(list, " "))
}
