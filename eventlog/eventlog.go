// Package eventlog posts Elara-style log embeds: message edits/deletes (with saved images),
// audit log changes (channels, roles, members, server), joins/leaves and voice activity.
// AVARIA addition, not part of upstream YAGPDB.
package eventlog

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/lib/dstate"
	"github.com/karlseguin/ccache"
)

type Plugin struct{}

func (p *Plugin) PluginInfo() *common.PluginInfo {
	return &common.PluginInfo{
		Name:     "Event Log",
		SysName:  "eventlog",
		Category: common.PluginCategoryModeration,
	}
}

var logger = common.GetPluginLogger(&Plugin{})

func RegisterPlugin() {
	common.RegisterPlugin(&Plugin{})
}

// Config is stored as JSON in Redis per guild. A channel of 0 turns that log off.
type Config struct {
	Enabled bool `json:"enabled" schema:"enabled"`

	MessageChannel int64 `json:"message_channel,string" schema:"message_channel" valid:"channel,true"` // edits + deletes
	MemberChannel  int64 `json:"member_channel,string" schema:"member_channel" valid:"channel,true"`   // joins, leaves, roles, nicknames, bans
	ServerChannel  int64 `json:"server_channel,string" schema:"server_channel" valid:"channel,true"`   // channels, roles, emojis, server settings
	VoiceChannel   int64 `json:"voice_channel,string" schema:"voice_channel" valid:"channel,true"`     // join / leave / move

	// Images posted in watched channels are copied here so deleted images can still be seen.
	ImageArchiveChannel int64 `json:"image_archive_channel,string" schema:"image_archive_channel" valid:"channel,true"`
	ImageArchiveDays    int   `json:"image_archive_days" schema:"image_archive_days"`

	IgnoredChannels []int64 `json:"ignored_channels" schema:"ignored_channels"`
	IgnoreBots      bool    `json:"ignore_bots" schema:"ignore_bots"`

	// Bans, unbans, kicks and timeouts are already posted by the moderation plugin's mod log,
	// so they are left out unless this is on.
	LogModActions bool `json:"log_mod_actions" schema:"log_mod_actions"`
	// Skip server changes made by bots (e.g. temporary voice channels from a VC generator bot).
	IgnoreBotActions bool `json:"ignore_bot_actions" schema:"ignore_bot_actions"`
}

func configKey(guildID int64) string { return "eventlog_config:" + discordgo.StrID(guildID) }

func GetConfig(guildID int64) (*Config, error) {
	var conf *Config
	err := common.GetRedisJson(configKey(guildID), &conf)
	if err == nil && conf == nil {
		conf = &Config{IgnoreBots: true, ImageArchiveDays: 14}
	}
	return conf, err
}

func (c *Config) Save(guildID int64) error {
	if c.ImageArchiveDays < 1 {
		c.ImageArchiveDays = 1
	}
	if c.ImageArchiveDays > 90 {
		c.ImageArchiveDays = 90
	}
	return common.SetRedisJson(configKey(guildID), c)
}

// ignoresChannel is true for channels we never log from: ignored ones and our own log channels.
func (c *Config) ignoresChannel(channelID int64, parentID int64) bool {
	if channelID == 0 {
		return false
	}
	for _, id := range []int64{c.MessageChannel, c.MemberChannel, c.ServerChannel, c.VoiceChannel, c.ImageArchiveChannel} {
		if id != 0 && id == channelID {
			return true
		}
	}
	return slices.Contains(c.IgnoredChannels, channelID) || (parentID != 0 && slices.Contains(c.IgnoredChannels, parentID))
}

var configCache = ccache.New(ccache.Configure().MaxSize(1000))

// cachedConfig returns nil when the plugin is off for the guild.
func cachedConfig(guildID int64) *Config {
	item, err := configCache.Fetch(discordgo.StrID(guildID), 10*time.Minute, func() (any, error) {
		return GetConfig(guildID)
	})
	if err != nil {
		logger.WithError(err).WithField("guild", guildID).Error("eventlog: failed loading config")
		return nil
	}
	conf := item.Value().(*Config)
	if !conf.Enabled {
		return nil
	}
	return conf
}

// ---- embed style (Elara-like: bot as author, emoji label lines, ▸ sub lines, "By" footer) ----

const (
	colorRed    = 0xED4245
	colorYellow = 0xFEE75C
	colorGreen  = 0x57F287
	colorBlue   = 0x5865F2
	colorPurple = 0x9B59B6
)

func trunc(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}

