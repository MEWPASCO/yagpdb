package paginatedmessages

import "github.com/botlabs-gg/yagpdb/v2/lib/discordgo"

// AVARIA: StyleEmbed gives every page the look of the other command embeds, set by the commands package.
var StyleEmbed func(*discordgo.MessageEmbed)

func styled(e *discordgo.MessageEmbed) *discordgo.MessageEmbed {
	if StyleEmbed != nil {
		StyleEmbed(e)
	}
	return e
}
