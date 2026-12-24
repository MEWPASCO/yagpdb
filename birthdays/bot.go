package birthdays

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/common/pubsub"
	"github.com/botlabs-gg/yagpdb/v2/common/scheduledevents2"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/vmihailenco/msgpack"
)

var _ bot.LateBotInitHandler = (*Plugin)(nil)
var _ bot.BotInitHandler = (*Plugin)(nil)

const (
	testEvent    = "birthdays_test"
	roleDuration = 24 * time.Hour
	xpKey        = "xp" // the entry our leveling custom commands use
)

type testData struct {
	Config *Config
	UserID int64
}

func (p *Plugin) BotInit() {
	pubsub.AddHandler(testEvent, func(evt *pubsub.Event) {
		data := evt.Data.(*testData)
		ms, err := bot.GetMember(evt.TargetGuildInt, data.UserID)
		if err != nil {
			logger.WithError(err).WithField("guild", evt.TargetGuildInt).Warn("birthdays: no member for the test post")
			return
		}
		now := time.Now().In(data.Config.location())
		msg := buildPost(data.Config, []guest{{User: &ms.User, Age: 25}}, now)
		msg.AllowedMentions = discordgo.AllowedMentions{}
		if _, err := common.BotSession.ChannelMessageSendComplex(data.Config.Channel, msg); err != nil {
			logger.WithError(err).WithField("guild", evt.TargetGuildInt).Warn("birthdays: failed sending the test post")
		}
	}, testData{})
}

func (p *Plugin) LateBotInit() { go runLoop() }

func runLoop() {
	for {
		runOnce()
		time.Sleep(time.Minute)
	}
}

func runOnce() {
	defer func() {
		if r := recover(); r != nil {
			logger.Errorf("birthdays: panic: %v", r)
		}
	}()

	rows, err := common.PQ.Query("SELECT guild_id FROM birthdays_configs WHERE enabled")
	if err != nil {
		logger.WithError(err).Error("birthdays: failed loading servers")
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
		if bot.State.GetGuild(id) == nil {
			continue // not ours, or Discord hasn't sent it yet
		}
		if err := celebrate(id, time.Now()); err != nil {
			logger.WithError(err).WithField("guild", id).Error("birthdays: failed celebrating")
		}
	}
}

type guest struct {
	User *discordgo.User
	Age  int // 0 = unknown or not shown
}

// celebrate does everything for the birthdays of today that weren't celebrated yet. It runs every
// minute, so after a downtime the party starts late instead of not at all.
func celebrate(guildID int64, at time.Time) error {
	conf, err := GetConfig(guildID)
	if err != nil {
		return err
	}
	now := at.In(conf.location())
	if !conf.Enabled || conf.Channel == 0 || now.Hour() < conf.Hour {
		return nil
	}
	list, err := claimToday(guildID, now)
	if err != nil || len(list) == 0 {
		return err
	}

	var guests []guest
	for _, b := range list {
		ms, err := bot.GetMember(guildID, b.UserID)
		if err != nil {
			if !common.IsDiscordErr(err, discordgo.ErrCodeUnknownMember, discordgo.ErrCodeUnknownUser) {
				logger.WithError(err).WithField("guild", guildID).Warn("birthdays: couldn't load a member, trying again")
				unclaim(guildID, b)
			}
			continue // left the server
		}
		g := guest{User: &ms.User}
		if _, age := b.next(now); conf.ShowAge {
			g.Age = age
		}
		guests = append(guests, g)
	}
	if len(guests) == 0 {
		return nil
	}

	if _, err := common.BotSession.ChannelMessageSendComplex(conf.Channel, buildPost(conf, guests, now)); err != nil {
		if scheduledevents2.CheckDiscordErrRetry(err) {
			for _, g := range guests {
				unclaim(guildID, Birthday{UserID: g.User.ID})
			}
			return err
		}
		// Discord said no, for example missing permissions. The role and the XP still work.
		logger.WithError(err).WithField("guild", guildID).Warn("birthdays: couldn't send the post")
	}

	for _, g := range guests {
		if conf.Role != 0 {
			giveRole(guildID, g.User.ID, conf.Role, at)
		}
		if conf.XP > 0 {
			if err := giveXP(guildID, g.User.ID, conf.XP); err != nil {
				logger.WithError(err).WithField("guild", guildID).Error("birthdays: failed giving XP")
			}
		}
	}
	return nil
}

