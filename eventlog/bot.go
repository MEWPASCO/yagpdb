package eventlog

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/bot/eventsystem"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/common/pubsub"
	"github.com/botlabs-gg/yagpdb/v2/invitetracker"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/lib/dstate"
	"github.com/mediocregopher/radix/v3"
)

var _ bot.BotInitHandler = (*Plugin)(nil)

const pubsubConfigUpdated = "eventlog_config_updated"

func (p *Plugin) BotInit() {
	// "First" handlers run before the bot's state is updated, so the old version
	// (old message text, old voice channel, roles of a leaving member) is still there.
	// They must be quick: they only copy what they need and post from a goroutine.
	eventsystem.AddHandlerFirst(p, handleMessageUpdate, eventsystem.EventMessageUpdate)
	eventsystem.AddHandlerFirst(p, handleMessageDelete, eventsystem.EventMessageDelete, eventsystem.EventMessageDeleteBulk)
	eventsystem.AddHandlerFirst(p, handleVoiceState, eventsystem.EventVoiceStateUpdate)
	eventsystem.AddHandlerFirst(p, handleMemberRemove, eventsystem.EventGuildMemberRemove)

	eventsystem.AddHandlerAsyncLast(p, handleMemberAdd, eventsystem.EventGuildMemberAdd)
	eventsystem.AddHandlerAsyncLast(p, handleAuditLogEntry, eventsystem.EventGuildAuditLogEntryCreate)
	eventsystem.AddHandlerAsyncLast(p, handleMessageCreate, eventsystem.EventMessageCreate)

	pubsub.AddHandler(pubsubConfigUpdated, func(evt *pubsub.Event) {
		configCache.Delete(discordgo.StrID(evt.TargetGuildInt))
	}, nil)

	go cleanupArchive()
	go syncEmojis()
}

// guild looks the server up in the bot's state. evt.GS is not filled in for every event type
// (voice state updates for example), so we never rely on it.
func guild(guildID int64) *dstate.GuildSet {
	if guildID == 0 {
		return nil
	}
	return bot.State.GetGuild(guildID)
}

func parentOf(gs *dstate.GuildSet, channelID int64) int64 {
	if gs == nil {
		return 0
	}
	if cs := gs.GetChannelOrThread(channelID); cs != nil {
		return cs.ParentID
	}
	return 0
}

func cachedMessage(guildID, channelID, messageID int64) *dstate.MessageState {
	msgs := bot.State.GetMessages(guildID, channelID, &dstate.MessagesQuery{Before: messageID + 1, After: messageID - 1, Limit: 1, IncludeDeleted: true})
	if len(msgs) == 0 || msgs[0].ID != messageID {
		return nil
	}
	m := *msgs[0] // copy, the state keeps changing it
	return &m
}

const notCached = "*Not cached: older than 12 hours, or sent while the bot was offline.*"

// ---- messages ----

func handleMessageUpdate(evt *eventsystem.EventData) (retry bool, err error) {
	mu := evt.MessageUpdate()
	if mu.GuildID == 0 || mu.Author == nil {
		return false, nil
	}
	conf := cachedConfig(mu.GuildID)
	gs := guild(mu.GuildID)
	if conf == nil || conf.MessageChannel == 0 || (conf.IgnoreBots && mu.Author.Bot) || conf.ignoresChannel(mu.ChannelID, parentOf(gs, mu.ChannelID)) {
		return false, nil
	}
	old := cachedMessage(mu.GuildID, mu.ChannelID, mu.ID)
	if old != nil && old.Content == mu.Content {
		return false, nil // embed unfurl, pin etc., the text didn't change
	}
	if old == nil && mu.Content == "" {
		return false, nil
	}
	author := *mu.Author

	go func() {
		l := newLog("message_edit", "Message Edited", colorYellow).by(mu.GuildID, &author)
		l.field("Author", userRef(&author))
		l.field("Channel", channelRef(gs, mu.ChannelID))
		l.field("Sent", ts(bot.SnowflakeToTime(mu.ID))+sub("Message ID", mu.ID))
		if old != nil {
			l.quote("Before", old.Content)
		} else {
			l.field("Before", notCached)
		}
		l.quote("After", mu.Content)
		l.jump = jumpLink(mu.GuildID, mu.ChannelID, mu.ID)
		l.send(conf.MessageChannel)
	}()
	return false, nil
}

var skipped sync.Map

// Skip keeps a message that the bot is about to delete itself out of the log.
func Skip(messageID int64) {
	skipped.Store(messageID, true)
	time.AfterFunc(5*time.Minute, func() { skipped.Delete(messageID) })
}

