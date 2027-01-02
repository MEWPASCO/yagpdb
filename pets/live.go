package pets

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/bot/eventsystem"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/mediocregopher/radix/v3"
)

// The messages about the pets of members keep themselves up to date. The bot remembers the last ones
// of every pet, changes them when the pet hatched, came home or looks different by now, and tells the
// owner when it hatched or grew up.

const (
	liveMessages = 3                    // per pet, there is only more than one if some are pinned
	liveTime     = 365 * 24 * time.Hour // how long a message is remembered, the next one replaces it
	liveCalm     = 24 * time.Hour       // after that only hatching and walks change it
	livePause    = time.Hour            // between two changes that aren't important
	tellPause    = 10 * 60              // seconds, if telling didn't work

	tellFrom, tellTo = 9, 22 // nobody wants a ping at night
)

type liveMessage struct {
	channelID, id int64
	touched       time.Time
	shape         string
}

func liveKey(guildID, ownerID int64) string { return fmt.Sprintf("pets_live:%d:%d", guildID, ownerID) }
func sightKey(guildID, ownerID int64) string {
	return fmt.Sprintf("pets_sight:%d:%d", guildID, ownerID)
}

// shape is what the buttons of a pet message say about it: "egg", "walk" or "home". "" if it isn't
// about the pet of a member.
func shape(rows []discordgo.TopLevelComponent) (shape string, ownerID int64) {
	keys, owner := map[string]bool{}, int64(0)
	for _, row := range rows {
		var in []discordgo.InteractiveComponent
		switch r := row.(type) {
		case discordgo.ActionsRow:
			in = r.Components
		case *discordgo.ActionsRow:
			in = r.Components
		}
		for _, c := range in {
			id := ""
			switch b := c.(type) {
			case discordgo.Button:
				id = b.CustomID
			case *discordgo.Button:
				id = b.CustomID
			}
			if key, o, ok := parseButton(id); ok && o != 0 {
				keys[key], owner = true, o
			}
		}
	}
	switch {
	case keys["feed"]:
		return "home", owner
	case keys["cuddle"]:
		return "egg", owner
	case keys["shop"] && len(keys) == 1:
		return "walk", owner
	}
	return "", 0
}

// handleLive remembers the pet messages of the bot, new ones and those that somebody just clicked.
func handleLive(evt *eventsystem.EventData) {
	var m *discordgo.Message
	if evt.Type == eventsystem.EventMessageUpdate {
		m = evt.MessageUpdate().Message
	} else {
		m = evt.MessageCreate().Message
	}
	if m.GuildID == 0 || m.Author == nil || m.Author.ID != common.BotUser.ID {
		return
	}
	s, ownerID := shape(m.Components)
	if s == "" {
		return
	}
	if err := remember(m.GuildID, ownerID, liveMessage{m.ChannelID, m.ID, time.Now(), s}); err != nil {
		logger.WithError(err).WithField("guild", m.GuildID).Error("pets: couldn't remember a message")
		return
	}
	if err := tidy(m.GuildID, ownerID); err != nil {
		logger.WithError(err).WithField("guild", m.GuildID).Warn("pets: couldn't remove an older message")
	}
}

func remember(guildID, ownerID int64, m liveMessage) error {
	key := liveKey(guildID, ownerID)
	err := common.RedisPool.Do(radix.FlatCmd(nil, "HSET", key, m.field(), fmt.Sprintf("%d %s", m.touched.Unix(), m.shape)))
	if err == nil {
		err = common.RedisPool.Do(radix.FlatCmd(nil, "EXPIRE", key, int(liveTime/time.Second)))
	}
	return err
}

func (m liveMessage) field() string {
	return discordgo.StrID(m.channelID) + ":" + discordgo.StrID(m.id)
}

func forgetLive(guildID, ownerID int64, m liveMessage) {
	common.RedisPool.Do(radix.Cmd(nil, "HDEL", liveKey(guildID, ownerID), m.field()))
}

