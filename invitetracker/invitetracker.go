// Package invitetracker works out which invite each new member used and keeps per-inviter counts.
// AVARIA addition, not part of upstream YAGPDB.
package invitetracker

import (
	"time"

	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/karlseguin/ccache"
)

type Plugin struct{}

func (p *Plugin) PluginInfo() *common.PluginInfo {
	return &common.PluginInfo{
		Name:     "Invite Tracker",
		SysName:  "invitetracker",
		Category: common.PluginCategoryMisc,
	}
}

var logger = common.GetPluginLogger(&Plugin{})

func RegisterPlugin() {
	common.RegisterPlugin(&Plugin{})
	common.InitSchemas("invitetracker", dbSchemas...)
}

var dbSchemas = []string{`
CREATE TABLE IF NOT EXISTS invitetracker_joins (
	id BIGSERIAL PRIMARY KEY,
	guild_id BIGINT NOT NULL,
	user_id BIGINT NOT NULL,
	inviter_id BIGINT NOT NULL DEFAULT 0,
	code TEXT NOT NULL DEFAULT '',
	join_type SMALLINT NOT NULL,
	joined_at TIMESTAMP WITH TIME ZONE NOT NULL,
	left_at TIMESTAMP WITH TIME ZONE
);
`, `CREATE INDEX IF NOT EXISTS invitetracker_joins_inviter_idx ON invitetracker_joins(guild_id, inviter_id);`,
	`CREATE INDEX IF NOT EXISTS invitetracker_joins_user_idx ON invitetracker_joins(guild_id, user_id);`,
}

// JoinType says how a member got into the server.
type JoinType int

const (
	JoinUnknown JoinType = 0
	JoinInvite  JoinType = 1
	JoinVanity  JoinType = 2
	JoinOAuth   JoinType = 3 // bots added through the OAuth2 flow
)

// Config is stored as JSON in Redis per guild.
type Config struct {
	Enabled    bool  `json:"enabled" schema:"enabled"`
	LogChannel int64 `json:"log_channel,string" schema:"log_channel" valid:"channel,true"`
	// Members who leave within this many hours count as "fake" for their inviter.
	FakeHours int `json:"fake_hours" schema:"fake_hours"`
}

func configKey(guildID int64) string { return "invitetracker_config:" + discordgo.StrID(guildID) }

func GetConfig(guildID int64) (*Config, error) {
	var conf *Config
	err := common.GetRedisJson(configKey(guildID), &conf)
	if err == nil && conf == nil {
		conf = &Config{FakeHours: 24}
	}
	return conf, err
}

func (c *Config) Save(guildID int64) error {
	if c.FakeHours < 0 {
		c.FakeHours = 0
	}
	if c.FakeHours > 720 {
		c.FakeHours = 720
	}
	return common.SetRedisJson(configKey(guildID), c)
}

var configCache = ccache.New(ccache.Configure().MaxSize(1000))

func cachedConfig(guildID int64) (*Config, error) {
	item, err := configCache.Fetch(discordgo.StrID(guildID), 10*time.Minute, func() (any, error) {
		return GetConfig(guildID)
	})
	if err != nil {
		return nil, err
	}
	return item.Value().(*Config), nil
}

// JoinInfo describes how a member joined. Other plugins (eventlog) read it with LookupJoin.
type JoinInfo struct {
	Type      JoinType `json:"type"`
	Code      string   `json:"code,omitempty"`
	InviterID int64    `json:"inviter_id,string,omitempty"`
	Inviter   string   `json:"inviter,omitempty"` // username at the time of the join
}

// Describe returns a short human readable line, e.g. "invite abc123 from @user".
func (j *JoinInfo) Describe() string {
	switch j.Type {
	case JoinInvite:
		if j.InviterID != 0 {
			return "invite `" + j.Code + "` from <@" + discordgo.StrID(j.InviterID) + ">"
		}
		return "invite `" + j.Code + "`"
	case JoinVanity:
		return "the vanity invite"
	case JoinOAuth:
		if j.InviterID != 0 {
			return "OAuth, added by <@" + discordgo.StrID(j.InviterID) + ">"
		}
		return "OAuth (bot add)"
	}
	return "unknown"
}

func joinInfoKey(guildID, userID int64) string {
	return "invitetracker_join:" + discordgo.StrID(guildID) + ":" + discordgo.StrID(userID)
}

// LookupJoin returns how a member joined, waiting up to wait for the tracker to finish working it out.
// Returns nil if the tracker is off for the server or the join wasn't seen.
func LookupJoin(guildID, userID int64, wait time.Duration) *JoinInfo {
	deadline := time.Now().Add(wait)
	for {
		var info *JoinInfo
		if err := common.GetRedisJson(joinInfoKey(guildID, userID), &info); err == nil && info != nil {
			return info
		}
		if time.Now().After(deadline) {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
}
