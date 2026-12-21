package eventlog

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/bot/eventsystem"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/lib/dstate"
)

// ---- audit log (channels, roles, members, server) ----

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
	icon, title string
	color       int
	kind        actionKind
	verb        verb
}

type verb int

const (
	verbUpdate verb = iota
	verbCreate
	verbDelete
)

var auditActions = map[discordgo.AuditLogAction]actionInfo{
	discordgo.AuditLogActionGuildUpdate:            {"server_update", "Server Updated", colorYellow, kindServer, verbUpdate},
	discordgo.AuditLogActionChannelCreate:          {"channel_create", "Channel Created", colorGreen, kindChannel, verbCreate},
	discordgo.AuditLogActionChannelUpdate:          {"channel_update", "Channel Updated", colorYellow, kindChannel, verbUpdate},
	discordgo.AuditLogActionChannelDelete:          {"channel_delete", "Channel Deleted", colorRed, kindChannel, verbDelete},
	discordgo.AuditLogActionChannelOverwriteCreate: {"channel_perms", "Channel Permissions Added", colorYellow, kindChannel, verbUpdate},
	discordgo.AuditLogActionChannelOverwriteUpdate: {"channel_perms", "Channel Permissions Updated", colorYellow, kindChannel, verbUpdate},
	discordgo.AuditLogActionChannelOverwriteDelete: {"channel_perms", "Channel Permissions Removed", colorYellow, kindChannel, verbUpdate},
	discordgo.AuditLogActionMemberKick:             {"member_kick", "Member Kicked", colorRed, kindMember, verbUpdate},
	discordgo.AuditLogActionMemberPrune:            {"member_prune", "Members Pruned", colorRed, kindMember, verbUpdate},
	discordgo.AuditLogActionMemberBanAdd:           {"member_ban", "Member Banned", colorRed, kindMember, verbUpdate},
	discordgo.AuditLogActionMemberBanRemove:        {"member_unban", "Member Unbanned", colorGreen, kindMember, verbUpdate},
	discordgo.AuditLogActionMemberUpdate:           {"member_update", "Member Updated", colorYellow, kindMember, verbUpdate},
	discordgo.AuditLogActionMemberRoleUpdate:       {"member_roles", "Member Roles Updated", colorYellow, kindMember, verbUpdate},
	discordgo.AuditLogActionMemberMove:             {"voice_move", "Members Moved", colorPurple, kindVoice, verbUpdate},
	discordgo.AuditLogActionMemberDisconnect:       {"voice_disconnect", "Members Disconnected", colorRed, kindVoice, verbUpdate},
	discordgo.AuditLogActionBotAdd:                 {"bot_add", "Bot Added", colorGreen, kindMember, verbCreate},
	discordgo.AuditLogActionRoleCreate:             {"role_create", "Role Created", colorGreen, kindRole, verbCreate},
	discordgo.AuditLogActionRoleUpdate:             {"role_update", "Role Updated", colorYellow, kindRole, verbUpdate},
	discordgo.AuditLogActionRoleDelete:             {"role_delete", "Role Deleted", colorRed, kindRole, verbDelete},
	discordgo.AuditLogActionEmojiCreate:            {"emoji_create", "Emoji Added", colorGreen, kindOther, verbCreate},
	discordgo.AuditLogActionEmojiUpdate:            {"emoji_update", "Emoji Updated", colorYellow, kindOther, verbUpdate},
	discordgo.AuditLogActionEmojiDelete:            {"emoji_delete", "Emoji Removed", colorRed, kindOther, verbDelete},
	discordgo.AuditLogActionStickerCreate:          {"sticker_create", "Sticker Added", colorGreen, kindOther, verbCreate},
	discordgo.AuditLogActionStickerDelete:          {"sticker_delete", "Sticker Removed", colorRed, kindOther, verbDelete},
	discordgo.AuditLogActionWebhookCreate:          {"webhook_create", "Webhook Created", colorGreen, kindOther, verbCreate},
	discordgo.AuditLogActionWebhookDelete:          {"webhook_delete", "Webhook Deleted", colorRed, kindOther, verbDelete},
	discordgo.AuditLogActionInviteCreate:           {"invite_create", "Invite Created", colorGreen, kindOther, verbCreate},
	discordgo.AuditLogActionInviteDelete:           {"invite_delete", "Invite Deleted", colorRed, kindOther, verbDelete},
	discordgo.AuditLogActionThreadCreate:           {"thread_create", "Thread Created", colorGreen, kindChannel, verbCreate},
	discordgo.AuditLogActionThreadDelete:           {"thread_delete", "Thread Deleted", colorRed, kindChannel, verbDelete},
	discordgo.AuditLogActionIntegrationCreate:      {"integration_create", "Integration Added", colorGreen, kindOther, verbCreate},
	discordgo.AuditLogActionIntegrationDelete:      {"integration_delete", "Integration Removed", colorRed, kindOther, verbDelete},
	discordgo.AuditLogActionMessagePin:             {"pin", "Message Pinned", colorBlue, kindMember, verbUpdate},
	discordgo.AuditLogActionMessageUnpin:           {"unpin", "Message Unpinned", colorBlue, kindMember, verbUpdate},
}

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
	if action == discordgo.AuditLogActionMemberMove || action == discordgo.AuditLogActionMemberDisconnect {
		// not posted on its own: the voice log pairs it with the member it happened to
		var channelID int64
		count := 1
		if opts := entry.Options; opts != nil {
			if action == discordgo.AuditLogActionMemberMove {
				channelID = parseID(opts.ChannelID)
			}
			if n := int(parseID(opts.Count)); n > 0 {
				count = n
			}
		}
		noteMove(entry.GuildID, channelID, entry.UserID, count)
		return false, nil
	}

	gs := guild(entry.GuildID)
	actor := lookupUser(entry.GuildID, entry.UserID)

	if conf.IgnoreBotActions && actor != nil && actor.Bot && actor.ID != common.BotUser.ID {
		return false, nil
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
	if action == discordgo.AuditLogActionMemberUpdate && onlyKey(changes, "communication_disabled_until") {
		info.icon, info.title = "member_timeout", "Member Timed Out"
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

	l := newLog(info.icon, info.title, info.color).by(entry.GuildID, actor)
	writeTarget(l, gs, info, entry, changes)
	n := 0
	for _, c := range changes {
		if c == nil || c.Key == nil {
			continue
		}
		label, value := describeChange(gs, c, info.verb)
		if label == "" {
			continue
		}
		l.field(label, value)
		if n++; n >= 15 {
			break
		}
	}
	if entry.Reason != "" {
		l.field("Reason", trunc(entry.Reason, 500))
	}
	if actor == nil && entry.UserID != 0 {
		l.field("By", fmt.Sprintf("<@%d>", entry.UserID))
	}
	l.send(target)
	return false, nil
}

// writeTarget adds the first line: what the action was done to.
func writeTarget(l *logEntry, gs *dstate.GuildSet, info actionInfo, entry *discordgo.AuditLogEntry, changes []*discordgo.AuditLogChange) {
	opts := entry.Options
	switch info.kind {
	case kindChannel:
		if info.verb == verbDelete {
			l.field("Channel", goneRef("#"+changeName(changes), entry.TargetID))
		} else {
			l.field("Channel", channelRef(gs, entry.TargetID))
		}
		if opts != nil && opts.ID != "" {
			if opts.RoleName != "" {
				l.field("For", roleRef(gs, parseID(opts.ID)))
			} else {
				l.field("For", userIDRef(entry.GuildID, parseID(opts.ID)))
			}
		}
	case kindRole:
		if info.verb == verbDelete {
			l.field("Role", goneRef("@"+changeName(changes), entry.TargetID))
		} else {
			l.field("Role", roleRef(gs, entry.TargetID))
		}
	case kindMember:
		if entry.TargetID != 0 {
			l.field("Member", userIDRef(entry.GuildID, entry.TargetID))
			l.about(entry.GuildID, lookupUser(entry.GuildID, entry.TargetID)) // the member on top
		}
		if opts != nil && opts.ChannelID != "" {
			l.field("Channel", channelRef(gs, parseID(opts.ChannelID)))
		}
		if opts != nil && opts.MembersRemoved != "" {
			l.field("Members removed", opts.MembersRemoved)
		}
	case kindOther:
		if name := changeName(changes); name != "?" {
			l.field("Name", "`"+name+"`")
		}
		if code := changeValue(changes, "code"); code != "" {
			l.field("Code", "`"+code+"`")
		}
	}
}

// changeName finds the name in the changes (new value, or old one on deletes).
func changeName(changes []*discordgo.AuditLogChange) string {
	for _, c := range changes {
		if c == nil || c.Key == nil || string(*c.Key) != "name" {
			continue
		}
		if s, ok := c.NewValue.(string); ok && s != "" {
			return s
		}
		if s, ok := c.OldValue.(string); ok && s != "" {
			return s
		}
	}
	return "?"
}

func changeValue(changes []*discordgo.AuditLogChange, key string) string {
	for _, c := range changes {
		if c != nil && c.Key != nil && string(*c.Key) == key {
			if s, ok := c.NewValue.(string); ok {
				return s
			}
			if s, ok := c.OldValue.(string); ok {
				return s
			}
		}
	}
	return ""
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

func onlyKey(changes []*discordgo.AuditLogChange, key string) bool {
	for _, c := range changes {
		if c != nil && c.Key != nil && string(*c.Key) != key {
			return false
		}
	}
	return len(changes) > 0
}

var channelTypes = map[float64]string{0: "Text", 2: "Voice", 4: "Category", 5: "Announcement", 10: "Thread", 11: "Thread", 12: "Private thread", 13: "Stage", 15: "Forum", 16: "Media"}

// describeChange turns one audit log change into "Label" and "value" or "old → new".
// Creates only show values that say something; the name is already in the first line.
func describeChange(gs *dstate.GuildSet, c *discordgo.AuditLogChange, v verb) (string, string) {
	key := string(*c.Key)
	switch key {
	case "$add":
		if r := roleList(c.NewValue); r != "" {
			return "Roles added", r
		}
		return "", ""
	case "$remove":
		if r := roleList(c.NewValue); r != "" {
			return "Roles removed", r
		}
		return "", ""
	case "communication_disabled_until":
		if s, ok := c.NewValue.(string); ok && s != "" {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return "Timed out until", ts(t)
			}
		}
		return "Timeout", "removed"
	case "permission_overwrites":
		if list, ok := c.NewValue.([]any); ok && v != verbCreate {
			return "Permission overwrites", fmt.Sprintf("%d set", len(list))
		}
		return "", ""
	case "name":
		if v != verbUpdate {
			return "", "" // already shown as the target
		}
	case "code":
		return "", "" // shown with the target
	case "type":
		if v != verbCreate {
			return "", ""
		}
	case "id", "flags", "available_tags", "default_reaction_emoji", "icon_hash", "avatar_hash", "position",
		"inviter_id", "uses", "temporary":
		return "", ""
	}

	oldV, newV := auditValue(gs, key, c.OldValue), auditValue(gs, key, c.NewValue)
	label := labelFor(key)
	switch {
	case v == verbCreate:
		if newV == "" || newV == "0" || newV == "off" {
			return "", ""
		}
		return label, newV
	case v == verbDelete:
		if oldV == "" || oldV == "0" || oldV == "off" {
			return "", ""
		}
		return label, oldV
	case oldV == "" && newV == "":
		return "", ""
	case oldV == "":
		return label, newV
	case newV == "":
		return label, "~~" + oldV + "~~"
	}
	return label, oldV + " → " + newV
}

var labels = map[string]string{
	"parent_id":           "Category",
	"rate_limit_per_user": "Slowmode",
	"user_limit":          "User limit",
	"nsfw":                "NSFW",
	"nick":                "Nickname",
	"color":               "Colour",
	"hoist":               "Shown separately",
	"permissions":         "Permissions",
	"allow":               "Allowed",
	"deny":                "Denied",
	"max_uses":            "Max uses",
	"max_age":             "Expires after",
	"channel_id":          "Channel",
}

func labelFor(key string) string {
	if l, ok := labels[key]; ok {
		return l
	}
	s := strings.ReplaceAll(key, "_", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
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
				return fmt.Sprintf("<#%d>", id)
			}
		}
		if key == "permissions" || key == "allow" || key == "deny" {
			return permNames(t)
		}
		return t
	case bool:
		if t {
			return "on"
		}
		return "off"
	case float64:
		switch key {
		case "type":
			if name, ok := channelTypes[t]; ok {
				return name
			}
		case "color":
			if t == 0 {
				return "none"
			}
			return fmt.Sprintf("#%06X", int(t))
		case "bitrate":
			return fmt.Sprintf("%d kbps", int(t)/1000)
		case "rate_limit_per_user", "max_age":
			if t == 0 {
				return "0"
			}
			return (time.Duration(t) * time.Second).String()
		}
		return fmt.Sprintf("%v", t)
	default:
		b, _ := json.Marshal(t)
		return "`" + trunc(string(b), 300) + "`"
	}
}

// permNames turns a permission bit string into readable names (max 8 shown).
func permNames(s string) string {
	var bits int64
	if _, err := fmt.Sscan(s, &bits); err != nil {
		return s
	}
	if bits == 0 {
		return "none"
	}
	var names []string
	for i := 0; i < 63; i++ {
		p := int64(1) << i
		if bits&p != 0 {
			if n, ok := common.StringPerms[p]; ok {
				names = append(names, n)
			}
		}
	}
	if len(names) > 8 {
		return strings.Join(names[:8], ", ") + fmt.Sprintf(" +%d more", len(names)-8)
	}
	return strings.Join(names, ", ")
}

func parseID(s string) int64 {
	var id int64
	fmt.Sscan(s, &id)
	return id
}