// loadLive returns the messages of a pet, the newest one first.
func loadLive(guildID, ownerID int64) ([]liveMessage, error) {
	all := map[string]string{}
	if err := common.RedisPool.Do(radix.Cmd(&all, "HGETALL", liveKey(guildID, ownerID))); err != nil {
		return nil, err
	}
	return parseLive(all), nil
}

func parseLive(all map[string]string) []liveMessage {
	var out []liveMessage
	for field, value := range all {
		channel, id, _ := strings.Cut(field, ":")
		touched, shape, _ := strings.Cut(value, " ")
		c, err1 := strconv.ParseInt(channel, 10, 64)
		m, err2 := strconv.ParseInt(id, 10, 64)
		t, err3 := strconv.ParseInt(touched, 10, 64)
		if errors.Join(err1, err2, err3) == nil {
			out = append(out, liveMessage{c, m, time.Unix(t, 0), shape})
		}
	}
	slices.SortFunc(out, func(a, b liveMessage) int { return int(min(max(b.id-a.id, -1), 1)) })
	return out
}

// sight is what a pet looks like, roughly. While it stays the same there is no reason to change a message.
func (p *Pet) sight(hour int) string {
	if p.Stage() == Egg {
		return "egg " + p.hint()
	}
	return fmt.Sprintf("%s %d %d %d %s", p.Stage(), p.mood(hour), int(p.Food/20), int(p.Joy/20), p.Name)
}

// outdated returns the messages that have to change. sameSight is whether the newest one already
// shows the pet like this.
func outdated(all []liveMessage, p *Pet, now time.Time, sameSight bool) []liveMessage {
	want, _ := shape(buttons(p))
	var out []liveMessage
	for i, m := range all {
		posted := bot.SnowflakeToTime(m.id)
		if m.shape != want || i == 0 && !sameSight && now.Sub(posted) < liveCalm && now.Sub(m.touched) >= livePause {
			out = append(out, m)
		}
	}
	return out
}