func handleMessageDelete(evt *eventsystem.EventData) (retry bool, err error) {
	if evt.Type == eventsystem.EventMessageDeleteBulk {
		return handleBulkDelete(evt)
	}
	md := evt.MessageDelete()
	if _, ours := skipped.LoadAndDelete(md.ID); ours || md.GuildID == 0 {
		return false, nil
	}
	conf := cachedConfig(md.GuildID)
	gs := guild(md.GuildID)
	if conf == nil || conf.MessageChannel == 0 || conf.ignoresChannel(md.ChannelID, parentOf(gs, md.ChannelID)) {
		return false, nil
	}
	m := cachedMessage(md.GuildID, md.ChannelID, md.ID)
	if m != nil && conf.IgnoreBots && m.Author.Bot {
		return false, nil
	}

	go func() {
		l := newLog("message_delete", "Message Deleted", colorRed)
		l.guildID = md.GuildID
		sent := sub("Message ID", md.ID)
		if m == nil {
			l.field("Channel", channelRef(gs, md.ChannelID))
			l.field("Sent", ts(bot.SnowflakeToTime(md.ID))+sent)
			l.field("Content", notCached)
		} else {
			author := m.Author
			l.by(md.GuildID, &author)
			l.field("Author", userRef(&author))
			l.field("Channel", channelRef(gs, md.ChannelID))
			l.field("Sent", ts(m.ParsedCreatedAt)+sent)
			l.quote("Content", m.Content)
			if len(m.Attachments) > 0 {
				var names []string
				for _, a := range m.Attachments {
					names = append(names, "`"+a.Filename+"`")
				}
				l.field("Attachments", strings.Join(names, ", "))
			}
			if link := archivedImages(md.ID); link != "" {
				l.field("Saved copy", "[open saved images]("+link+")")
			}
		}
		l.send(conf.MessageChannel)
	}()
	return false, nil
}

func handleBulkDelete(evt *eventsystem.EventData) (retry bool, err error) {
	bd := evt.MessageDeleteBulk()
	conf := cachedConfig(bd.GuildID)
	gs := guild(bd.GuildID)
	if conf == nil || conf.MessageChannel == 0 || conf.ignoresChannel(bd.ChannelID, parentOf(gs, bd.ChannelID)) {
		return false, nil
	}
	var cached []*dstate.MessageState
	for _, id := range bd.Messages {
		if m := cachedMessage(bd.GuildID, bd.ChannelID, id); m != nil {
			cached = append(cached, m)
		}
	}

	go func() {
		var buf bytes.Buffer
		for i := len(cached) - 1; i >= 0; i-- { // oldest first
			m := cached[i]
			fmt.Fprintf(&buf, "[%s] %s (%d): %s\n", m.ParsedCreatedAt.UTC().Format("2006-01-02 15:04:05"), m.Author.String(), m.Author.ID, m.Content)
			for _, a := range m.Attachments {
				fmt.Fprintf(&buf, "    attachment: %s\n", a.Filename)
			}
		}
		l := newLog("message_bulk", "Messages Bulk Deleted", colorRed)
		l.guildID = bd.GuildID
		l.field("Channel", channelRef(gs, bd.ChannelID))
		l.field("Messages", fmt.Sprintf("%d (%d cached, see the file)", len(bd.Messages), len(cached)))
		if buf.Len() > 0 {
			l.files = append(l.files, &discordgo.File{Name: fmt.Sprintf("deleted-%d.txt", bd.ChannelID), ContentType: "text/plain", Reader: &buf})
		}
		l.send(conf.MessageChannel)
	}()
	return false, nil
}

// ---- image archive ----

var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true}

const maxArchiveBytes = 24 << 20 // stay under Discord's 25 MB upload limit

var httpClient = &http.Client{Timeout: 30 * time.Second}

func archiveKey(messageID int64) string { return "eventlog_img:" + discordgo.StrID(messageID) }

func archivedImages(messageID int64) string {
	var link string
	_ = common.RedisPool.Do(radix.Cmd(&link, "GET", archiveKey(messageID)))
	return link
}