// newEmbed starts a log embed with the bot itself as the author line, like Elara.
func newEmbed(title string, color int) *discordgo.MessageEmbed {
	e := &discordgo.MessageEmbed{Title: title, Color: color, Timestamp: time.Now().UTC().Format(time.RFC3339)}
	if u := common.BotUser; u != nil {
		e.Author = &discordgo.MessageEmbedAuthor{Name: u.String(), IconURL: u.AvatarURL("64")}
	}
	return e
}

// body builds an embed description line by line.
type body struct{ strings.Builder }

func (b *body) line(format string, args ...any) *body {
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	fmt.Fprintf(b, format, args...)
	return b
}

// kv writes "emoji **Label:** value".
func (b *body) kv(emoji, label, value string) *body {
	return b.line("%s **%s:** %s", emoji, label, value)
}

// section writes a bold header followed by "▸ " lines.
func (b *body) section(header string, lines ...string) *body {
	b.line("")
	b.line("**%s**", header)
	for _, l := range lines {
		b.line("▸ %s", l)
	}
	return b
}

// text writes a block of user text (message content) or a placeholder.
func (b *body) text(s string) *body {
	if strings.TrimSpace(s) == "" {
		s = "*(no text)*"
	}
	return b.line("%s", trunc(s, 1500))
}

func userRef(u *discordgo.User) string {
	if u == nil {
		return "*unknown*"
	}
	return fmt.Sprintf("<@%d> `@%s` (%d)", u.ID, u.Username, u.ID)
}

func userIDRef(guildID, id int64) string {
	if ms := bot.State.GetMember(guildID, id); ms != nil {
		u := ms.User
		return userRef(&u)
	}
	return fmt.Sprintf("<@%d> (%d)", id, id)
}

func channelRef(gs *dstate.GuildSet, id int64) string {
	if gs != nil {
		if cs := gs.GetChannelOrThread(id); cs != nil {
			return fmt.Sprintf("<#%d> `#%s` (%d)", id, cs.Name, id)
		}
	}
	return fmt.Sprintf("<#%d> (%d)", id, id)
}

func roleRef(gs *dstate.GuildSet, id int64) string {
	if gs != nil {
		if r := gs.GetRole(id); r != nil {
			return fmt.Sprintf("<@&%d> `%s` (%d)", id, r.Name, id)
		}
	}
	return fmt.Sprintf("<@&%d> (%d)", id, id)
}

func ts(t time.Time) string {
	return fmt.Sprintf("<t:%d:f> (<t:%d:R>)", t.Unix(), t.Unix())
}

// footer shows "By: @name (id) · ID: x" with the actor's avatar, or just the ID.
func footer(guildID, actorID int64, id string) *discordgo.MessageEmbedFooter {
	f := &discordgo.MessageEmbedFooter{Text: "ID: " + id}
	if actorID == 0 {
		return f
	}
	if ms := bot.State.GetMember(guildID, actorID); ms != nil {
		f.Text = fmt.Sprintf("By: @%s (%d) · ID: %s", ms.User.Username, actorID, id)
		f.IconURL = ms.User.AvatarURL("64")
	} else {
		f.Text = fmt.Sprintf("By: %d · ID: %s", actorID, id)
	}
	return f
}

func avatarThumb(u *discordgo.User) *discordgo.MessageEmbedThumbnail {
	if u == nil {
		return nil
	}
	return &discordgo.MessageEmbedThumbnail{URL: u.AvatarURL("256")}
}

// logMessage is one log post: the embed, an optional "Jump to message" button and files.
type logMessage struct {
	embed *discordgo.MessageEmbed
	jump  string
	files []*discordgo.File
}

func (m logMessage) send(channelID int64) {
	if channelID == 0 {
		return
	}
	m.embed.Description = trunc(m.embed.Description, 4000)
	send := &discordgo.MessageSend{
		Embeds:          []*discordgo.MessageEmbed{m.embed},
		Files:           m.files,
		AllowedMentions: discordgo.AllowedMentions{Parse: []discordgo.AllowedMentionType{}},
	}
	if m.jump != "" {
		send.Components = []discordgo.TopLevelComponent{discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{
			discordgo.Button{Label: "Jump To Message", Style: discordgo.LinkButton, URL: m.jump},
		}}}
	}
	if _, err := common.BotSession.ChannelMessageSendComplex(channelID, send); err != nil {
		logger.WithError(err).WithField("channel", channelID).Warn("eventlog: failed sending log embed")
	}
}

func jumpLink(guildID, channelID, messageID int64) string {
	return fmt.Sprintf("https://discord.com/channels/%d/%d/%d", guildID, channelID, messageID)
}
