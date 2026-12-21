package eventlog

import (
	"slices"
	"strings"

	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

// Post lets other plugins (the mod log) write posts in the event log style:
// a one-liner on top (avatar, name, what happened), one row per fact, an icon in the corner.
type Post struct{ e *logEntry }

// Colours used for the posts.
const (
	ColorRed    = colorRed
	ColorYellow = colorYellow
	ColorGreen  = colorGreen
	ColorBlue   = colorBlue
	ColorPurple = colorPurple
)

// NewPost starts a post. icon is the name of a file in eventlog/assets/icons, without .png.
func NewPost(icon, title string, color int) *Post {
	return &Post{e: newLog(icon, title, color)}
}

// By sets who did it: a row right after the first one, labelled e.g. "By", and the
// one-liner on top (avatar, server nickname, title) unless About is set. nil adds nothing.
func (p *Post) By(guildID int64, u *discordgo.User, label string) *Post {
	if u != nil {
		p.e.by(guildID, u)
		p.e.actorLabel = label
	}
	return p
}

// About puts the member the post is about on top, with phrase after their name
// ("got banned"), instead of who did it. nil adds nothing.
func (p *Post) About(guildID int64, u *discordgo.User, phrase string) *Post {
	if u != nil {
		p.e.about(guildID, u)
		p.e.phrase = phrase
	}
	return p
}

// Field adds a "**Label:** value" row with its small icon; empty values are skipped.
func (p *Post) Field(label, value string) *Post { p.e.field(label, value); return p }

// UserField adds a row with the mention and "@name · ID" underneath.
func (p *Post) UserField(label string, u *discordgo.User) *Post {
	return p.Field(label, userRef(u))
}

// ID adds a "<label> ID" row.
func (p *Post) ID(label string, id int64) *Post { p.e.id(label, id); return p }

// Button adds a link button under the post.
func (p *Post) Button(label, url string) *Post {
	p.e.jump, p.e.jumpLabel = url, label
	return p
}

// Message returns the finished post, ready for ChannelMessageSendComplex.
func (p *Post) Message() *discordgo.MessageSend { return p.e.message() }

// UserRef is a mention with "@name · ID" underneath, as in every row about a user.
func UserRef(u *discordgo.User) string { return userRef(u) }

// Quote adds a row with longer text as a quote.
func (p *Post) Quote(label, text string) *Post { p.e.quote(label, text); return p }

// SetRow puts a "**Label:** value" row at the end of a finished post's text, replacing a
// row with that label if it is there already.
func SetRow(desc, label, value string) string {
	rows := strings.Split(desc, rowGap)
	rows = slices.DeleteFunc(rows, func(row string) bool {
		return !strings.Contains(row, "\n> ") && strings.Contains(row, "**"+label+":** ")
	})
	return strings.Join(append(rows, rowStart(label)+value), rowGap)
}
