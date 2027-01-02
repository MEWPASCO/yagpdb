package pets

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/bot/eventsystem"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/common/scheduledevents2"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/karlseguin/ccache"
)

var _ bot.LateBotInitHandler = (*Plugin)(nil)
var _ bot.BotInitHandler = (*Plugin)(nil)

func (p *Plugin) BotInit() {
	eventsystem.AddHandlerAsyncLastLegacy(p, handleMessage, eventsystem.EventMessageCreate)
	eventsystem.AddHandlerAsyncLastLegacy(p, handleButton, eventsystem.EventInteractionCreate)
	eventsystem.AddHandlerAsyncLastLegacy(p, handleLive, eventsystem.EventMessageCreate, eventsystem.EventMessageUpdate)
}

func (p *Plugin) LateBotInit() {
	go runLoop()
	go tidyOld()
}

// Chatting feeds the server pet

var configCache = ccache.New(ccache.Configure().MaxSize(1000))

// cachedConfig is up to a minute old, enough for something that runs with every message.
func cachedConfig(guildID int64) (*Config, error) {
	item, err := configCache.Fetch(discordgo.StrID(guildID), time.Minute, func() (any, error) { return GetConfig(guildID) })
	if err != nil {
		return nil, err
	}
	return item.Value().(*Config), nil
}

const messageCooldown = 60 // seconds, per member

func handleMessage(evt *eventsystem.EventData) {
	m := evt.MessageCreate()
	if m.GuildID == 0 || !bot.IsUserMessage(m.Message) || m.Author.Bot {
		return
	}
	conf, err := cachedConfig(m.GuildID)
	if err != nil {
		logger.WithError(err).WithField("guild", m.GuildID).Error("pets: failed loading settings")
		return
	}
	if !conf.Enabled && !conf.Personal {
		return
	}

	who := fmt.Sprintf("%d:%d", m.GuildID, m.Author.ID)
	if ok, err := common.TryLockRedisKey("pets_chat:"+who, messageCooldown); err != nil || !ok {
		return
	}
	now := time.Now()
	if conf.Personal {
		err := wasActive(m.GuildID, m.Author.ID, now.In(conf.location()))
		if err == nil {
			err = maybeSurprise(m.GuildID, conf)
		}
		if err != nil {
			logger.WithError(err).WithField("guild", m.GuildID).Error("pets: failed counting activity")
		}
	}
	if !conf.Enabled {
		return
	}
	first, err := common.TryLockRedisKey("pets_day:"+who+":"+now.In(conf.location()).Format(time.DateOnly), 24*60*60)
	if err == nil {
		_, err = withPet(m.GuildID, 0, conf, now, func(_ *sql.Tx, p *Pet) error {
			p.chat(conf, first)
			return nil
		})
	}
	if err != nil {
		logger.WithError(err).WithField("guild", m.GuildID).Error("pets: failed feeding the server pet")
	}
}

// Once a minute the server pet gets older, hungrier, and tells about it. The ones of members are in live.go

func runLoop() {
	for {
		runOnce()
		time.Sleep(time.Minute)
	}
}

func runOnce() {
	defer func() {
		if r := recover(); r != nil {
			logger.Errorf("pets: panic: %v", r)
		}
	}()

	rows, err := common.PQ.Query("SELECT guild_id FROM pets_configs WHERE enabled OR personal")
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
		if bot.State.GetGuild(id) == nil {
			continue
		}
		if err := lookAfter(id, time.Now()); err != nil {
			logger.WithError(err).WithField("guild", id).Error("pets: failed looking after the server pet")
		}
		if err := lookAfterMembers(id, time.Now()); err != nil {
			logger.WithError(err).WithField("guild", id).Error("pets: failed looking after the pets")
		}
	}
}

const hungryPause = 20 * time.Hour

// notice returns what the server should hear, "" for nothing. It counts as told afterwards.
func (p *Pet) notice(conf *Config, now time.Time) string {
	if text := p.noticeGrowth(); text != "" {
		return text
	}
	hour := now.In(conf.location()).Hour()
	if conf.TellHungry && p.Stage() != Egg && p.Food < low && hour >= 10 && hour < 22 && now.Sub(p.HungryToldAt) > hungryPause {
		p.HungryToldAt = now
		return fmt.Sprintf("🍖 **%s** is hungry! Chat a bit or press **Feed**, every message helps.", p.Name)
	}
	return ""
}

