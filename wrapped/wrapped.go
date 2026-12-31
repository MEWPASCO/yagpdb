// Package wrapped quietly counts messages and time in voice, for a recap at the end of the year.
// It saves numbers only, never what somebody wrote or said, and members can turn it off for themselves.
// AVARIA addition, not part of upstream YAGPDB.
package wrapped

import (
	"cmp"
	"database/sql"
	"slices"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/lib/pq"
)

type Plugin struct{}

func (p *Plugin) PluginInfo() *common.PluginInfo {
	return &common.PluginInfo{
		Name:     "Wrapped",
		SysName:  "wrapped",
		Category: common.PluginCategoryMisc,
	}
}

var logger = common.GetPluginLogger(&Plugin{})

func RegisterPlugin() {
	common.RegisterPlugin(&Plugin{})
	common.InitSchemas("wrapped", dbSchemas...)
}

// voice is every minute in a voice channel, together only the ones with somebody else and not deafened.
// In wrapped_pairs user_a is always the smaller id. Members in wrapped_off aren't counted.
var dbSchemas = []string{`
CREATE TABLE IF NOT EXISTS wrapped_days (
	guild_id BIGINT NOT NULL,
	user_id BIGINT NOT NULL,
	day DATE NOT NULL,
	messages INT NOT NULL DEFAULT 0,
	voice INT NOT NULL DEFAULT 0,
	together INT NOT NULL DEFAULT 0,
	PRIMARY KEY (guild_id, user_id, day)
);
`, `
CREATE TABLE IF NOT EXISTS wrapped_pairs (
	guild_id BIGINT NOT NULL,
	year SMALLINT NOT NULL,
	user_a BIGINT NOT NULL,
	user_b BIGINT NOT NULL,
	minutes INT NOT NULL,
	PRIMARY KEY (guild_id, year, user_a, user_b)
);
`, `
CREATE TABLE IF NOT EXISTS wrapped_off (
	guild_id BIGINT NOT NULL,
	user_id BIGINT NOT NULL,
	PRIMARY KEY (guild_id, user_id)
);
`}

var location = func() *time.Location {
	if loc, err := time.LoadLocation("Europe/Berlin"); err == nil {
		return loc
	}
	return time.UTC
}()

func today(now time.Time) string { return now.In(location).Format(time.DateOnly) }

const countMessageSQL = `INSERT INTO wrapped_days (guild_id, user_id, day, messages)
	SELECT $1, $2, $3::date, 1 WHERE NOT EXISTS (SELECT 1 FROM wrapped_off WHERE guild_id = $1 AND user_id = $2)
	ON CONFLICT (guild_id, user_id, day) DO UPDATE SET messages = wrapped_days.messages + 1`

func countMessage(guildID, userID int64, now time.Time) error {
	_, err := common.PQ.Exec(countMessageSQL, guildID, userID, today(now))
	return err
}

// minute is what one look at the voice channels of a server found.
type minute struct {
	users, together []int64
	a, b            []int64 // the pairs
}

// look sorts out who gets this minute. Bots don't count, and the AFK channel doesn't either.
func look(states []discordgo.VoiceState, afk int64, off, bots map[int64]bool) minute {
	var m minute
	rooms := map[int64][]int64{} // who can hear the others
	company := map[int64]int{}   // everybody, also the ones who aren't counted
	for _, vs := range states {
		if vs.ChannelID == 0 || vs.ChannelID == afk || bots[vs.UserID] {
			continue
		}
		company[vs.ChannelID]++
		if off[vs.UserID] {
			continue
		}
		m.users = append(m.users, vs.UserID)
		if !vs.Deaf && !vs.SelfDeaf {
			rooms[vs.ChannelID] = append(rooms[vs.ChannelID], vs.UserID)
		}
	}
	for channel, users := range rooms {
		if company[channel] < 2 {
			continue
		}
		slices.Sort(users)
		m.together = append(m.together, users...)
		for i, a := range users {
			for _, b := range users[i+1:] {
				m.a, m.b = append(m.a, a), append(m.b, b)
			}
		}
	}
	slices.SortFunc(m.users, cmp.Compare[int64])
	return m
}

const (
	countVoiceSQL = `INSERT INTO wrapped_days (guild_id, user_id, day, voice, together)
	SELECT $1, u, $2::date, 1, CASE WHEN u = ANY($4::bigint[]) THEN 1 ELSE 0 END FROM unnest($3::bigint[]) AS u
	ON CONFLICT (guild_id, user_id, day) DO UPDATE SET voice = wrapped_days.voice + 1, together = wrapped_days.together + EXCLUDED.together`

	countPairsSQL = `INSERT INTO wrapped_pairs (guild_id, year, user_a, user_b, minutes)
	SELECT $1, $2, a, b, 1 FROM unnest($3::bigint[], $4::bigint[]) AS t(a, b)
	ON CONFLICT (guild_id, year, user_a, user_b) DO UPDATE SET minutes = wrapped_pairs.minutes + 1`
)

func (m minute) save(guildID int64, now time.Time) error {
	if len(m.users) == 0 {
		return nil
	}
	return common.SqlTX(func(tx *sql.Tx) error {
		if _, err := tx.Exec(countVoiceSQL, guildID, today(now), pq.Array(m.users), pq.Array(m.together)); err != nil || len(m.a) == 0 {
			return err
		}
		_, err := tx.Exec(countPairsSQL, guildID, now.In(location).Year(), pq.Array(m.a), pq.Array(m.b))
		return err
	})
}

func turnedOff(guildID int64) (map[int64]bool, error) {
	rows, err := common.PQ.Query("SELECT user_id FROM wrapped_off WHERE guild_id = $1", guildID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	off := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		off[id] = true
	}
	return off, rows.Err()
}

func setOff(guildID, userID int64, off bool) error {
	q := "DELETE FROM wrapped_off WHERE guild_id = $1 AND user_id = $2"
	if off {
		q = "INSERT INTO wrapped_off (guild_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING"
	}
	_, err := common.PQ.Exec(q, guildID, userID)
	return err
}

// forget stops counting and deletes every number of a member.
func forget(guildID, userID int64) error {
	return common.SqlTX(func(tx *sql.Tx) error {
		for _, q := range []string{
			"INSERT INTO wrapped_off (guild_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING",
			"DELETE FROM wrapped_days WHERE guild_id = $1 AND user_id = $2",
			"DELETE FROM wrapped_pairs WHERE guild_id = $1 AND (user_a = $2 OR user_b = $2)",
		} {
			if _, err := tx.Exec(q, guildID, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

const totalsSQL = `SELECT COALESCE(SUM(messages), 0), COALESCE(SUM(voice), 0),
	EXISTS (SELECT 1 FROM wrapped_off WHERE guild_id = $1 AND user_id = $2)
	FROM wrapped_days WHERE guild_id = $1 AND user_id = $2 AND day >= make_date($3, 1, 1) AND day < make_date($3 + 1, 1, 1)`

func totals(guildID, userID int64, year int) (messages, voice int, off bool, err error) {
	err = common.PQ.QueryRow(totalsSQL, guildID, userID, year).Scan(&messages, &voice, &off)
	return
}
