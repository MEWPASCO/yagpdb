package commands

// AVARIA: short embeds instead of plain text for command replies. This only changes what
// is posted in the channel; exec/execAdmin in custom commands still get the plain text.

import (
	"math/rand"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/lib/dcmd"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

const (
	replyRed    = 0xED4245
	replyYellow = 0xF0B232
)

// StyleReply turns a command's plain reply into an embed; nil keeps the text. Set by the
// moderation plugin, for its own commands.
var StyleReply func(yc *YAGCommand, data *dcmd.Data, text string) *discordgo.MessageEmbed

// ReplyEmbed is a reply: what happened in bold, and one of the jokes under it.
func ReplyEmbed(color int, fact string, jokes ...string) *discordgo.MessageEmbed {
	desc := "**" + fact + "**"
	if len(jokes) > 0 {
		desc += "\n" + jokes[rand.Intn(len(jokes))]
	}
	return &discordgo.MessageEmbed{Color: color, Description: desc}
}

// styledReply returns the embed version of a reply, or the reply itself if it has none.
func styledReply(yc *YAGCommand, data *dcmd.Data, resp any) any {
	if data.GuildData == nil || ownLook[yc.Name] {
		return resp
	}

	var text string
	switch t := resp.(type) {
	case *discordgo.MessageEmbed:
		TidyEmbed(t)
	case []*discordgo.MessageEmbed:
		for _, e := range t {
			TidyEmbed(e)
		}
	case string:
		text = t
	case *EphemeralOrGuild:
		TidyEmbed(t.Embed)
		if t.Embed == nil {
			text = t.Content
		}
	case *dcmd.TemporaryResponse:
		text, _ = t.Response.(string)
		if e, ok := t.Response.(*discordgo.MessageEmbed); ok {
			TidyEmbed(e)
		}
	}
	if text == "" || utf8.RuneCountInString(text) > 3500 {
		return resp
	}

	if data.TriggerType != dcmd.TriggerTypeSlashCommands {
		if ok, _ := bot.BotHasPermissionGS(data.GuildData.GS, data.ChannelID, discordgo.PermissionEmbedLinks); !ok {
			return resp
		}
	}

	embed := problemEmbed(text)
	if embed == nil && StyleReply != nil {
		embed = StyleReply(yc, data, text)
	}
	if embed == nil {
		embed = textEmbed(text)
	}
	if embed == nil {
		return resp
	}
	embed.Color = 0 // the dark line, like everywhere else
	if fact, ok := strings.CutPrefix(embed.Description, "**"); ok {
		embed.Description = "**" + leadingEmoji.ReplaceAllString(fact, "$1\u2002$2") // a bit more air after the emoji
	}

	switch t := resp.(type) {
	case *EphemeralOrGuild:
		return &EphemeralOrGuild{Embed: embed}
	case *dcmd.TemporaryResponse:
		return dcmd.NewTemporaryResponse(t.Duration, embed, t.EscapeEveryone)
	}
	return embed
}

// problemEmbed handles the replies every command shares: wrong arguments and errors.
func problemEmbed(text string) *discordgo.MessageEmbed {
	const invalidArgs = "\nInvalid arguments provided: "
	if i := strings.LastIndex(text, invalidArgs); i >= 0 {
		usage, problem := strings.TrimSpace(text[:i]), text[i+len(invalidArgs):]
		switch problem {
		case dcmd.ErrNotEnoughArguments.Error():
			problem = "Something's missing there!"
		case dcmd.ErrNoComboFound.Error():
			problem = "I can't make sense of that combination!"
		}
		e := ReplyEmbed(replyYellow, "🧩 "+upperFirst(problem),
			"No worries, it happens to the best of us.",
			"So close! One more try.",
			"I'm good, but I can't read minds. Yet.")
		if usage != "" {
			e.Description += " Here's how it works:\n" + usage
		}
		return e
	}

	// what the user can fix or isn't allowed to do
	for _, prefix := range []string{"Unable to run the command: ", "The command returned an error: "} {
		if detail, ok := strings.CutPrefix(text, prefix); ok {
			return withDetail(ReplyEmbed(replyYellow, "🙈 Whoops, can't do that!"), detail)
		}
	}

	// something broke, or Discord said no
	for _, prefix := range []string{"Something went wrong when running this command", "I am missing permissions to run this command", "The bot was not able to perform the action", "Took longer than "} {
		if strings.HasPrefix(text, prefix) {
			return withDetail(ReplyEmbed(replyRed, "🔌 Oops, I tripped over a cable!"), text)
		}
	}
	return nil
}

func withDetail(e *discordgo.MessageEmbed, detail string) *discordgo.MessageEmbed {
	e.Description += "\n" + upperFirst(detail)
	return e
}

func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}
