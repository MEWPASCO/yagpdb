package commands

// AVARIA: one look for the embeds of all built-in commands: a title, rows with some air
// between them, and the dark line on the left. exec/execAdmin in custom commands still get
// the original embed.

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/botlabs-gg/yagpdb/v2/bot/paginatedmessages"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

// RowGap goes between two rows of a description.
const RowGap = "\n-# \u200b\n"

const (
	maxDescription = 4096
	maxAiryRows    = 10 // more rows than this get no gap, or the embed is a mile long
	maxInlineValue = 80
	maxCodeWidth   = 56 // wider code lines wrap in an embed
)

func init() {
	paginatedmessages.StyleEmbed = TidyEmbed
}

// these post what somebody wrote, so nothing is changed
var ownLook = map[string]bool{"CustomEmbed": true, "SimpleEmbed": true, "Eval": true}

var (
	userInTitle  = regexp.MustCompile(`^(.+?) - User ?: ?(\d{17,20})$`)
	leadingEmoji = regexp.MustCompile(`^([\x{2300}-\x{23FF}\x{2600}-\x{27BF}\x{1F300}-\x{1FAFF}]\x{FE0F}?) ?([^\s\x{2002}\x{2300}-\x{23FF}\x{2600}-\x{27BF}\x{1F300}-\x{1FAFF}])`)
)

// TidyEmbed puts an embed in our layout. Doing it twice changes nothing.
func TidyEmbed(e *discordgo.MessageEmbed) {
	if e == nil {
		return
	}
	e.Color = 0
	e.Timestamp = ""

	if e.Author != nil {
		if e.Title == "" {
			e.Title, e.URL = e.Author.Name, e.Author.URL
		}
		e.Author = nil
	}

	var rows []string
	member := ""
	if m := userInTitle.FindStringSubmatch(e.Title); m != nil {
		e.Title = m[1]
		member = "**Member:** <@" + m[2] + ">\n-# " + m[2]
		rows = append(rows, member)
	}
	e.Title = leadingEmoji.ReplaceAllString(e.Title, "$1\u2002$2")

	if d := strings.TrimSpace(e.Description); d != "" {
		rows = append(rows, d)
	}
	for _, f := range e.Fields {
		rows = append(rows, fieldRow(f))
	}

	gap := RowGap
	if len(rows) > maxAiryRows {
		gap = "\n"
	}
	if d := strings.Join(rows, gap); utf8.RuneCountInString(d) <= maxDescription {
		e.Description, e.Fields = d, nil
	} else if member != "" {
		// too long for one text, the fields stay; the title just lost the member though
		e.Description = strings.TrimSuffix(member+RowGap+e.Description, RowGap)
	}
}

func fieldRow(f *discordgo.MessageEmbedField) string {
	name := strings.TrimSuffix(strings.Trim(f.Name, " \u200b\u2800"), ":")
	value := strings.TrimSpace(f.Value)
	switch {
	case name == "":
		return value
	case strings.Contains(value, "\n") || strings.HasPrefix(value, "```") || utf8.RuneCountInString(value) > maxInlineValue:
		return "**" + name + "**\n" + value
	}
	return "**" + name + ":** " + value
}

// textEmbed is a plain reply in a box. nil keeps the text: links need it for their preview,
// mentions for the ping, and wide code would wrap.
func textEmbed(text string) *discordgo.MessageEmbed {
	if strings.Contains(text, "http") || strings.Contains(text, "<@") {
		return nil
	}
	if strings.Contains(text, "`") {
		for _, line := range strings.Split(text, "\n") {
			if utf8.RuneCountInString(line) > maxCodeWidth {
				return nil
			}
		}
	}
	return &discordgo.MessageEmbed{Description: text}
}
