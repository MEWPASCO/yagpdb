package eventlog

import (
	"bytes"
	"embed"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/lib/dstate"
)

// Every log post has the same shape:
//
//	nickname · what happened (big title)         [their avatar]
//	**Label:** value          one fact per line, the subject first
//	**By:** who did it        second, unless a row already names them
//	**Label:** old → new      changes
//	**Content:**              longer text as a quote
//	> text
//	**Reason:** ...           always last
//	footer: [action icon] server name · IDs · time
//
// Generate the icons with: go run ./eventlog/genicons/main.go

//go:embed assets/icons/*.png
var iconFS embed.FS

const (
	colorRed    = 0xED4245
	colorYellow = 0xF0B232
	colorGreen  = 0x3BA55C
	colorBlue   = 0x5865F2
	colorPurple = 0x9B59B6
)

type logEntry struct {
	icon, title string
	color       int
	actor       *discordgo.User
	lines       []string
	footer      []string
	jump        string
	jumpLabel   string
	actorLabel  string
	actorName   string
	subject     *discordgo.User // who the post is about, on top; the actor if not set
	subjectName string
	phrase      string // top line "<name> <phrase>" instead of "<name> · <title>"
	guildID     int64  // for the server name in the footer
	files       []*discordgo.File
}

func newLog(icon, title string, color int) *logEntry {
	return &logEntry{icon: icon, title: title, color: color}
}

// by sets who did it: the one-liner on top (avatar, server nickname, what happened)
// and a row with their mention and ID.
func (l *logEntry) by(guildID int64, u *discordgo.User) *logEntry {
	return l.byNamed(guildID, u, memberName(guildID, u))
}

// about sets who the post is about, when that is not who did it (a moved member):
// they go on top instead.
func (l *logEntry) about(guildID int64, u *discordgo.User) *logEntry {
	if u != nil {
		l.subject, l.subjectName = u, memberName(guildID, u)
		l.guildID = guildID
	}
	return l
}

// byNamed is by with the name already known (a member who just left).
func (l *logEntry) byNamed(guildID int64, u *discordgo.User, name string) *logEntry {
	l.actor, l.actorName = u, name
	if guildID != 0 {
		l.guildID = guildID
	}
	return l
}

// field adds "**Label:** value"; empty values are skipped.
func (l *logEntry) field(label, value string) *logEntry {
	if value != "" {
		l.lines = append(l.lines, rowStart(label)+value)
	}
	return l
}

// quote adds a label followed by quoted text (message content).
func (l *logEntry) quote(label, text string) *logEntry {
	text = strings.TrimSpace(text)
	if text == "" {
		text = "*(no text)*"
	}
	text = trunc(text, 1000)
	l.lines = append(l.lines, strings.TrimSpace(rowStart(label))+"\n> "+strings.ReplaceAll(text, "\n", "\n> "))
	return l
}

func (l *logEntry) id(label string, id int64) *logEntry {
	if id != 0 {
		l.footer = append(l.footer, fmt.Sprintf("%s ID: %d", label, id))
	}
	return l
}

// rows puts who did it in as the second row (after the subject), unless a row already
// mentions them (message author, "Moved by", someone changing their own nickname).
func (l *logEntry) rows() []string {
	if l.actor == nil {
		return l.lines
	}
	mention := fmt.Sprintf("<@%d>", l.actor.ID)
	for _, line := range l.lines {
		if strings.Contains(line, mention) {
			return l.lines
		}
	}
	label := l.actorLabel
	if label == "" {
		label = "By"
	}
	row := rowStart(label) + userRef(l.actor)
	if l.actor.Bot {
		row = rowStart(label) + fmt.Sprintf("<@%d>", l.actor.ID) + sub("@"+l.actor.Username+" (bot)", l.actor.ID)
	}
	at := 1
	if len(l.lines) == 0 {
		at = 0
	}
	out := make([]string, 0, len(l.lines)+1)
	out = append(out, l.lines[:at]...)
	out = append(out, row)
	return append(out, l.lines[at:]...)
}

func (l *logEntry) embed() *discordgo.MessageEmbed {
	e := &discordgo.MessageEmbed{
		Color:       l.color,
		Description: trunc(strings.Join(l.rows(), rowGap), 4000),
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
	}
	top, topName, phrase := l.subject, l.subjectName, l.phrase
	if phrase == "" {
		phrase = titlePhrases[l.title].subject
	}
	if top == nil {
		top, topName, phrase = l.actor, l.actorName, titlePhrases[l.title].actor
	}
	footer := l.footer
	label := l.title // footer, next to the action icon: the server name, else the action
	if l.guildID != 0 && bot.State != nil {
		if gs := bot.State.GetGuild(l.guildID); gs != nil && gs.Name != "" {
			label = gs.Name
		}
	}
	e.Title = l.title
	if top != nil {
		// the big title says who and what, their avatar sits in the corner;
		// the action icon moves to the footer
		e.Title = oneLiner(topName, top, titleRest(l.title, phrase))
		e.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: top.AvatarURL("128")}
		footer = append([]string{label}, footer...)
	}
	if l.icon != "" && len(footer) == 0 {
		footer = []string{label}
	}
	if len(footer) > 0 {
		e.Footer = &discordgo.MessageEmbedFooter{Text: strings.Join(footer, " • ")}
		if l.icon != "" {
			e.Footer.IconURL = "attachment://" + l.icon + ".png"
		}
	}
	return e
}

