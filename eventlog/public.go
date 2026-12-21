package eventlog

import "github.com/botlabs-gg/yagpdb/v2/lib/discordgo"

// Post lets other plugins (the mod log) write posts in the event log style:
// who did it on top, a title, one row per fact, an icon in the corner.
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

// By sets who did it: a row right after the first one, labelled e.g. "Moderator".
// nil adds nothing.
func (p *Post) By(u *discordgo.User, label string) *Post {
	if u != nil {
		p.e.by(u)
		p.e.actorLabel = label
	}
	return p
}

// Field adds a "**Label:** value" row with its small icon; empty values are skipped.
func (p *Post) Field(label, value string) *Post { p.e.field(label, value); return p }

// UserField adds a row with the mention and "@name · ID" underneath.
func (p *Post) UserField(label string, u *discordgo.User) *Post {
	return p.Field(label, userRef(u))
}

// ID adds "<label> ID: <id>" to the footer.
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
