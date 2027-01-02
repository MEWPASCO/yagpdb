package pets

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/eventlog"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/mediocregopher/radix/v3"
)

// Every pet has one message: a new one takes the place of the older ones. Only the ping about
// hatching or growing up waits for the owner. If somebody else opens the pet before, it shrinks
// to a line of text, so the pet still isn't there twice.

var liveLocks sync.Map

// sorted is false until the messages from before are sorted out, tidy would delete too many of them.
var sorted atomic.Bool

// lockLive is for everything that deletes or changes the messages of a pet on its own.
func lockLive(guildID, ownerID int64) (unlock func()) {
	l, _ := liveLocks.LoadOrStore([2]int64{guildID, ownerID}, &sync.Mutex{})
	l.(*sync.Mutex).Lock()
	return l.(*sync.Mutex).Unlock
}

// waitingPing is the last ping the owner hasn't seen yet.
type waitingPing struct {
	channelID, id int64
	short         bool
}

func pingKey(guildID, ownerID int64) string { return fmt.Sprintf("pets_ping:%d:%d", guildID, ownerID) }

func (w waitingPing) String() string { return fmt.Sprintf("%d:%d:%t", w.channelID, w.id, w.short) }

func parsePing(text string) (w waitingPing) {
	parts := strings.Split(text, ":")
	if len(parts) != 3 {
		return waitingPing{}
	}
	c, err1 := strconv.ParseInt(parts[0], 10, 64)
	id, err2 := strconv.ParseInt(parts[1], 10, 64)
	if errors.Join(err1, err2) != nil {
		return waitingPing{}
	}
	return waitingPing{c, id, parts[2] == "true"}
}

func loadPing(guildID, ownerID int64) (waitingPing, error) {
	var text string
	err := common.RedisPool.Do(radix.Cmd(&text, "GET", pingKey(guildID, ownerID)))
	return parsePing(text), err
}

func savePing(guildID, ownerID int64, w waitingPing) error {
	return common.RedisPool.Do(radix.FlatCmd(nil, "SET", pingKey(guildID, ownerID), w.String(), "EX", int(liveTime/time.Second)))
}

// tidy removes all messages of a pet but the newest one.
func tidy(guildID, ownerID int64) error {
	if !sorted.Load() {
		return nil
	}
	defer lockLive(guildID, ownerID)()
	all, err := loadLive(guildID, ownerID)
	if err != nil || len(all) < 2 {
		return err
	}
	ping, err := loadPing(guildID, ownerID)
	if err != nil {
		return err
	}
	var errs error
	for i, m := range all[1:] {
		if err := clearMessage(guildID, ownerID, m, ping); err != nil {
			errs = errors.Join(errs, err)
		}
		if i+1 >= liveMessages { // pinned, or it didn't work
			forgetLive(guildID, ownerID, m)
		}
	}
	return errs
}

// clearMessage deletes a message, or shrinks it if it's the ping the owner waits for. Pinned ones stay.
func clearMessage(guildID, ownerID int64, m liveMessage, ping waitingPing) error {
	now, err := common.BotSession.ChannelMessage(m.channelID, m.id)
	if err == nil && now.Pinned {
		return nil
	}
	if err == nil {
		if ping.id == m.id {
			if err = shrink(m.channelID, m.id, ownerID, now.Content); err == nil {
				err = savePing(guildID, ownerID, waitingPing{m.channelID, m.id, true})
			}
		} else {
			err = deleteMessage(m.channelID, m.id)
		}
	}
	if err == nil || goneForGood(err) {
		forgetLive(guildID, ownerID, m)
		return nil
	}
	return err
}

func deleteMessage(channelID, id int64) error {
	eventlog.Skip(id)
	return common.BotSession.ChannelMessageDelete(channelID, id)
}

// pingText is what stays of a ping.
func pingText(ownerID int64, name string, hatched bool) string {
	if hatched {
		return mention(ownerID) + ", **" + name + "** hatched! 🎉"
	}
	return mention(ownerID) + ", **" + name + "** grew up! 🎉"
}

// shrink leaves only the text of a ping, without picture and buttons.
func shrink(channelID, id, ownerID int64, text string) error {
	if strings.TrimSpace(text) == mention(ownerID) { // from before the ping had a text
		text += ", your pet grew up! 🎉"
	}
	body, err := json.Marshal(map[string]any{
		"content": text, "embeds": []any{}, "components": []any{}, "attachments": []any{},
		"allowed_mentions": map[string]any{"users": []string{discordgo.StrID(ownerID)}},
	})
	if err != nil {
		return err
	}
	s := common.BotSession
	bucket := s.Ratelimiter.GetBucket(discordgo.EndpointChannelMessage(channelID, 0))
	_, err = s.RequestWithBucket("PATCH", discordgo.EndpointChannelMessage(channelID, id), "application/json", body, nil, bucket)
	return err
}