func handleMessageCreate(evt *eventsystem.EventData) (retry bool, err error) {
	mc := evt.MessageCreate()
	if mc.GuildID == 0 || len(mc.Attachments) == 0 || mc.Author == nil {
		return false, nil
	}
	conf := cachedConfig(mc.GuildID)
	if conf == nil || conf.ImageArchiveChannel == 0 || (conf.IgnoreBots && mc.Author.Bot) || conf.ignoresChannel(mc.ChannelID, parentOf(guild(mc.GuildID), mc.ChannelID)) {
		return false, nil
	}

	var files []*discordgo.File
	total := 0
	for _, a := range mc.Attachments {
		if !imageExts[strings.ToLower(path.Ext(a.Filename))] || a.Size <= 0 || total+a.Size > maxArchiveBytes {
			continue
		}
		data, err := download(a.URL)
		if err != nil {
			logger.WithError(err).Warn("eventlog: failed downloading image for the archive")
			continue
		}
		total += len(data)
		files = append(files, &discordgo.File{Name: a.Filename, Reader: bytes.NewReader(data)})
	}
	if len(files) == 0 {
		return false, nil
	}

	msg, err := common.BotSession.ChannelMessageSendComplex(conf.ImageArchiveChannel, &discordgo.MessageSend{
		Content:         fmt.Sprintf("<@%d> in <#%d> · message `%d` · [original](%s)", mc.Author.ID, mc.ChannelID, mc.ID, jumpLink(mc.GuildID, mc.ChannelID, mc.ID)),
		Files:           files,
		AllowedMentions: discordgo.AllowedMentions{Parse: []discordgo.AllowedMentionType{}},
	})
	if err != nil {
		logger.WithError(err).WithField("channel", conf.ImageArchiveChannel).Warn("eventlog: failed posting to image archive")
		return false, nil
	}
	ttl := conf.ImageArchiveDays * 24 * 3600
	_ = common.RedisPool.Do(radix.FlatCmd(nil, "SET", archiveKey(mc.ID), jumpLink(mc.GuildID, conf.ImageArchiveChannel, msg.ID), "EX", ttl))
	// the archive copy itself is deleted when it expires, see cleanupArchive
	_ = common.RedisPool.Do(radix.FlatCmd(nil, "ZADD", "eventlog_img_cleanup", time.Now().Add(time.Duration(ttl)*time.Second).Unix(),
		fmt.Sprintf("%d:%d", conf.ImageArchiveChannel, msg.ID)))
	return false, nil
}

// cleanupArchive deletes archived image copies once they are older than the configured days.
func cleanupArchive() {
	for {
		time.Sleep(10 * time.Minute)
		var due []string
		err := common.RedisPool.Do(radix.FlatCmd(&due, "ZRANGEBYSCORE", "eventlog_img_cleanup", "-inf", time.Now().Unix(), "LIMIT", 0, 50))
		if err != nil {
			logger.WithError(err).Warn("eventlog: archive cleanup query failed")
			continue
		}
		for _, item := range due {
			var channelID, messageID int64
			if _, err := fmt.Sscanf(item, "%d:%d", &channelID, &messageID); err == nil {
				_ = common.BotSession.ChannelMessageDelete(channelID, messageID)
			}
			_ = common.RedisPool.Do(radix.Cmd(nil, "ZREM", "eventlog_img_cleanup", item))
		}
	}
}

func download(url string) ([]byte, error) {
	resp, err := httpClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxArchiveBytes))
}

// ---- members ----

func handleMemberAdd(evt *eventsystem.EventData) (retry bool, err error) {
	ma := evt.GuildMemberAdd()
	conf := cachedConfig(ma.GuildID)
	if conf == nil || conf.MemberChannel == 0 {
		return false, nil
	}
	u := ma.User
	l := newLog("member_join", "Member Joined", colorGreen).by(ma.GuildID, u)
	l.field("Member", userRef(u))
	created := bot.SnowflakeToTime(u.ID)
	age := ts(created)
	if time.Since(created) < 7*24*time.Hour {
		age += " ⚠️ new account"
	}
	l.field("Account created", age)
	if info := invitetracker.LookupJoin(ma.GuildID, u.ID, 5*time.Second); info != nil {
		l.field("Invite", info.Describe())
		if info.Type == invitetracker.JoinInvite && info.InviterID != 0 {
			l.field("Invited by", userIDRef(ma.GuildID, info.InviterID))
		}
	}
	if gs := guild(ma.GuildID); gs != nil {
		l.field("Members", fmt.Sprintf("%d", gs.MemberCount))
	}
	l.send(conf.MemberChannel)
	return false, nil
}

func handleMemberRemove(evt *eventsystem.EventData) (retry bool, err error) {
	mr := evt.GuildMemberRemove()
	conf := cachedConfig(mr.GuildID)
	if conf == nil || conf.MemberChannel == 0 {
		return false, nil
	}
	var roles []int64
	var joinedAt time.Time
	if ms := bot.State.GetMember(mr.GuildID, mr.User.ID); ms != nil && ms.Member != nil {
		roles = append(roles, ms.Member.Roles...)
		joinedAt, _ = ms.Member.JoinedAt.Parse()
	}
	u := *mr.User
	leftName := memberName(mr.GuildID, &u) // now, before the member is gone from the state
	var memberCount int64
	if gs := guild(mr.GuildID); gs != nil {
		memberCount = gs.MemberCount - 1
	}

	go func() {
		l := newLog("member_leave", "Member Left", colorRed).byNamed(mr.GuildID, &u, leftName)
		l.field("Member", userRef(&u))
		if !joinedAt.IsZero() {
			l.field("Joined", ts(joinedAt))
		}
		l.field("Account created", ts(bot.SnowflakeToTime(u.ID)))
		if len(roles) > 0 {
			var parts []string
			for _, r := range roles {
				parts = append(parts, fmt.Sprintf("<@&%d>", r))
			}
			l.field("Roles", strings.Join(parts, " "))
		}
		if memberCount > 0 {
			l.field("Members", fmt.Sprintf("%d", memberCount))
		}
		l.send(conf.MemberChannel)
	}()
	return false, nil
}