func lookAfter(guildID int64, now time.Time) error {
	conf, err := GetConfig(guildID)
	if err != nil || !conf.Enabled {
		return err
	}
	text := ""
	var before Pet
	p, err := withPet(guildID, 0, conf, now, func(_ *sql.Tx, p *Pet) error {
		before = *p
		text = p.notice(conf, now)
		return nil
	})
	if err != nil || text == "" || conf.Channel == 0 {
		return err
	}

	c, err := show(guildID, p, conf, now, text)
	if err != nil {
		return err
	}
	_, err = common.BotSession.ChannelMessageSendComplex(conf.Channel, c.message())
	if err != nil && scheduledevents2.CheckDiscordErrRetry(err) {
		// Discord had a problem, tell it again in a minute
		_, undo := common.PQ.Exec("UPDATE pets SET announced = $2, hungry_told_at = $3 WHERE guild_id = $1 AND owner_id = 0", guildID, int(before.Announced), before.HungryToldAt)
		return errors.Join(err, undo)
	}
	if err != nil {
		logger.WithError(err).WithField("guild", guildID).Warn("pets: couldn't post about the server pet")
	}
	return nil
}

func (c *card) message() *discordgo.MessageSend {
	m := &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{c.Embed}, Components: c.Buttons}
	if c.Picture != nil {
		m.Files = []*discordgo.File{{Name: c.fileName(), ContentType: c.contentType(), Reader: bytes.NewReader(c.Picture)}}
	}
	return m
}

func (c *card) contentType() string {
	if strings.HasSuffix(c.file, ".gif") {
		return "image/gif"
	}
	return "image/png"
}

// Buttons

var moreButtons = map[string]bool{"walk": true, "shop": true, "buy": true, "fish": true, "dig": true, "train": true, "quests": true, "goals": true, "title": true, "race": true, "catch": true, "egg": true, "birth": true, "wild": true, "guide": true, "read": true, "page": true, "pages": true, "adopt": true}

// parseButton knows the keys of the actions, moreButtons and the nine spots dig0 to dig8.
func parseButton(id string) (key string, ownerID int64, ok bool) {
	rest, ok := strings.CutPrefix(id, buttonPrefix)
	if !ok {
		return "", 0, false
	}
	key, owner, _ := strings.Cut(rest, ":")
	ownerID, err := strconv.ParseInt(owner, 10, 64)
	known := actionByKey(key) != nil || moreButtons[key] || digSpot(key) >= 0
	return key, ownerID, err == nil && known
}

func digSpot(key string) int {
	if n, ok := strings.CutPrefix(key, "dig"); ok && len(n) == 1 && n[0] >= '0' && n[0] <= '8' {
		return int(n[0] - '0')
	}
	return -1
}

