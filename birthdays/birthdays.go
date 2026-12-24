// Package birthdays lets members save their birthday and celebrates it with a post, a role and some XP.
// AVARIA addition, not part of upstream YAGPDB.
package birthdays

import (
	"database/sql"
	"strings"
	"time"

	"emperror.dev/errors"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

type Plugin struct{}

func (p *Plugin) PluginInfo() *common.PluginInfo {
	return &common.PluginInfo{
		Name:     "Birthdays",
		SysName:  "birthdays",
		Category: common.PluginCategoryMisc,
	}
}

var logger = common.GetPluginLogger(&Plugin{})

func RegisterPlugin() {
	common.RegisterPlugin(&Plugin{})
	common.InitSchemas("birthdays", dbSchemas...)
}

// year is 0 if the member didn't tell it. celebrated_on is the last day (in the server's time zone)
// the birthday was celebrated, so a restart never celebrates twice.
var dbSchemas = []string{`
CREATE TABLE IF NOT EXISTS birthdays (
	guild_id BIGINT NOT NULL,
	user_id BIGINT NOT NULL,
	day SMALLINT NOT NULL,
	month SMALLINT NOT NULL,
	year SMALLINT NOT NULL DEFAULT 0,
	celebrated_on DATE,
	PRIMARY KEY (guild_id, user_id)
);
`, `
CREATE TABLE IF NOT EXISTS birthdays_configs (
	guild_id BIGINT PRIMARY KEY,
	enabled BOOLEAN NOT NULL,
	channel_id BIGINT NOT NULL,
	role_id BIGINT NOT NULL,
	hour SMALLINT NOT NULL,
	timezone TEXT NOT NULL,
	ping BOOLEAN NOT NULL,
	show_age BOOLEAN NOT NULL,
	xp INT NOT NULL,
	message TEXT NOT NULL,
	banner TEXT NOT NULL
);
`}

const (
	defaultTimezone = "Europe/Berlin"
	defaultMessage  = "Everybody say happy birthday to {member}! 🥳\nHave a wonderful day, eat too much cake and don't do anything we wouldn't do."
	maxXP           = 100000
)

type Config struct {
	Enabled  bool   `schema:"enabled"`
	Channel  int64  `schema:"channel" valid:"channel,true"`
	Role     int64  `schema:"role" valid:"role,true"`
	Hour     int    `schema:"hour" valid:"0,23"`
	Timezone string `schema:"timezone" valid:",1,64"`
	Ping     bool   `schema:"ping"`
	ShowAge  bool   `schema:"show_age"`
	XP       int    `schema:"xp" valid:"0,100000"`
	Message  string `schema:"message" valid:",0,1000"`
	Banner   string `schema:"banner" valid:",0,500"`
}

func defaultConfig() *Config {
	return &Config{Hour: 9, Timezone: defaultTimezone, Ping: true, ShowAge: true, Message: defaultMessage}
}

func (c *Config) location() *time.Location {
	if loc, err := time.LoadLocation(c.Timezone); err == nil && c.Timezone != "" {
		return loc
	}
	loc, err := time.LoadLocation(defaultTimezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

const configColumns = "enabled, channel_id, role_id, hour, timezone, ping, show_age, xp, message, banner"

func (c *Config) fields() []any {
	return []any{&c.Enabled, &c.Channel, &c.Role, &c.Hour, &c.Timezone, &c.Ping, &c.ShowAge, &c.XP, &c.Message, &c.Banner}
}

func GetConfig(guildID int64) (*Config, error) {
	c := defaultConfig()
	err := common.PQ.QueryRow("SELECT "+configColumns+" FROM birthdays_configs WHERE guild_id = $1", guildID).Scan(c.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultConfig(), nil
	}
	return c, err
}

func (c *Config) Save(guildID int64) error {
	c.Hour = min(max(c.Hour, 0), 23)
	c.XP = min(max(c.XP, 0), maxXP)
	if strings.TrimSpace(c.Message) == "" {
		c.Message = defaultMessage
	}
	_, err := common.PQ.Exec(`INSERT INTO birthdays_configs (guild_id, `+configColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (guild_id) DO UPDATE SET enabled = $2, channel_id = $3, role_id = $4, hour = $5, timezone = $6,
			ping = $7, show_age = $8, xp = $9, message = $10, banner = $11`,
		append([]any{guildID}, c.fields()...)...)
	return err
}

// Birthday is one member's entry.
type Birthday struct {
	UserID int64
	Day    int
	Month  time.Month
	Year   int // 0 = not told
}

func setBirthday(guildID int64, b Birthday) error {
	// celebrated_on stays, so changing the date back and forth doesn't give presents twice
	_, err := common.PQ.Exec(`INSERT INTO birthdays (guild_id, user_id, day, month, year) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (guild_id, user_id) DO UPDATE SET day = $3, month = $4, year = $5`,
		guildID, b.UserID, b.Day, int(b.Month), b.Year)
	return err
}

// removeBirthday forgets the date. If it was celebrated before, only that day is kept, or removing and
// adding it again would give a second party.
func removeBirthday(guildID, userID int64) (bool, error) {
	res, err := common.PQ.Exec("UPDATE birthdays SET day = 0, month = 0, year = 0 WHERE guild_id = $1 AND user_id = $2 AND day != 0", guildID, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	_, err = common.PQ.Exec("DELETE FROM birthdays WHERE guild_id = $1 AND user_id = $2 AND day = 0 AND celebrated_on IS NULL", guildID, userID)
	return n > 0, err
}

func getBirthday(guildID, userID int64) (*Birthday, error) {
	b := &Birthday{UserID: userID}
	err := common.PQ.QueryRow("SELECT day, month, year FROM birthdays WHERE guild_id = $1 AND user_id = $2 AND day != 0", guildID, userID).
		Scan(&b.Day, &b.Month, &b.Year)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return b, err
}

func allBirthdays(guildID int64) ([]Birthday, error) {
	return queryBirthdays("SELECT user_id, day, month, year FROM birthdays WHERE guild_id = $1 AND day != 0", guildID)
}

// claimToday marks everybody whose birthday is today as celebrated and returns them. Whoever was
// celebrated within the last 300 days is left out: moving your birthday around gives no second party.
func claimToday(guildID int64, today time.Time) ([]Birthday, error) {
	days := daysToCelebrate(today)
	second := days[len(days)-1] // 29 February on the 28th in normal years, else the same day again
	return queryBirthdays(`UPDATE birthdays SET celebrated_on = $2::date
		WHERE guild_id = $1 AND ((day = $3 AND month = $4) OR (day = $5 AND month = $6))
			AND (celebrated_on IS NULL OR celebrated_on < $2::date - 300)
		RETURNING user_id, day, month, year`,
		guildID, today.Format(time.DateOnly), days[0].Day, int(days[0].Month), second.Day, int(second.Month))
}

func queryBirthdays(query string, args ...any) ([]Birthday, error) {
	rows, err := common.PQ.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Birthday
	for rows.Next() {
		var b Birthday
		if err := rows.Scan(&b.UserID, &b.Day, &b.Month, &b.Year); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func mention(userID int64) string { return "<@" + discordgo.StrID(userID) + ">" }

// IsToday says if a member has their birthday today, in the time zone of the server.
func IsToday(guildID, userID int64, at time.Time) (bool, error) {
	b, err := getBirthday(guildID, userID)
	if err != nil || b == nil {
		return false, err
	}
	conf, err := GetConfig(guildID)
	if err != nil {
		return false, err
	}
	for _, d := range daysToCelebrate(at.In(conf.location())) {
		if d.Day == b.Day && d.Month == b.Month {
			return true, nil
		}
	}
	return false, nil
}