// lookAfterMembers does that for all pets of a server, once a minute.
func lookAfterMembers(guildID int64, now time.Time) error {
	conf, err := GetConfig(guildID)
	if err != nil || !conf.Personal {
		return err
	}
	rows, err := common.PQ.Query("SELECT "+petColumns+" FROM pets WHERE guild_id = $1 AND owner_id != 0", guildID)
	if err != nil {
		return err
	}
	var all []*Pet
	for rows.Next() {
		p := &Pet{}
		if err := rows.Scan(p.fields()...); err != nil {
			rows.Close()
			return err
		}
		all = append(all, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range all {
		if err := lookAfterMember(guildID, p, conf, now); err != nil {
			logger.WithError(err).WithField("guild", guildID).Error("pets: failed looking after a pet")
		}
	}
	return nil
}

func lookAfterMember(guildID int64, p *Pet, conf *Config, now time.Time) error {
	hour := now.In(conf.location()).Hour()
	p.advance(now) // only to see what it is like now, withPet saves it later
	if p.Walking && !now.Before(p.WalkUntil) {
		p.Walking = false
	}
	all, err := loadLive(guildID, p.OwnerID)
	if err != nil {
		return err
	}
	channel := conf.Channel
	if channel == 0 && len(all) > 0 {
		channel = all[0].channelID
	}
	if p.Stage() > p.Announced && channel != 0 && hour >= tellFrom && hour < tellTo {
		if free, err := common.TryLockRedisKey(fmt.Sprintf("pets_tell:%d:%d", guildID, p.OwnerID), tellPause); err != nil {
			return err
		} else if free {
			if err := tellOwner(guildID, p.OwnerID, channel, conf, now); err != nil {
				return err
			}
		}
	}

	seen, sight := "", p.sight(hour)
	if len(all) > 0 {
		if err := common.RedisPool.Do(radix.Cmd(&seen, "GET", sightKey(guildID, p.OwnerID))); err != nil {
			return err
		}
	}
	old := outdated(all, p, now, seen == sight)
	if len(old) == 0 {
		return nil
	}
	if err := refresh(guildID, p.OwnerID, conf, now, old); err != nil {
		return err
	}
	return common.RedisPool.Do(radix.FlatCmd(nil, "SET", sightKey(guildID, p.OwnerID), sight, "EX", int(liveTime/time.Second)))
}

// refresh shows the pet as it is now in messages that are already there.
func refresh(guildID, ownerID int64, conf *Config, now time.Time, all []liveMessage) error {
	p, err := withPet(guildID, ownerID, conf, now, nil)
	if errors.Is(err, errNoPet) {
		return nil
	}
	if err != nil {
		return err
	}
	// the news stay until the owner really looks at the pet
	c, err := show(guildID, p, conf, now, readNews(guildID, ownerID))
	if err != nil {
		return err
	}
	s, _ := shape(c.Buttons)
	defer lockLive(guildID, ownerID)()
	ping, err := loadPing(guildID, ownerID)
	if err != nil {
		return err
	}
	for _, m := range all {
		if ping.short && ping.id == m.id { // it just shrank
			continue
		}
		if err := c.edit(m.channelID, m.id); err != nil {
			if goneForGood(err) {
				forgetLive(guildID, ownerID, m)
				continue
			}
			logger.WithError(err).WithField("guild", guildID).Warn("pets: couldn't refresh a message")
		}
		// also if it didn't work, so it isn't tried every minute
		if err := remember(guildID, ownerID, liveMessage{m.channelID, m.id, now, s}); err != nil {
			return err
		}
	}
	return nil
}

// goneForGood: the message was deleted, or the bot can't see the channel anymore.
func goneForGood(err error) bool {
	return common.IsDiscordErr(err, discordgo.ErrCodeUnknownMessage, discordgo.ErrCodeUnknownChannel, discordgo.ErrCodeMissingAccess)
}

// freshen changes a message somebody clicked for nothing, if it shows an egg that hatched long ago.
func freshen(guildID, ownerID int64, m *discordgo.Message, now time.Time) error {
	if m == nil || ownerID == 0 {
		return nil
	}
	before, owner := shape(m.Components)
	if before == "" || owner != ownerID {
		return nil
	}
	conf, err := GetConfig(guildID)
	if err != nil || !conf.Personal {
		return err
	}
	p, err := withPet(guildID, ownerID, conf, now, nil)
	if errors.Is(err, errNoPet) {
		return nil
	}
	if err != nil {
		return err
	}
	if after, _ := shape(buttons(p)); after == before {
		return nil
	}
	return refresh(guildID, ownerID, conf, now, []liveMessage{{channelID: m.ChannelID, id: m.ID}})
}

// tellOwner posts that a pet hatched or grew up, with a ping. That happens five times in the life of a pet.
func tellOwner(guildID, ownerID, channelID int64, conf *Config, now time.Time) error {
	if _, err := bot.GetMember(guildID, ownerID); err != nil {
		return nil // not here anymore, or Discord has a problem
	}
	p, err := withPet(guildID, ownerID, conf, now, nil)
	if errors.Is(err, errNoPet) {
		return nil
	}
	if err != nil {
		return err
	}
	hatched := p.Announced == Egg
	grew, err := growthNews(guildID, p)
	if err != nil || grew == "" {
		return err
	}
	news := join(takeNews(guildID, ownerID), grew)
	c, err := show(guildID, p, conf, now, news)
	if err == nil {
		m := c.message()
		m.Content = pingText(ownerID, p.Name, hatched) // stays when somebody presses a button
		m.AllowedMentions = discordgo.AllowedMentions{Users: []int64{ownerID}}
		err = postPing(guildID, ownerID, channelID, m)
	}
	if err != nil {
		saveNews(guildID, ownerID, news) // then the owner sees it next time
		logger.WithError(err).WithField("guild", guildID).Warn("pets: couldn't tell an owner about the pet")
	}
	return nil
}