func handleButton(evt *eventsystem.EventData) {
	ic := evt.InteractionCreate()
	if ic.GuildID == 0 || ic.Member == nil || ic.Member.User == nil {
		return
	}
	id, asked := "", false
	switch ic.Type {
	case discordgo.InteractionMessageComponent:
		id = ic.MessageComponentData().CustomID
	case discordgo.InteractionModalSubmit:
		id, asked = ic.ModalSubmitData().CustomID, true
	}
	key, ownerID, ok := parseButton(id)
	if !ok || asked && key != "adopt" {
		return
	}

	if ic.Message != nil {
		if _, owner := shape(ic.Message.Components); owner == ic.Member.User.ID {
			go seen(ic.GuildID, owner)
		}
	}

	log := logger.WithField("guild", ic.GuildID)
	whisper := func(c *card) { // only the one who clicked sees it
		err := common.BotSession.CreateInteractionResponse(ic.ID, ic.Token, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{c.Embed}, Components: c.Buttons, Flags: discordgo.MessageFlagsEphemeral},
		})
		if err != nil {
			log.WithError(err).Warn("pets: couldn't answer a click")
		}
	}
	tell := func(text string) { whisper(&card{Embed: &discordgo.MessageEmbed{Description: text}}) }

	now, userID := time.Now(), ic.Member.User.ID
	var c *card
	var err error
	if n := digSpot(key); n >= 0 {
		key = "spot"
		if ownerID != userID {
			tell("That's the hole of somebody else. Dig your own with `mypet dig`!")
			return
		}
		c, err = dig(ic.GuildID, userID, n, now)
	}
	switch key {
	case "spot":
	case "adopt": // first the window with the name, then the egg
		if asked {
			name, _ := ic.ModalSubmitData().TextInputValue(nameInput)
			c, err = adoptNamed(ic.GuildID, userID, name, now)
		} else if err = mayAdopt(ic.GuildID, userID, now); err == nil {
			if err := common.BotSession.CreateInteractionResponse(ic.ID, ic.Token, nameWindow()); err != nil {
				log.WithError(err).Warn("pets: couldn't ask for a name")
			}
			return
		}
	case "fish", "train":
		if ownerID != userID {
			err = refusal("Only " + mention(ownerID) + " can do that with this pet.")
		} else if key == "fish" {
			c, err = goFishing(ic.GuildID, userID, now)
		} else {
			c, err = train(ic.GuildID, userID, now)
		}
	case "race":
		c, err = joinRace(ic.GuildID, ownerID, userID, now) // the id is the channel here
	case "catch":
		c, err = catch(ic.GuildID, ownerID, userID, now)
	case "egg":
		c, err = layEggs(ic.GuildID, ownerID, userID, now)
	case "wild":
		c, err = takeWild(ic.GuildID, ownerID, userID, now)
	case "guide", "read", "page", "pages": // the first two are in the channel, for everybody
		c, err = openGuide(ic.GuildID, ownerID, ic.MessageComponentData().Values)
		if err == nil && (key == "guide" || key == "read") {
			whisper(c)
			return
		}
	case "birth":
		c, err = birthColor(ic.GuildID, ownerID, userID, now)
	case "title":
		if values := ic.MessageComponentData().Values; ownerID != userID {
			err = refusal("Those are the goals of somebody else. See yours with `mypet goals`.")
		} else if len(values) > 0 {
			c, err = pickTitle(ic.GuildID, userID, values[0])
		} else {
			return
		}
	case "dig", "goals", "quests": // everybody sees their own
		switch key {
		case "dig":
			c, err = startDigging(ic.GuildID, userID, now)
		case "goals":
			c, err = openGoals(ic.GuildID, userID, "")
		default:
			c, err = questCard(ic.GuildID, userID, now)
		}
		if err == nil {
			whisper(c)
			return
		}
	case "walk":
		c, err = startWalk(ic.GuildID, ownerID, userID, now)
	case "shop": // everybody sees their own
		if c, err = openShop(ic.GuildID, userID, now, ""); err == nil {
			whisper(c)
			return
		}
	case "buy":
		if values := ic.MessageComponentData().Values; ownerID != userID {
			err = refusal("That's the shop of somebody else. Open yours with `mypet shop`.")
		} else if len(values) > 0 {
			var news string
			if news, err = buy(ic.GuildID, userID, values[0], now); err == nil {
				c, err = openShop(ic.GuildID, userID, now, news)
			}
		} else {
			return
		}
	default:
		c, err = clicked(ic.GuildID, ownerID, userID, actionByKey(key), now)
	}
	if text, ok := asRefusal(err); ok {
		tell(text)
		if !asked {
			if err := freshen(ic.GuildID, ownerID, ic.Message, now); err != nil {
				log.WithError(err).Warn("pets: couldn't refresh a clicked message")
			}
		}
		return
	}
	if err != nil {
		log.WithError(err).Error("pets: a click failed")
		tell("Something went wrong, try again in a moment.")
		return
	}

	answer := discordgo.InteractionResponseDeferredMessageUpdate
	if asked { // a message of its own, the button for eggs stays for the others
		answer = discordgo.InteractionResponseDeferredChannelMessageWithSource
	}
	err = common.BotSession.CreateInteractionResponse(ic.ID, ic.Token, &discordgo.InteractionResponse{Type: answer})
	if err == nil {
		err = c.replace(ic.ApplicationID, ic.Token)
	}
	if err != nil {
		log.WithError(err).Warn("pets: couldn't update a pet message")
	}
}

