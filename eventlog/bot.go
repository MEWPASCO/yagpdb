package eventlog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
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
		e := newEmbed("Message Updated", colorYellow)
		var b body
		b.kv("👤", "Author", userRef(&author))
		b.kv("#️⃣", "Channel", channelRef(gs, mu.ChannelID))
		b.kv("👁️", "Created", ts(bot.SnowflakeToTime(mu.ID)))
		before := notCached
		if old != nil {
			before = trunc(old.Content, 1000)
		}
		b.line("")
		b.line("**Before**")
		b.text(before)
		b.line("")
		b.line("**After**")
		b.text(trunc(mu.Content, 1000))
		e.Description = b.String()
		e.Footer = footer(mu.GuildID, 0, discordgo.StrID(mu.ID))
		logMessage{embed: e, jump: jumpLink(mu.GuildID, mu.ChannelID, mu.ID)}.send(conf.MessageChannel)
	}()
	return false, nil
}

func handleMessageDelete(evt *eventsystem.EventData) (retry bool, err error) {
	if evt.Type == eventsystem.EventMessageDeleteBulk {
		return handleBulkDelete(evt)
	}
	md := evt.MessageDelete()
	if md.GuildID == 0 {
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
		e := newEmbed("Message Deleted", colorRed)
		var b body
		if m == nil {
			b.line(notCached)
			b.line("")
			b.kv("#️⃣", "Channel", channelRef(gs, md.ChannelID))
		} else {
			author := m.Author
			b.text(m.Content)
			b.line("")
			b.kv("👤", "Author", userRef(&author))
			b.kv("#️⃣", "Channel", channelRef(gs, md.ChannelID))
			b.kv("👁️", "Created", ts(m.ParsedCreatedAt))
			if len(m.Attachments) > 0 {
				var names []string
				for _, a := range m.Attachments {
					names = append(names, "`"+a.Filename+"`")
				}
				b.kv("📎", "Attachments", strings.Join(names, ", "))
			}
			if link := archivedImages(md.ID); link != "" {
				b.kv("🖼️", "Saved copy", "[Open saved images]("+link+")")
			}
		}
		e.Description = b.String()
		e.Footer = footer(md.GuildID, 0, discordgo.StrID(md.ID))
		logMessage{embed: e}.send(conf.MessageChannel)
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
		e := newEmbed("Messages Bulk Deleted", colorRed)
		var b body
		b.kv("#️⃣", "Channel", channelRef(gs, bd.ChannelID))
		b.kv("🗑️", "Deleted", fmt.Sprintf("%d messages (%d cached, see the file)", len(bd.Messages), len(cached)))
		e.Description = b.String()
		e.Footer = footer(bd.GuildID, 0, discordgo.StrID(bd.ChannelID))
		var files []*discordgo.File
		if buf.Len() > 0 {
			files = append(files, &discordgo.File{Name: fmt.Sprintf("deleted-%d.txt", bd.ChannelID), ContentType: "text/plain", Reader: &buf})
		}
		logMessage{embed: e, files: files}.send(conf.MessageChannel)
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
	e := newEmbed("Member Joined", colorGreen)
	e.Thumbnail = avatarThumb(u)
	var b body
	b.line("%s", userRef(u))
	b.line("")
	created := bot.SnowflakeToTime(u.ID)
	b.kv("🗓️", "Created", ts(created))
	if time.Since(created) < 7*24*time.Hour {
		b.kv("⚠️", "New account", "created less than 7 days ago")
	}
	if gs := guild(ma.GuildID); gs != nil {
		b.kv("👥", "Members", fmt.Sprintf("%d", gs.MemberCount))
	}
	if info := invitetracker.LookupJoin(ma.GuildID, u.ID, 5*time.Second); info != nil {
		lines := []string{"Used: " + info.Describe()}
		if info.Type == invitetracker.JoinInvite && info.InviterID != 0 {
			lines = append(lines, "Inviter: "+userIDRef(ma.GuildID, info.InviterID))
		}
		b.section("Invite", lines...)
	}
	e.Description = b.String()
	e.Footer = footer(ma.GuildID, 0, discordgo.StrID(u.ID))
	logMessage{embed: e}.send(conf.MemberChannel)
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
	var memberCount int64
	if gs := guild(mr.GuildID); gs != nil {
		memberCount = gs.MemberCount - 1
	}

	go func() {
		e := newEmbed("Member Left", colorRed)
		e.Thumbnail = avatarThumb(&u)
		var b body
		b.line("%s", userRef(&u))
		b.line("")
		if !joinedAt.IsZero() {
			b.kv("📥", "Joined", ts(joinedAt))
		}
		b.kv("🗓️", "Created", ts(bot.SnowflakeToTime(u.ID)))
		if memberCount > 0 {
			b.kv("👥", "Members", fmt.Sprintf("%d", memberCount))
		}
		if len(roles) > 0 {
			var rb strings.Builder
			for _, r := range roles {
				fmt.Fprintf(&rb, "<@&%d> ", r)
			}
			b.section("Roles", strings.TrimSpace(rb.String()))
		}
		e.Description = b.String()
		e.Footer = footer(mr.GuildID, 0, discordgo.StrID(u.ID))
		logMessage{embed: e}.send(conf.MemberChannel)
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
	oldRef, newRef := channelRef(gs, oldChannel), channelRef(gs, newChannel)

	go func() {
		e := newEmbed("Voice Update", colorPurple)
		e.Thumbnail = avatarThumb(user)
		var b body
		if user != nil {
			b.line("%s", userRef(user))
		} else {
			b.line("<@%d> (%d)", vs.UserID, vs.UserID)
		}
		switch {
		case oldChannel == 0:
			b.section("Joined", "🔊 "+newRef)
		case newChannel == 0:
			b.section("Left", "🔇 "+oldRef)
		default:
			b.section("Switched", "Old: "+oldRef, "New: "+newRef)
		}
		e.Description = b.String()
		e.Footer = footer(vs.GuildID, 0, discordgo.StrID(vs.UserID))
		logMessage{embed: e}.send(conf.VoiceChannel)
	}()
	return false, nil
}

// ---- audit log (channels, roles, members, server) ----

func handleAuditLogEntry(evt *eventsystem.EventData) (retry bool, err error) {
	entry := evt.GuildAuditLogEntryCreate().AuditLogEntry
	if entry == nil || entry.ActionType == nil {
		return false, nil
	}
	conf := cachedConfig(entry.GuildID)
	if conf == nil {
		return false, nil
	}
	action := *entry.ActionType
	info, ok := auditActions[action]
	if !ok {
		return false, nil
	}
	gs := guild(entry.GuildID)

	if conf.IgnoreBotActions && entry.UserID != 0 && entry.UserID != common.BotUser.ID {
		if ms := bot.State.GetMember(entry.GuildID, entry.UserID); ms != nil && ms.User.Bot {
			return false, nil
		}
	}

	changes := entry.Changes
	if !conf.LogModActions {
		// the mod log already posts these
		switch action {
		case discordgo.AuditLogActionMemberKick, discordgo.AuditLogActionMemberBanAdd, discordgo.AuditLogActionMemberBanRemove:
			return false, nil
		case discordgo.AuditLogActionMemberUpdate:
			changes = withoutKey(changes, "communication_disabled_until")
			if len(changes) == 0 {
				return false, nil
			}
		}
	}

	target := conf.ServerChannel
	switch info.kind {
	case kindMember:
		target = conf.MemberChannel
	case kindVoice:
		target = conf.VoiceChannel
	}
	if target == 0 {
		return false, nil
	}
	if info.kind == kindChannel && conf.ignoresChannel(entry.TargetID, parentOf(gs, entry.TargetID)) {
		return false, nil
	}

	e := newEmbed(info.title, info.color)
	var b body
	if t := describeTarget(gs, info.kind, entry); t != "" {
		b.line("%s", t)
	}
	if info.kind == kindMember || info.kind == kindVoice {
		if ms := bot.State.GetMember(entry.GuildID, entry.TargetID); ms != nil {
			u := ms.User
			e.Thumbnail = avatarThumb(&u)
		}
	}
	isCreate := strings.Contains(strings.ToLower(info.title), "created") || strings.Contains(strings.ToLower(info.title), "added")
	n := 0
	for _, c := range changes {
		if c == nil || c.Key == nil {
			continue
		}
		header, lines := describeChange(gs, c, isCreate)
		if header == "" {
			continue
		}
		b.section(header, lines...)
		if n++; n >= 15 {
			break
		}
	}
	if entry.Options != nil && entry.Options.ChannelID != "" && info.kind == kindVoice {
		var chID int64
		if _, err := fmt.Sscan(entry.Options.ChannelID, &chID); err == nil {
			b.section("Channel", channelRef(gs, chID))
		}
	}
	if entry.Reason != "" {
		b.section("Reason", entry.Reason)
	}
	e.Description = b.String()
	e.Footer = footer(entry.GuildID, entry.UserID, discordgo.StrID(entry.TargetID))
	logMessage{embed: e}.send(target)
	return false, nil
}

func withoutKey(changes []*discordgo.AuditLogChange, key string) []*discordgo.AuditLogChange {
	var out []*discordgo.AuditLogChange
	for _, c := range changes {
		if c != nil && c.Key != nil && string(*c.Key) == key {
			continue
		}
		out = append(out, c)
	}
	return out
}

type actionKind int

const (
	kindServer actionKind = iota
	kindChannel
	kindRole
	kindMember
	kindVoice
	kindOther
)

type actionInfo struct {
	title string
	color int
	kind  actionKind
}

var auditActions = map[discordgo.AuditLogAction]actionInfo{
	discordgo.AuditLogActionGuildUpdate:            {"Server Updated", colorYellow, kindServer},
	discordgo.AuditLogActionChannelCreate:          {"Channel Created", colorGreen, kindChannel},
	discordgo.AuditLogActionChannelUpdate:          {"Channel Updated", colorYellow, kindChannel},
	discordgo.AuditLogActionChannelDelete:          {"Channel Deleted", colorRed, kindChannel},
	discordgo.AuditLogActionChannelOverwriteCreate: {"Channel Permissions Added", colorYellow, kindChannel},
	discordgo.AuditLogActionChannelOverwriteUpdate: {"Channel Permissions Updated", colorYellow, kindChannel},
	discordgo.AuditLogActionChannelOverwriteDelete: {"Channel Permissions Removed", colorYellow, kindChannel},
	discordgo.AuditLogActionMemberKick:             {"Member Kicked", colorRed, kindMember},
	discordgo.AuditLogActionMemberPrune:            {"Members Pruned", colorRed, kindMember},
	discordgo.AuditLogActionMemberBanAdd:           {"Member Banned", colorRed, kindMember},
	discordgo.AuditLogActionMemberBanRemove:        {"Member Unbanned", colorGreen, kindMember},
	discordgo.AuditLogActionMemberUpdate:           {"Member Updated", colorYellow, kindMember},
	discordgo.AuditLogActionMemberRoleUpdate:       {"Member Roles Updated", colorYellow, kindMember},
	discordgo.AuditLogActionMemberMove:             {"Member Moved", colorPurple, kindVoice},
	discordgo.AuditLogActionMemberDisconnect:       {"Member Disconnected", colorPurple, kindVoice},
	discordgo.AuditLogActionBotAdd:                 {"Bot Added", colorGreen, kindMember},
	discordgo.AuditLogActionRoleCreate:             {"Role Created", colorGreen, kindRole},
	discordgo.AuditLogActionRoleUpdate:             {"Role Updated", colorYellow, kindRole},
	discordgo.AuditLogActionRoleDelete:             {"Role Deleted", colorRed, kindRole},
	discordgo.AuditLogActionEmojiCreate:            {"Emoji Added", colorGreen, kindOther},
	discordgo.AuditLogActionEmojiUpdate:            {"Emoji Updated", colorYellow, kindOther},
	discordgo.AuditLogActionEmojiDelete:            {"Emoji Removed", colorRed, kindOther},
	discordgo.AuditLogActionStickerCreate:          {"Sticker Added", colorGreen, kindOther},
	discordgo.AuditLogActionStickerDelete:          {"Sticker Removed", colorRed, kindOther},
	discordgo.AuditLogActionWebhookCreate:          {"Webhook Created", colorGreen, kindOther},
	discordgo.AuditLogActionWebhookDelete:          {"Webhook Deleted", colorRed, kindOther},
	discordgo.AuditLogActionInviteCreate:           {"Invite Created", colorGreen, kindOther},
	discordgo.AuditLogActionInviteDelete:           {"Invite Deleted", colorRed, kindOther},
	discordgo.AuditLogActionThreadCreate:           {"Thread Created", colorGreen, kindChannel},
	discordgo.AuditLogActionThreadDelete:           {"Thread Deleted", colorRed, kindChannel},
	discordgo.AuditLogActionIntegrationCreate:      {"Integration Added", colorGreen, kindOther},
	discordgo.AuditLogActionIntegrationDelete:      {"Integration Removed", colorRed, kindOther},
	discordgo.AuditLogActionMessagePin:             {"Message Pinned", colorBlue, kindOther},
	discordgo.AuditLogActionMessageUnpin:           {"Message Unpinned", colorBlue, kindOther},
}

func describeTarget(gs *dstate.GuildSet, kind actionKind, entry *discordgo.AuditLogEntry) string {
	switch kind {
	case kindChannel:
		return "#️⃣ " + channelRef(gs, entry.TargetID)
	case kindRole:
		return "🛡️ " + roleRef(gs, entry.TargetID)
	case kindMember, kindVoice:
		if entry.TargetID != 0 {
			return "👤 " + userIDRef(entry.GuildID, entry.TargetID)
		}
	}
	return ""
}

var channelTypes = map[float64]string{0: "Text", 2: "Voice", 4: "Category", 5: "Announcement", 13: "Stage", 15: "Forum", 16: "Media"}

// describeChange turns one audit log change into a section header and "▸ Old / ▸ New" lines.
// On creates it only shows values that say something (no zeroes, no raw permission blobs).
func describeChange(gs *dstate.GuildSet, c *discordgo.AuditLogChange, isCreate bool) (string, []string) {
	key := string(*c.Key)
	switch key {
	case "$add", "$remove":
		roles := roleList(c.NewValue)
		if roles == "" {
			return "", nil
		}
		if key == "$add" {
			return "Roles Added", []string{roles}
		}
		return "Roles Removed", []string{roles}
	case "communication_disabled_until":
		if s, ok := c.NewValue.(string); ok && s != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return "Timed Out", []string{"Until: " + ts(t)}
			}
		}
		return "Timeout", []string{"Removed"}
	case "permission_overwrites":
		if list, ok := c.NewValue.([]any); ok {
			return "Permission Overwrites", []string{fmt.Sprintf("%d set", len(list))}
		}
		return "", nil
	case "id", "flags", "available_tags", "default_reaction_emoji", "icon_hash", "avatar_hash":
		return "", nil
	}

	format := func(v any) string { return auditValue(gs, key, v) }
	oldV, newV := format(c.OldValue), format(c.NewValue)
	if isCreate && (newV == "" || newV == "0" || newV == "Off") {
		return "", nil
	}
	label := labelFor(key)
	switch {
	case oldV == "" && newV == "":
		return "", nil
	case oldV == "":
		return label, []string{newV}
	case newV == "":
		return label, []string{"Removed: " + oldV}
	}
	return label, []string{"Old: " + oldV, "New: " + newV}
}

