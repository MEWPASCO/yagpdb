// Package dashlayout lets a server hide dashboard sidebar pages it doesn't use,
// the "New!" badges and the Quick Setup banner. Only changes what the dashboard
// shows: hidden pages keep working and their settings are kept.
// AVARIA addition, not part of upstream YAGPDB.
package dashlayout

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
		Name:     "Dashboard Layout",
		SysName:  "dashlayout",
		Category: common.PluginCategoryMisc,
	}
}

func RegisterPlugin() {
	common.RegisterPlugin(&Plugin{})
}

// Config is stored as JSON in Redis per guild.
type Config struct {
	HideNewBadges  bool     `json:"hide_new_badges" schema:"hide_new_badges"`
	HideQuickSetup bool     `json:"hide_quick_setup" schema:"hide_quick_setup"`
	ClassicLook    bool     `json:"classic_look" schema:"classic_look"` // off = avaria-theme.css
	HiddenPages    []string `json:"hidden_pages" schema:"hidden_pages"` // "Category/url"
}

func (c *Config) hides(key string) bool { return slices.Contains(c.HiddenPages, key) }

func configKey(guildID int64) string { return "dashlayout_config:" + discordgo.StrID(guildID) }

var configCache = ccache.New(ccache.Configure().MaxSize(1000))

func GetConfig(guildID int64) (*Config, error) {
	item, err := configCache.Fetch(discordgo.StrID(guildID), time.Minute, func() (any, error) {
		var conf *Config
		if err := common.GetRedisJson(configKey(guildID), &conf); err != nil {
			return nil, err
		}
		if conf == nil {
			conf = &Config{}
		}
		return conf, nil
	})
	if err != nil {
		return nil, err
	}
	return item.Value().(*Config), nil
}

func (c *Config) Save(guildID int64) error {
	if err := common.SetRedisJson(configKey(guildID), c); err != nil {
		return err
	}
	configCache.Delete(discordgo.StrID(guildID))
	return nil
}