// clicked looks after a pet and returns the new message. Also used by the commands.
func clicked(guildID, ownerID, userID int64, a *action, now time.Time) (*card, error) {
	conf, err := GetConfig(guildID)
	if err != nil {
		return nil, err
	}
	if ownerID == 0 && !conf.Enabled && conf.Personal {
		return nil, noServerPet
	}
	if !conf.on(ownerID) {
		return nil, refusal("Pets are turned off here.")
	}
	p, news, err := care(guildID, ownerID, userID, a, conf, now)
	if errors.Is(err, errNoPet) {
		return nil, noPet(ownerID, userID)
	}
	if err != nil {
		return nil, err
	}
	return showOwn(guildID, userID, p, conf, now, news)
}

// showOwn also tells the owner about growing up. If somebody else looks, the news and the ping
// still wait for the owner. For the server pet that's a post of its own.
func showOwn(guildID, viewerID int64, p *Pet, conf *Config, now time.Time, news string) (*card, error) {
	if p.OwnerID != 0 && p.OwnerID == viewerID {
		news = strings.TrimSpace(takeNews(guildID, p.OwnerID) + "\n\n" + news)
		grew, err := growthNews(guildID, p)
		if err != nil {
			return nil, err
		}
		news = strings.TrimSpace(news + "\n\n" + grew)
	}
	return show(guildID, p, conf, now, news)
}

// growthNews tells once about a new stage of the pet of a member, "" if there is none.
func growthNews(guildID int64, p *Pet) (string, error) {
	grew := p.noticeGrowth()
	if grew == "" {
		return "", nil
	}
	if err := setMax(common.PQ, guildID, p.OwnerID, statKey+"stage", int(p.Announced)); err != nil {
		return "", err
	}
	more, err := checkGoals(guildID, p.OwnerID)
	if err != nil {
		return "", err
	}
	_, err = common.PQ.Exec("UPDATE pets SET announced = $3 WHERE guild_id = $1 AND owner_id = $2", guildID, p.OwnerID, int(p.Announced))
	return join(grew, more), err
}

func noPet(ownerID, userID int64) refusal {
	if ownerID == userID {
		return "You don't have a pet at home. Get one with `mypet adopt`, or see who is in your `mypet stable`!"
	}
	return refusal(mention(ownerID) + " doesn't have a pet.")
}

// replace puts the card into the message that was clicked. Our Discord library can't change
// the files of a message, and the old picture has to go.
func (c *card) replace(appID int64, token string) error {
	contentType, body, err := c.form()
	if err != nil {
		return err
	}
	s := common.BotSession
	bucket := s.Ratelimiter.GetBucket(discordgo.EndpointInteractionOriginalMessage(0, ""))
	_, err = s.RequestWithBucket("PATCH", discordgo.EndpointInteractionOriginalMessage(appID, token), contentType, body, nil, bucket)
	return err
}

// edit is like replace, for a message of the bot that nobody clicked.
func (c *card) edit(channelID, messageID int64) error {
	contentType, body, err := c.form()
	if err != nil {
		return err
	}
	s := common.BotSession
	bucket := s.Ratelimiter.GetBucket(discordgo.EndpointChannelMessage(channelID, 0))
	_, err = s.RequestWithBucket("PATCH", discordgo.EndpointChannelMessage(channelID, messageID), contentType, body, nil, bucket)
	return err
}

func (c *card) form() (contentType string, body []byte, err error) {
	type attachment struct {
		ID       int    `json:"id"`
		Filename string `json:"filename"`
	}
	files := []attachment{}
	if c.Picture != nil {
		files = append(files, attachment{0, c.fileName()})
	}
	payload, err := json.Marshal(map[string]any{
		"embeds":           []*discordgo.MessageEmbed{c.Embed},
		"components":       c.Buttons,
		"attachments":      files,
		"allowed_mentions": map[string]any{"parse": []string{}},
	})
	if err != nil {
		return "", nil, err
	}
	if c.Picture == nil {
		return "application/json", payload, nil
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part := func(disposition, contentType string, data []byte) {
		h := textproto.MIMEHeader{"Content-Disposition": {disposition}, "Content-Type": {contentType}}
		if p, e := w.CreatePart(h); e == nil {
			_, e = p.Write(data)
			err = errors.Join(err, e)
		} else {
			err = errors.Join(err, e)
		}
	}
	part(`form-data; name="payload_json"`, "application/json", payload)
	part(`form-data; name="files[0]"; filename="`+c.fileName()+`"`, c.contentType(), c.Picture)
	err = errors.Join(err, w.Close()) // writes the end, so it has to come before Bytes
	return w.FormDataContentType(), buf.Bytes(), err
}
