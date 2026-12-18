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

// ---- messages ----

func handleMessageUpdate(evt *eventsystem.EventData) (retry bool, err error) {
	mu := evt.MessageUpdate()
	if mu.GuildID == 0 || mu.Author == nil {
		return false, nil
	}
	conf := cachedConfig(mu.GuildID)
	if conf == nil || conf.MessageChannel == 0 || (conf.IgnoreBots && mu.Author.Bot) || conf.ignoresChannel(mu.ChannelID, parentOf(evt.GS, mu.ChannelID)) {
		return false, nil
	}
	old := cachedMessage(mu.GuildID, mu.ChannelID, mu.ID)
	if old != nil && old.Content == mu.Content {
		return false, nil // embed unfurl, pin etc., the text didn't change
	}
	if old == nil && mu.Content == "" {
		return false, nil
	}

	go func() {
		e := newEmbed("Message edited", colorYellow)
		e.Author = userAuthor(mu.Author)
		e.Description = fmt.Sprintf("<@%d> edited a message in <#%d> · [Jump to message](%s)", mu.Author.ID, mu.ChannelID, jumpLink(mu.GuildID, mu.ChannelID, mu.ID))
		before := "*(not cached: older than 12 hours or sent while the bot was offline)*"
		if old != nil {
			before = old.Content
		}
		e.Fields = []*discordgo.MessageEmbedField{field("Before", before, false), field("After", mu.Content, false)}
		e.Footer = idFooter(fmt.Sprintf("User ID: %d · Message ID: %d", mu.Author.ID, mu.ID))
		sendEmbed(conf.MessageChannel, e)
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
	if conf == nil || conf.MessageChannel == 0 || conf.ignoresChannel(md.ChannelID, parentOf(evt.GS, md.ChannelID)) {
		return false, nil
	}
	m := cachedMessage(md.GuildID, md.ChannelID, md.ID)
	if m != nil && conf.IgnoreBots && m.Author.Bot {
		return false, nil
	}

	go func() {
		e := newEmbed("Message deleted", colorRed)
		if m == nil {
			e.Description = fmt.Sprintf("A message was deleted in <#%d>, but it wasn't cached (older than 12 hours or sent while the bot was offline).", md.ChannelID)
		} else {
			author := m.Author
			e.Author = userAuthor(&author)
			e.Description = fmt.Sprintf("Message by <@%d> deleted in <#%d>\n\n%s", author.ID, md.ChannelID, m.Content)
			e.Fields = append(e.Fields, field("Sent", ts(m.ParsedCreatedAt), true))
			if len(m.Attachments) > 0 {
				var names []string
				for _, a := range m.Attachments {
					names = append(names, a.Filename)
				}
				e.Fields = append(e.Fields, field("Attachments", strings.Join(names, "\n"), true))
			}
			if link := archivedImages(md.ID); link != "" {
				e.Fields = append(e.Fields, field("Saved copy", "[Open saved images]("+link+")", true))
			}
			e.Footer = idFooter(fmt.Sprintf("User ID: %d · Message ID: %d", author.ID, md.ID))
		}
		sendEmbed(conf.MessageChannel, e)
	}()
	return false, nil
}

func handleBulkDelete(evt *eventsystem.EventData) (retry bool, err error) {
	bd := evt.MessageDeleteBulk()
	conf := cachedConfig(bd.GuildID)
	if conf == nil || conf.MessageChannel == 0 || conf.ignoresChannel(bd.ChannelID, parentOf(evt.GS, bd.ChannelID)) {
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
		e := newEmbed("Messages bulk deleted", colorRed)
		e.Description = fmt.Sprintf("**%d** messages deleted in <#%d> (%d cached, see file).", len(bd.Messages), bd.ChannelID, len(cached))
		var files []*discordgo.File
		if buf.Len() > 0 {
			files = append(files, &discordgo.File{Name: fmt.Sprintf("deleted-%d.txt", bd.ChannelID), ContentType: "text/plain", Reader: &buf})
		}
		sendEmbed(conf.MessageChannel, e, files...)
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
	if conf == nil || conf.ImageArchiveChannel == 0 || (conf.IgnoreBots && mc.Author.Bot) || conf.ignoresChannel(mc.ChannelID, parentOf(evt.GS, mc.ChannelID)) {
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
	// the archive copy itself is deleted when the Redis key expires; see cleanup below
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
	e := newEmbed("Member joined", colorGreen)
	e.Author = userAuthor(u)
	e.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: u.AvatarURL("256")}
	e.Description = fmt.Sprintf("<@%d> `%s`", u.ID, u.Username)
	created := bot.SnowflakeToTime(u.ID)
	e.Fields = append(e.Fields, field("Account created", ts(created), false))
	if time.Since(created) < 7*24*time.Hour {
		e.Fields = append(e.Fields, field("⚠️ New account", "Created less than 7 days ago", false))
	}
	if evt.GS != nil {
		e.Fields = append(e.Fields, field("Members", fmt.Sprintf("%d", evt.GS.MemberCount), true))
	}
	if info := invitetracker.LookupJoin(ma.GuildID, u.ID, 5*time.Second); info != nil {
		e.Fields = append(e.Fields, field("Invite", info.Describe(), true))
	}
	e.Footer = idFooter(fmt.Sprintf("User ID: %d", u.ID))
	sendEmbed(conf.MemberChannel, e)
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
	if evt.GS != nil {
		memberCount = evt.GS.MemberCount - 1
	}

	go func() {
		e := newEmbed("Member left", colorRed)
		e.Author = userAuthor(&u)
		e.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: u.AvatarURL("256")}
		e.Description = fmt.Sprintf("<@%d> `%s`", u.ID, u.Username)
		if !joinedAt.IsZero() {
			e.Fields = append(e.Fields, field("Joined", ts(joinedAt), false))
		}
		if len(roles) > 0 {
			var b strings.Builder
			for _, r := range roles {
				fmt.Fprintf(&b, "<@&%d> ", r)
			}
			e.Fields = append(e.Fields, field("Roles", b.String(), false))
		}
		if memberCount > 0 {
			e.Fields = append(e.Fields, field("Members", fmt.Sprintf("%d", memberCount), true))
		}
		e.Footer = idFooter(fmt.Sprintf("User ID: %d", u.ID))
		sendEmbed(conf.MemberChannel, e)
	}()
	return false, nil
}

// ---- voice ----

func handleVoiceState(evt *eventsystem.EventData) (retry bool, err error) {
	vs := evt.VoiceStateUpdate()
	if vs.GuildID == 0 || evt.GS == nil {
		return false, nil
	}
	conf := cachedConfig(vs.GuildID)
	if conf == nil || conf.VoiceChannel == 0 {
		return false, nil
	}
	var oldChannel int64
	if old := evt.GS.GetVoiceState(vs.UserID); old != nil {
		oldChannel = old.ChannelID
	}
	newChannel := vs.ChannelID
	if oldChannel == newChannel {
		return false, nil // mute/deafen/stream changes
	}
	if conf.ignoresChannel(oldChannel, 0) || conf.ignoresChannel(newChannel, 0) {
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

	go func() {
		var e *discordgo.MessageEmbed
		switch {
		case oldChannel == 0:
			e = newEmbed("Joined voice", colorGreen)
			e.Description = fmt.Sprintf("<@%d> joined <#%d>", vs.UserID, newChannel)
		case newChannel == 0:
			e = newEmbed("Left voice", colorRed)
			e.Description = fmt.Sprintf("<@%d> left <#%d>", vs.UserID, oldChannel)
		default:
			e = newEmbed("Moved voice channel", colorBlue)
			e.Description = fmt.Sprintf("<@%d> moved <#%d> → <#%d>", vs.UserID, oldChannel, newChannel)
		}
		e.Author = userAuthor(user)
		e.Footer = idFooter(fmt.Sprintf("User ID: %d", vs.UserID))
		sendEmbed(conf.VoiceChannel, e)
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
	if (info.kind == kindChannel) && conf.ignoresChannel(entry.TargetID, 0) {
		return false, nil
	}

	e := newEmbed(info.title, info.color)
	e.Description = describeTarget(evt.GS, info.kind, entry)
	for _, c := range entry.Changes {
		if c == nil || c.Key == nil {
			continue
		}
		name, val := describeChange(evt.GS, c)
		if val == "" {
			continue
		}
		e.Fields = append(e.Fields, field(name, val, false))
		if len(e.Fields) >= 20 {
			break
		}
	}
	if entry.Reason != "" {
		e.Fields = append(e.Fields, field("Reason", entry.Reason, false))
	}
	if entry.UserID != 0 {
		e.Fields = append(e.Fields, field("By", fmt.Sprintf("<@%d>", entry.UserID), true))
		if ms := bot.State.GetMember(entry.GuildID, entry.UserID); ms != nil {
			u := ms.User
			e.Author = userAuthor(&u)
		}
	}
	e.Footer = idFooter(fmt.Sprintf("Target ID: %d", entry.TargetID))
	sendEmbed(target, e)
	return false, nil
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
	discordgo.AuditLogActionGuildUpdate:            {"Server updated", colorBlue, kindServer},
	discordgo.AuditLogActionChannelCreate:          {"Channel created", colorGreen, kindChannel},
	discordgo.AuditLogActionChannelUpdate:          {"Channel updated", colorYellow, kindChannel},
	discordgo.AuditLogActionChannelDelete:          {"Channel deleted", colorRed, kindChannel},
	discordgo.AuditLogActionChannelOverwriteCreate: {"Channel permissions added", colorYellow, kindChannel},
	discordgo.AuditLogActionChannelOverwriteUpdate: {"Channel permissions updated", colorYellow, kindChannel},
	discordgo.AuditLogActionChannelOverwriteDelete: {"Channel permissions removed", colorYellow, kindChannel},
	discordgo.AuditLogActionMemberKick:             {"Member kicked", colorRed, kindMember},
	discordgo.AuditLogActionMemberPrune:            {"Members pruned", colorRed, kindMember},
	discordgo.AuditLogActionMemberBanAdd:           {"Member banned", colorRed, kindMember},
	discordgo.AuditLogActionMemberBanRemove:        {"Member unbanned", colorGreen, kindMember},
	discordgo.AuditLogActionMemberUpdate:           {"Member updated", colorYellow, kindMember},
	discordgo.AuditLogActionMemberRoleUpdate:       {"Member roles changed", colorYellow, kindMember},
	discordgo.AuditLogActionMemberMove:             {"Member moved (voice)", colorBlue, kindVoice},
	discordgo.AuditLogActionMemberDisconnect:       {"Member disconnected (voice)", colorRed, kindVoice},
	discordgo.AuditLogActionBotAdd:                 {"Bot added", colorGreen, kindMember},
	discordgo.AuditLogActionRoleCreate:             {"Role created", colorGreen, kindRole},
	discordgo.AuditLogActionRoleUpdate:             {"Role updated", colorYellow, kindRole},
	discordgo.AuditLogActionRoleDelete:             {"Role deleted", colorRed, kindRole},
	discordgo.AuditLogActionEmojiCreate:            {"Emoji added", colorGreen, kindOther},
	discordgo.AuditLogActionEmojiUpdate:            {"Emoji updated", colorYellow, kindOther},
	discordgo.AuditLogActionEmojiDelete:            {"Emoji removed", colorRed, kindOther},
	discordgo.AuditLogActionStickerCreate:          {"Sticker added", colorGreen, kindOther},
	discordgo.AuditLogActionStickerDelete:          {"Sticker removed", colorRed, kindOther},
	discordgo.AuditLogActionWebhookCreate:          {"Webhook created", colorGreen, kindOther},
	discordgo.AuditLogActionWebhookDelete:          {"Webhook deleted", colorRed, kindOther},
	discordgo.AuditLogActionInviteCreate:           {"Invite created", colorGreen, kindOther},
	discordgo.AuditLogActionInviteDelete:           {"Invite deleted", colorRed, kindOther},
	discordgo.AuditLogActionThreadCreate:           {"Thread created", colorGreen, kindChannel},
	discordgo.AuditLogActionThreadDelete:           {"Thread deleted", colorRed, kindChannel},
	discordgo.AuditLogActionIntegrationCreate:      {"Integration added", colorGreen, kindOther},
	discordgo.AuditLogActionIntegrationDelete:      {"Integration removed", colorRed, kindOther},
	discordgo.AuditLogActionMessagePin:             {"Message pinned", colorBlue, kindOther},
	discordgo.AuditLogActionMessageUnpin:           {"Message unpinned", colorBlue, kindOther},
}

func describeTarget(gs *dstate.GuildSet, kind actionKind, entry *discordgo.AuditLogEntry) string {
	switch kind {
	case kindChannel:
		name := ""
		if gs != nil {
			if cs := gs.GetChannelOrThread(entry.TargetID); cs != nil {
				name = " `#" + cs.Name + "`"
			}
		}
		return fmt.Sprintf("<#%d>%s", entry.TargetID, name)
	case kindRole:
		name := ""
		if gs != nil {
			if r := gs.GetRole(entry.TargetID); r != nil {
				name = " `" + r.Name + "`"
			}
		}
		return fmt.Sprintf("<@&%d>%s", entry.TargetID, name)
	case kindMember, kindVoice:
		if entry.TargetID != 0 {
			return fmt.Sprintf("<@%d>", entry.TargetID)
		}
	}
	return ""
}

// describeChange turns one audit log change into a field name and "old → new" text.
func describeChange(gs *dstate.GuildSet, c *discordgo.AuditLogChange) (string, string) {
	key := string(*c.Key)
	switch key {
	case "$add", "$remove":
		roles := roleList(c.NewValue)
		if roles == "" {
			return "", ""
		}
		if key == "$add" {
			return "Roles added", roles
		}
		return "Roles removed", roles
	case "communication_disabled_until":
		if s, ok := c.NewValue.(string); ok && s != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return "Timed out until", ts(t)
			}
		}
		return "Timeout", "removed"
	}
	label := strings.ReplaceAll(key, "_", " ")
	label = strings.ToUpper(label[:1]) + label[1:]
	oldV, newV := auditValue(c.OldValue), auditValue(c.NewValue)
	switch {
	case oldV == "" && newV == "":
		return "", ""
	case oldV == "":
		return label, newV
	case newV == "":
		return label, "~~" + oldV + "~~"
	}
	return label, oldV + " → " + newV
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

func auditValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "on"
		}
		return "off"
	case float64:
		return fmt.Sprintf("%v", t)
	default:
		b, _ := json.Marshal(t)
		return "`" + trunc(string(b), 300) + "`"
	}
}
