// Package eventlog posts Elara-style log embeds: message edits/deletes (with saved images),
// audit log changes (channels, roles, members, server), joins/leaves and voice activity.
// AVARIA addition, not part of upstream YAGPDB.
package eventlog

import (
	"slices"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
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