func (l *logEntry) send(channelID int64) {
	if channelID == 0 {
		return
	}
	if _, err := common.BotSession.ChannelMessageSendComplex(channelID, l.message()); err != nil {
		logger.WithError(err).WithField("channel", channelID).Warn("eventlog: failed sending log embed")
	}
}

// message builds the post: the embed, its corner icon as an attached file and the link button.
func (l *logEntry) message() *discordgo.MessageSend {
	files := l.files
	if l.icon != "" {
		if data, err := iconFS.ReadFile("assets/icons/" + l.icon + ".png"); err == nil {
			files = append(files, &discordgo.File{Name: l.icon + ".png", ContentType: "image/png", Reader: bytes.NewReader(data)})
		} else {
			logger.WithError(err).Warn("eventlog: missing icon " + l.icon)
			l.icon = ""
		}
	}
	send := &discordgo.MessageSend{
		Embeds:          []*discordgo.MessageEmbed{l.embed()},
		Files:           files,
		AllowedMentions: discordgo.AllowedMentions{Parse: []discordgo.AllowedMentionType{}},
	}
	if l.jump != "" {
		label := l.jumpLabel
		if label == "" {
			label = "Jump To Message"
		}
		send.Components = []discordgo.TopLevelComponent{discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{
			discordgo.Button{Label: label, Style: discordgo.LinkButton, URL: l.jump},
		}}}
	}
	return send
}

// ---- formatting ----

func trunc(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}

func displayName(u *discordgo.User) string {
	if u.Bot {
		return u.Username + " (bot)"
	}
	return u.Username
}

// Mentions get a small grey line underneath with the plain name and ID, so the log
// stays readable after a member leaves or a channel/role is deleted (the mention then
// shows as "unknown"). The line also spaces the rows out a bit.
func sub(name string, id int64) string {
	if name == "" {
		return fmt.Sprintf("\n-# %d", id)
	}
	return fmt.Sprintf("\n-# %s · %d", name, id)
}

func userRef(u *discordgo.User) string {
	if u == nil {
		return ""
	}
	return fmt.Sprintf("<@%d>", u.ID) + sub("@"+u.Username, u.ID)
}

// lookupUser finds a member in the state, asking Discord if needed.
func lookupUser(guildID, userID int64) *discordgo.User {
	if userID == 0 {
		return nil
	}
	if ms := bot.State.GetMember(guildID, userID); ms != nil {
		u := ms.User
		return &u
	}
	if ms, err := bot.GetMember(guildID, userID); err == nil && ms != nil {
		u := ms.User
		return &u
	}
	return nil
}

func userIDRef(guildID, id int64) string {
	if u := lookupUser(guildID, id); u != nil {
		return userRef(u)
	}
	return fmt.Sprintf("<@%d>", id) + sub("", id)
}

// channelRef: the mention with only the ID underneath; the mention already shows the name.
func channelRef(gs *dstate.GuildSet, id int64) string {
	if id == 0 {
		return ""
	}
	return fmt.Sprintf("<#%d>", id) + sub("", id)
}

// namedChannelRef also writes the name underneath, for channels that may be gone soon
// (temporary voice channels): the mention then turns into "#unknown", the name stays.
func namedChannelRef(gs *dstate.GuildSet, id int64) string {
	if id == 0 {
		return ""
	}
	name := ""
	if gs != nil {
		if cs := gs.GetChannelOrThread(id); cs != nil {
			name = "#" + cs.Name
		}
	}
	return fmt.Sprintf("<#%d>", id) + sub(name, id)
}

// rowGap goes between rows: a small empty line, so the rows don't sit squashed together.
const rowGap = "\n-# \u200b\n"

func roleRef(gs *dstate.GuildSet, id int64) string {
	name := ""
	if gs != nil {
		if r := gs.GetRole(id); r != nil {
			name = "@" + r.Name
		}
	}
	return fmt.Sprintf("<@&%d>", id) + sub(name, id)
}

// goneRef is for something that was just deleted: no mention, the old name and the ID.
func goneRef(name string, id int64) string {
	return "`" + name + "`" + sub("deleted", id)
}
func ts(t time.Time) string {
	return fmt.Sprintf("<t:%d:f> (<t:%d:R>)", t.Unix(), t.Unix())
}

func jumpLink(guildID, channelID, messageID int64) string {
	return fmt.Sprintf("https://discord.com/channels/%d/%d/%d", guildID, channelID, messageID)
}

// rowStart is the start of a row: the small icon (if uploaded) and the bold label.
func rowStart(label string) string {
	if e := lineEmoji(label); e != "" {
		return e + " **" + label + ":** "
	}
	return "**" + label + ":** "
}

// memberName is the name people see in the server: nickname, else display name, else username.
func memberName(guildID int64, u *discordgo.User) string {
	if u == nil {
		return ""
	}
	if guildID != 0 && bot.State != nil {
		if ms := bot.State.GetMember(guildID, u.ID); ms != nil && ms.Member != nil && ms.Member.Nick != "" {
			return ms.Member.Nick
		}
	}
	if u.Globalname != "" {
		return u.Globalname
	}
	return u.Username
}

// oneLiner is the top line: the name, then rest (" · Message Edited" or " got banned").
func oneLiner(name string, u *discordgo.User, rest string) string {
	if name == "" {
		name = u.Username
	}
	if u.Bot {
		name += " (bot)"
	}
	return trunc(name+rest, 256)
}