func unclaim(guildID int64, b Birthday) {
	if _, err := common.PQ.Exec("UPDATE birthdays SET celebrated_on = NULL WHERE guild_id = $1 AND user_id = $2", guildID, b.UserID); err != nil {
		logger.WithError(err).WithField("guild", guildID).Error("birthdays: failed resetting a birthday")
	}
}

func giveRole(guildID, userID, roleID int64, at time.Time) {
	// first plan the removal: nobody should keep the role because something broke in between
	err := scheduledevents2.ScheduleRemoveRole(context.Background(), guildID, userID, roleID, at.Add(roleDuration))
	if err == nil {
		err = common.BotSession.GuildMemberRoleAdd(guildID, userID, roleID)
	}
	if err != nil {
		logger.WithError(err).WithField("guild", guildID).Warn("birthdays: couldn't give the role")
	}
}

// giveXP adds to the same database entry the leveling custom commands use. They hand out level
// roles themselves with the next message.
func giveXP(guildID, userID int64, amount int) error {
	var raw bytes.Buffer
	if err := msgpack.NewEncoder(&raw).Encode(float64(amount)); err != nil {
		return err
	}
	_, err := common.PQ.Exec(`INSERT INTO templates_user_database (created_at, updated_at, guild_id, user_id, key, value_raw, value_num)
		VALUES (now(), now(), $1, $2, $3, $4, $5)
		ON CONFLICT (guild_id, user_id, key) DO UPDATE SET value_num = templates_user_database.value_num + $5, updated_at = now()`,
		guildID, userID, xpKey, raw.Bytes(), float64(amount))
	return err
}

func displayName(u *discordgo.User) string {
	if u.Globalname != "" {
		return u.Globalname
	}
	return u.Username
}

func buildPost(conf *Config, guests []guest, now time.Time) *discordgo.MessageSend {
	mentions := make([]string, len(guests))
	ids := make([]int64, len(guests))
	for i, g := range guests {
		mentions[i], ids[i] = mention(g.User.ID), g.User.ID
	}
	everybody := joinAnd(mentions)

	title := "🎂\u2002Happy birthday, " + displayName(guests[0].User) + "!"
	if len(guests) > 1 {
		title = "🎂\u2002" + strconv.Itoa(len(guests)) + " birthdays today!"
	}

	rows := []string{strings.ReplaceAll(conf.Message, "{member}", everybody)}
	for _, g := range guests {
		switch {
		case g.Age <= 0:
		case len(guests) == 1:
			rows = append(rows, fmt.Sprintf("**Turns:** %d", g.Age))
		default:
			rows = append(rows, fmt.Sprintf("**%s turns:** %d", displayName(g.User), g.Age))
		}
	}
	if conf.XP > 0 {
		rows = append(rows, fmt.Sprintf("**Present:** %d XP", conf.XP))
	}

	embed := &discordgo.MessageEmbed{
		Title:       title,
		Description: strings.Join(rows, commands.RowGap),
	}
	if len(guests) == 1 {
		embed.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: guests[0].User.AvatarURL("256")}
	}
	if conf.Banner != "" {
		embed.Image = &discordgo.MessageEmbedImage{URL: conf.Banner}
	}

	msg := &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{embed}}
	if conf.Ping {
		msg.Content = everybody
		msg.AllowedMentions = discordgo.AllowedMentions{Users: ids}
	}
	return msg
}

func joinAnd(list []string) string {
	if len(list) < 2 {
		return strings.Join(list, "")
	}
	return strings.Join(list[:len(list)-1], ", ") + " and " + list[len(list)-1]
}