var labels = map[string]string{
	"parent_id":           "Under Category",
	"rate_limit_per_user": "Slowmode (seconds)",
	"user_limit":          "User Limit",
	"nsfw":                "NSFW",
	"nick":                "Nickname",
	"bitrate":             "Bitrate",
	"color":               "Colour",
	"hoist":               "Shown Separately",
	"mentionable":         "Mentionable",
	"permissions":         "Permissions",
}

func labelFor(key string) string {
	if l, ok := labels[key]; ok {
		return l
	}
	words := strings.Split(key, "_")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func roleList(v any) string {
	list, ok := v.([]any)
	if !ok {
		return ""
	}
	var parts []string
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			if id, ok := m["id"].(string); ok {
				parts = append(parts, "<@&"+id+">")
			} else if name, ok := m["name"].(string); ok {
				parts = append(parts, name)
			}
		}
	}
	return strings.Join(parts, " ")
}

func auditValue(gs *dstate.GuildSet, key string, v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		if key == "parent_id" || strings.HasSuffix(key, "channel_id") {
			var id int64
			if _, err := fmt.Sscan(t, &id); err == nil && id != 0 {
				return channelRef(gs, id)
			}
		}
		if key == "permissions" {
			return "changed"
		}
		return t
	case bool:
		if t {
			return "On"
		}
		return "Off"
	case float64:
		switch key {
		case "type":
			if name, ok := channelTypes[t]; ok {
				return name
			}
		case "color":
			return fmt.Sprintf("#%06X", int(t))
		case "bitrate":
			return fmt.Sprintf("%d kbps", int(t)/1000)
		}
		return fmt.Sprintf("%v", t)
	default:
		b, _ := json.Marshal(t)
		return "`" + trunc(string(b), 300) + "`"
	}
}