// postPing sends a ping. It replaces the one that still waited.
func postPing(guildID, ownerID, channelID int64, m *discordgo.MessageSend) error {
	defer lockLive(guildID, ownerID)()
	sent, err := common.BotSession.ChannelMessageSendComplex(channelID, m)
	if err != nil {
		return err
	}
	old, err := loadPing(guildID, ownerID)
	if err == nil {
		err = savePing(guildID, ownerID, waitingPing{channelID, sent.ID, false})
	}
	if err == nil && old.id != 0 {
		err = clearMessage(guildID, ownerID, liveMessage{channelID: old.channelID, id: old.id}, waitingPing{})
	}
	if err != nil { // the ping is there, so that's no reason to send it again
		logger.WithError(err).WithField("guild", guildID).Warn("pets: couldn't tidy up after a ping")
	}
	return nil
}

// seen is for when the owner used the pet: nothing has to wait anymore. A ping that is still whole
// is a message like every other one from now on, and goes away with the next one.
func seen(guildID, ownerID int64) {
	defer lockLive(guildID, ownerID)()
	ping, err := loadPing(guildID, ownerID)
	if err == nil && ping.short {
		err = clearMessage(guildID, ownerID, liveMessage{channelID: ping.channelID, id: ping.id}, waitingPing{})
	}
	if err == nil && ping.id != 0 {
		err = common.RedisPool.Do(radix.Cmd(nil, "DEL", pingKey(guildID, ownerID)))
	}
	if err != nil {
		logger.WithError(err).WithField("guild", guildID).Warn("pets: couldn't remove a ping")
	}
}

// Once, after this came: the messages from before.

var petsSince = time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC) // there were no pets before

// oldCard is a message about a pet, as it stands in the channel.
type oldCard struct {
	liveMessage
	name string // of the pet, or the title of a game
	ping bool
}

func parseCard(m *discordgo.Message) (c oldCard, ownerID int64, ok bool) {
	if m.Author == nil || m.Author.ID != common.BotUser.ID || m.Pinned {
		return c, 0, false
	}
	s, ownerID := shape(m.Components)
	if s == "" {
		return c, 0, false
	}
	c = oldCard{liveMessage: liveMessage{m.ChannelID, m.ID, time.Now(), s}, ping: strings.HasPrefix(m.Content, mention(ownerID))}
	if len(m.Embeds) > 0 {
		_, c.name, _ = strings.Cut(m.Embeds[0].Title, "\u2002")
	}
	return c, ownerID, true
}

// sortOut says what happens to the old messages of one owner, the newest one is the first. The newest
// stays in any case, and the newest of every pet in the stable. live is the one of the pet at home,
// -1 if there is none. shrunk is the last ping if it isn't one of those, or -1.
func sortOut(cards []oldCard, stable []string) (keep map[int]bool, live, shrunk int) {
	keep, live, shrunk = map[int]bool{}, -1, -1
	resting := map[string]bool{}
	for _, name := range stable {
		resting[strings.ToLower(name)] = true
	}
	had := map[string]bool{}
	for i, c := range cards {
		name := strings.ToLower(c.name)
		switch {
		case resting[name]:
			keep[i] = !had[name]
			had[name] = true
		case live < 0:
			keep[i], live = true, i
		}
	}
	for i, c := range cards {
		if c.ping {
			if !keep[i] {
				shrunk = i
			}
			break
		}
	}
	return keep, live, shrunk
}

func tidiedKey(guildID int64) string { return "pets_tidied:" + discordgo.StrID(guildID) }

func tidyOld() {
	defer func() {
		sorted.Store(true)
		if r := recover(); r != nil {
			logger.Errorf("pets: panic while tidying up: %v", r)
		}
	}()
	rows, err := common.PQ.Query("SELECT guild_id FROM pets_configs WHERE personal")
	if err != nil {
		logger.WithError(err).Error("pets: failed loading servers")
		return
	}
	var guilds []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			guilds = append(guilds, id)
		}
	}
	rows.Close()
	for _, id := range guilds {
		var done int
		err := common.RedisPool.Do(radix.Cmd(&done, "EXISTS", tidiedKey(id)))
		if err != nil || done > 0 || !waitForGuild(id) {
			continue
		}
		for try := range 3 {
			if try > 0 {
				time.Sleep(5 * time.Minute)
			}
			if err = tidyGuild(id); err == nil {
				break
			}
		}
		if err != nil {
			logger.WithError(err).WithField("guild", id).Error("pets: couldn't remove all old messages, trying again after the next restart")
			continue
		}
		common.RedisPool.Do(radix.Cmd(nil, "SET", tidiedKey(id), "1"))
	}
}