// ---- voice ----

func handleVoiceState(evt *eventsystem.EventData) (retry bool, err error) {
	vs := evt.VoiceStateUpdate()
	if vs.GuildID == 0 || vs.UserID == 0 {
		return false, nil
	}
	conf := cachedConfig(vs.GuildID)
	if conf == nil || conf.VoiceChannel == 0 {
		return false, nil
	}
	gs := guild(vs.GuildID)
	if gs == nil {
		return false, nil
	}
	var oldChannel int64
	if old := gs.GetVoiceState(vs.UserID); old != nil {
		oldChannel = old.ChannelID
	}
	newChannel := vs.ChannelID
	if oldChannel == newChannel {
		return false, nil // mute/deafen/stream changes
	}
	if conf.ignoresChannel(oldChannel, parentOf(gs, oldChannel)) || conf.ignoresChannel(newChannel, parentOf(gs, newChannel)) {
		return false, nil
	}
	var user *discordgo.User
	if ms := bot.State.GetMember(vs.GuildID, vs.UserID); ms != nil {
		u := ms.User
		user = &u
		if conf.IgnoreBots && u.Bot {
			return false, nil
		}
	}
	// copy channel names now: a temporary voice channel may be deleted a moment later
	oldRef, newRef := namedChannelRef(gs, oldChannel), namedChannelRef(gs, newChannel)

	go func() {
		if user == nil {
			user = lookupUser(vs.GuildID, vs.UserID)
		}
		member := fmt.Sprintf("<@%d>", vs.UserID)
		if user != nil {
			member = userRef(user)
		}

		// was this done by someone else? (see voicemoves.go)
		var movedBy int64
		if oldChannel != 0 {
			time.Sleep(pairWait)
			movedBy = claimMove(vs.GuildID, newChannel)
		}

		// moved straight out of the channel they just joined (VC generator): one post
		if movedBy != 0 && newChannel != 0 {
			if hop := takeHop(vs.GuildID, vs.UserID, oldChannel); hop != nil {
				var l *logEntry
				if hop.from == 0 {
					l = newLog("voice_join", "Voice Joined", colorGreen)
					l.field("Member", member).field("Channel", newRef)
				} else {
					l = newLog("voice_switch", "Voice Switched", colorPurple)
					l.field("Member", member).field("From", hop.fromRef).field("To", newRef)
				}
				l.field("Via", hop.toRef)
				l.field("Moved by", userIDRef(vs.GuildID, movedBy))
				l.about(vs.GuildID, user)
				l.by(vs.GuildID, user)
				l.send(conf.VoiceChannel)
				return
			}
		}

		// a join/switch of their own: wait a moment in case a bot moves them on
		if movedBy == 0 && newChannel != 0 {
			hop := &voiceHop{from: oldChannel, to: newChannel, fromRef: oldRef, toRef: newRef}
			holdHop(vs.GuildID, vs.UserID, hop)
			time.Sleep(hopWait)
			if !releaseHop(vs.GuildID, vs.UserID, hop) {
				return // posted together with the move
			}
		}

		var l *logEntry
		switch {
		case movedBy != 0 && newChannel == 0:
			l = newLog("voice_disconnect", "Member Disconnected", colorRed)
			l.field("Member", member).field("Channel", oldRef)
		case movedBy != 0:
			l = newLog("voice_move", "Member Moved", colorPurple)
			l.field("Member", member).field("From", oldRef).field("To", newRef)
		case oldChannel == 0:
			l = newLog("voice_join", "Voice Joined", colorGreen)
			l.field("Member", member).field("Channel", newRef)
		case newChannel == 0:
			l = newLog("voice_leave", "Voice Left", colorRed)
			l.field("Member", member).field("Channel", oldRef)
		default:
			l = newLog("voice_switch", "Voice Switched", colorPurple)
			l.field("Member", member).field("From", oldRef).field("To", newRef)
		}
		l.about(vs.GuildID, user) // the member on top, whoever moved them
		if movedBy != 0 {
			// the "By" row is who moved them
			l.by(vs.GuildID, lookupUser(vs.GuildID, movedBy))
		} else {
			l.by(vs.GuildID, user)
		}
		l.send(conf.VoiceChannel)
	}()
	return false, nil
}