// waitForGuild: right after the start the servers aren't there yet.
func waitForGuild(guildID int64) bool {
	for range 60 {
		if bot.State.GetGuild(guildID) != nil {
			return true
		}
		time.Sleep(5 * time.Second)
	}
	return false
}

func tidyGuild(guildID int64) error {
	conf, err := GetConfig(guildID)
	if err != nil {
		return err
	}
	channels := map[int64]bool{}
	if conf.Channel != 0 {
		channels[conf.Channel] = true
	}
	scan := radix.NewScanner(common.RedisPool, radix.ScanOpts{Command: "SCAN", Pattern: fmt.Sprintf("pets_live:%d:*", guildID)})
	var key string
	for scan.Next(&key) {
		ownerID, err := strconv.ParseInt(key[strings.LastIndex(key, ":")+1:], 10, 64)
		if err != nil {
			continue
		}
		all, err := loadLive(guildID, ownerID)
		if err != nil {
			scan.Close()
			return err
		}
		for _, m := range all {
			channels[m.channelID] = true
		}
	}
	if err := scan.Close(); err != nil {
		return err
	}

	// first look at everything, so the newest message is known before one is deleted
	owners := map[int64][]oldCard{}
	for channelID := range channels {
		before := int64(0)
		for {
			page, err := common.BotSession.ChannelMessages(channelID, 100, before, 0, 0)
			if goneForGood(err) || common.IsDiscordErr(err, discordgo.ErrCodeMissingPermissions) {
				break
			}
			if err != nil {
				return err
			}
			for _, m := range page {
				if c, ownerID, ok := parseCard(m); ok {
					owners[ownerID] = append(owners[ownerID], c)
				}
			}
			if len(page) < 100 || bot.SnowflakeToTime(page[len(page)-1].ID).Before(petsSince) {
				break
			}
			before = page[len(page)-1].ID
		}
	}

	var errs error
	deleted := 0
	for ownerID, cards := range owners {
		n, err := tidyOwner(guildID, ownerID, cards)
		deleted += n
		errs = errors.Join(errs, err)
	}
	logger.WithField("guild", guildID).Infof("pets: removed %d old messages of %d owners in %d channels", deleted, len(owners), len(channels))
	return errs
}

func tidyOwner(guildID, ownerID int64, cards []oldCard) (deleted int, err error) {
	defer lockLive(guildID, ownerID)()
	all, err := loadLive(guildID, ownerID)
	if err != nil {
		return 0, err
	}
	cards = withNewer(cards, all)
	resting, _, err := resting(common.PQ, guildID, ownerID)
	if err != nil {
		return 0, err
	}
	var stable []string
	for _, p := range resting {
		stable = append(stable, p.Name)
	}
	ping, err := loadPing(guildID, ownerID)
	if err != nil {
		return 0, err
	}
	keep, live, shrunk := sortOut(cards, stable)
	if ping.id != 0 {
		shrunk = -1 // there is a newer one already
	}

	var errs error
	for i, c := range cards {
		if keep[i] || i == shrunk {
			if i != live { // or it would be changed into the pet at home
				forgetLive(guildID, ownerID, c.liveMessage)
			}
			continue
		}
		if c.id == ping.id {
			err = clearMessage(guildID, ownerID, c.liveMessage, ping)
		} else if err = deleteMessage(c.channelID, c.id); err == nil || goneForGood(err) {
			forgetLive(guildID, ownerID, c.liveMessage)
			deleted, err = deleted+1, nil
		}
		errs = errors.Join(errs, err)
	}
	if shrunk >= 0 { // last, a second try wouldn't find it anymore
		c := cards[shrunk]
		if err = shrink(c.channelID, c.id, ownerID, mention(ownerID)); err == nil {
			err = savePing(guildID, ownerID, waitingPing{c.channelID, c.id, true})
		}
		errs = errors.Join(errs, err)
	}
	if live >= 0 {
		c := cards[live]
		if c.ping && ping.id == 0 {
			errs = errors.Join(errs, savePing(guildID, ownerID, waitingPing{c.channelID, c.id, false}))
		}
		errs = errors.Join(errs, remember(guildID, ownerID, c.liveMessage))
	}
	return deleted, errs
}

// withNewer sorts the cards, and adds a message that was posted while the bot looked at the old ones.
func withNewer(cards []oldCard, all []liveMessage) []oldCard {
	slices.SortFunc(cards, func(a, b oldCard) int { return cmp.Compare(b.id, a.id) })
	if len(all) > 0 && (len(cards) == 0 || all[0].id > cards[0].id) {
		cards = append([]oldCard{{liveMessage: all[0]}}, cards...)
	}
	return cards
}
