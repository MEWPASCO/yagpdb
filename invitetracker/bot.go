package invitetracker

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"emperror.dev/errors"
	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/bot/eventsystem"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/common/pubsub"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/mediocregopher/radix/v3"
)

var _ bot.BotInitHandler = (*Plugin)(nil)

const pubsubConfigUpdated = "invitetracker_config_updated"

func (p *Plugin) BotInit() {
	eventsystem.AddHandlerAsyncLast(p, handleGuildCreate, eventsystem.EventGuildCreate)
	eventsystem.AddHandlerAsyncLast(p, handleInviteCreate, eventsystem.EventInviteCreate)
	eventsystem.AddHandlerAsyncLast(p, handleInviteDelete, eventsystem.EventInviteDelete)
	eventsystem.AddHandlerAsyncLast(p, handleMemberAdd, eventsystem.EventGuildMemberAdd)
	eventsystem.AddHandlerAsyncLast(p, handleMemberRemove, eventsystem.EventGuildMemberRemove)

	pubsub.AddHandler(pubsubConfigUpdated, func(evt *pubsub.Event) {
		configCache.Delete(discordgo.StrID(evt.TargetGuildInt))
		if conf, err := cachedConfig(evt.TargetGuildInt); err == nil && conf.Enabled {
			go guildState(evt.TargetGuildInt).refresh(evt.TargetGuildInt)
		}
	}, nil)
}

// ---- in-memory snapshot of each guild's invites ----

type knownInvite struct {
	Uses      int
	InviterID int64
	Inviter   string
}

type deletedInvite struct {
	knownInvite
	Code string
	At   time.Time
}

type guildInvites struct {
	mu         sync.Mutex
	loaded     bool
	noAccess   bool
	invites    map[string]knownInvite
	vanityUses int
	deleted    []deletedInvite
}

var guilds sync.Map // guild id -> *guildInvites

func guildState(guildID int64) *guildInvites {
	v, _ := guilds.LoadOrStore(guildID, &guildInvites{invites: map[string]knownInvite{}})
	return v.(*guildInvites)
}

// fetchInvites gets the current invite list + vanity use count from Discord.
func fetchInvites(guildID int64) (map[string]knownInvite, int, error) {
	list, err := common.BotSession.GuildInvites(guildID)
	if err != nil {
		return nil, 0, err
	}
	out := make(map[string]knownInvite, len(list))
	for _, inv := range list {
		ki := knownInvite{Uses: inv.Uses}
		if inv.Inviter != nil {
			ki.InviterID = inv.Inviter.ID
			ki.Inviter = inv.Inviter.String()
		}
		out[inv.Code] = ki
	}
	return out, fetchVanityUses(guildID), nil
}

func fetchVanityUses(guildID int64) int {
	body, err := common.BotSession.RequestWithBucketID("GET", discordgo.EndpointGuild(guildID)+"/vanity-url", nil, nil, discordgo.EndpointGuild(guildID)+"/vanity-url")
	if err != nil {
		return 0 // no vanity url, or no permission
	}
	var v struct {
		Uses int `json:"uses"`
	}
	_ = json.Unmarshal(body, &v)
	return v.Uses
}

func (g *guildInvites) refresh(guildID int64) {
	invites, vanity, err := fetchInvites(guildID)
	g.mu.Lock()
	defer g.mu.Unlock()
	if err != nil {
		g.noAccess = true
		logger.WithError(err).WithField("guild", guildID).Warn("invitetracker: can't read invites (bot needs Manage Server)")
		return
	}
	g.invites, g.vanityUses, g.loaded, g.noAccess = invites, vanity, true, false
}

// ---- event handlers ----

func handleGuildCreate(evt *eventsystem.EventData) (retry bool, err error) {
	gc := evt.GuildCreate()
	conf, err := cachedConfig(gc.ID)
	if err != nil || !conf.Enabled {
		return false, nil
	}
	guildState(gc.ID).refresh(gc.ID)
	return false, nil
}

func handleInviteCreate(evt *eventsystem.EventData) (retry bool, err error) {
	ic := evt.InviteCreate()
	g := guildState(ic.GuildID)
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.loaded {
		return false, nil
	}
	ki := knownInvite{Uses: ic.Uses}
	if ic.Inviter != nil {
		ki.InviterID = ic.Inviter.ID
		ki.Inviter = ic.Inviter.Username
	}
	g.invites[ic.Code] = ki
	return false, nil
}

func handleInviteDelete(evt *eventsystem.EventData) (retry bool, err error) {
	id := evt.InviteDelete()
	g := guildState(id.GuildID)
	g.mu.Lock()
	defer g.mu.Unlock()
	if old, ok := g.invites[id.Code]; ok {
		// An invite that hits its max uses is deleted at the same moment the member joins,
		// so remember it for a bit to attribute that join.
		g.deleted = append(g.deleted, deletedInvite{knownInvite: old, Code: id.Code, At: time.Now()})
		delete(g.invites, id.Code)
	}
	return false, nil
}

func handleMemberAdd(evt *eventsystem.EventData) (retry bool, err error) {
	ma := evt.GuildMemberAdd()
	conf, err := cachedConfig(ma.GuildID)
	if err != nil {
		return true, errors.WithStackIf(err)
	}
	if !conf.Enabled {
		return false, nil
	}

	info := detectJoin(ma.GuildID, ma.User)
	storeJoin(ma.GuildID, ma.User.ID, info)

	if conf.LogChannel != 0 {
		count := ""
		if info.InviterID != 0 && info.Type == JoinInvite {
			if s, err := inviterStats(ma.GuildID, info.InviterID, conf.FakeHours); err == nil {
				count = fmt.Sprintf(" and now has **%d** invites", s.Real)
			}
		}
		var line string
		switch info.Type {
		case JoinInvite:
			line = fmt.Sprintf("<@%d> joined using %s%s.", ma.User.ID, info.Describe(), count)
		case JoinVanity:
			line = fmt.Sprintf("<@%d> joined using the vanity invite.", ma.User.ID)
		case JoinOAuth:
			line = fmt.Sprintf("<@%d> was added through %s.", ma.User.ID, info.Describe())
		default:
			line = fmt.Sprintf("<@%d> joined, I couldn't figure out how.", ma.User.ID)
		}
		send(conf.LogChannel, line)
	}
	return false, nil
}

func handleMemberRemove(evt *eventsystem.EventData) (retry bool, err error) {
	mr := evt.GuildMemberRemove()
	conf, err := cachedConfig(mr.GuildID)
	if err != nil {
		return true, errors.WithStackIf(err)
	}
	if !conf.Enabled {
		return false, nil
	}

	var inviterID int64
	var code string
	var jt int
	row := common.PQ.QueryRow(`UPDATE invitetracker_joins SET left_at = now()
		WHERE id = (SELECT id FROM invitetracker_joins WHERE guild_id = $1 AND user_id = $2 AND left_at IS NULL ORDER BY joined_at DESC LIMIT 1)
		RETURNING inviter_id, code, join_type`, mr.GuildID, mr.User.ID)
	found := row.Scan(&inviterID, &code, &jt) == nil

	if conf.LogChannel == 0 {
		return false, nil
	}
	name := mr.User.String()
	var line string
	switch {
	case !found:
		line = fmt.Sprintf("**%s** left. I don't know how they joined.", name)
	case JoinType(jt) == JoinVanity:
		line = fmt.Sprintf("**%s** left. They joined using the vanity invite.", name)
	case JoinType(jt) == JoinInvite && inviterID != 0:
		s, _ := inviterStats(mr.GuildID, inviterID, conf.FakeHours)
		line = fmt.Sprintf("**%s** left. They were invited by <@%d> (`%s`), who now has **%d** invites.", name, inviterID, code, s.Real)
	case JoinType(jt) == JoinOAuth:
		line = fmt.Sprintf("**%s** left. They joined using OAuth.", name)
	default:
		line = fmt.Sprintf("**%s** left. I couldn't figure out how they joined.", name)
	}
	send(conf.LogChannel, line)
	return false, nil
}

// detectJoin compares invite use counts before and after the join.
func detectJoin(guildID int64, user *discordgo.User) *JoinInfo {
	g := guildState(guildID)
	g.mu.Lock()
	defer g.mu.Unlock()

	info := &JoinInfo{Type: JoinUnknown}
	if user.Bot {
		info.Type = JoinOAuth
		info.InviterID = botAdder(guildID, user.ID)
		return info
	}

	if !g.loaded {
		// first join since startup/enable with no snapshot: load one for next time
		g.mu.Unlock()
		g.refresh(guildID)
		g.mu.Lock()
		return info
	}

	now, vanity, err := fetchInvites(guildID)
	if err != nil {
		logger.WithError(err).WithField("guild", guildID).Warn("invitetracker: failed fetching invites on join")
		return info
	}

	var used []string
	for code, inv := range now {
		if old, ok := g.invites[code]; (ok && inv.Uses > old.Uses) || (!ok && inv.Uses > 0) {
			used = append(used, code)
		}
	}

	// keep recently deleted invites for 15 seconds
	recent := g.deleted[:0]
	for _, d := range g.deleted {
		if time.Since(d.At) < 15*time.Second {
			recent = append(recent, d)
		}
	}
	g.deleted = recent

	switch {
	case len(used) == 1:
		inv := now[used[0]]
		info.Type, info.Code, info.InviterID, info.Inviter = JoinInvite, used[0], inv.InviterID, inv.Inviter
	case len(used) == 0 && vanity > g.vanityUses:
		info.Type = JoinVanity
	case len(used) == 0 && len(g.deleted) == 1:
		d := g.deleted[0]
		info.Type, info.Code, info.InviterID, info.Inviter = JoinInvite, d.Code, d.InviterID, d.Inviter
		g.deleted = nil
	}

	g.invites, g.vanityUses = now, vanity
	return info
}

// botAdder looks up who added a bot in the audit log.
func botAdder(guildID, botID int64) int64 {
	al, err := common.BotSession.GuildAuditLog(guildID, 0, 0, discordgo.AuditLogActionBotAdd, 10)
	if err != nil || al == nil {
		return 0
	}
	for _, e := range al.AuditLogEntries {
		if e.TargetID == botID {
			return e.UserID
		}
	}
	return 0
}

func storeJoin(guildID, userID int64, info *JoinInfo) {
	_, err := common.PQ.Exec(`INSERT INTO invitetracker_joins (guild_id, user_id, inviter_id, code, join_type, joined_at) VALUES ($1, $2, $3, $4, $5, now())`,
		guildID, userID, info.InviterID, info.Code, int(info.Type))
	if err != nil {
		logger.WithError(err).WithField("guild", guildID).Error("invitetracker: failed storing join")
	}

	b, _ := json.Marshal(info)
	_ = common.RedisPool.Do(radix.FlatCmd(nil, "SET", joinInfoKey(guildID, userID), b, "EX", 3600))
}

func send(channelID int64, content string) {
	_, err := common.BotSession.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Content:         content,
		AllowedMentions: discordgo.AllowedMentions{Parse: []discordgo.AllowedMentionType{}},
	})
	if err != nil {
		logger.WithError(err).WithField("channel", channelID).Warn("invitetracker: failed sending log message")
	}
}

// ---- stats ----

type Stats struct {
	Real, Left, Fake int
}

// inviterStats counts each invited member once (their latest join).
func inviterStats(guildID, inviterID int64, fakeHours int) (Stats, error) {
	var s Stats
	err := common.PQ.QueryRow(`SELECT
		COUNT(*) FILTER (WHERE left_at IS NULL),
		COUNT(*) FILTER (WHERE left_at IS NOT NULL AND left_at - joined_at >= make_interval(hours => $3)),
		COUNT(*) FILTER (WHERE left_at IS NOT NULL AND left_at - joined_at < make_interval(hours => $3))
		FROM (SELECT DISTINCT ON (user_id) joined_at, left_at FROM invitetracker_joins
			WHERE guild_id = $1 AND inviter_id = $2 AND join_type = 1 ORDER BY user_id, joined_at DESC) t`,
		guildID, inviterID, fakeHours).Scan(&s.Real, &s.Left, &s.Fake)
	return s, err
}

type leaderboardEntry struct {
	InviterID int64
	Stats
}

func leaderboard(guildID int64, fakeHours, limit int) ([]leaderboardEntry, error) {
	rows, err := common.PQ.Query(`SELECT inviter_id,
		COUNT(*) FILTER (WHERE left_at IS NULL) AS real,
		COUNT(*) FILTER (WHERE left_at IS NOT NULL AND left_at - joined_at >= make_interval(hours => $2)),
		COUNT(*) FILTER (WHERE left_at IS NOT NULL AND left_at - joined_at < make_interval(hours => $2))
		FROM (SELECT DISTINCT ON (inviter_id, user_id) inviter_id, joined_at, left_at FROM invitetracker_joins
			WHERE guild_id = $1 AND join_type = 1 AND inviter_id != 0 ORDER BY inviter_id, user_id, joined_at DESC) t
		GROUP BY inviter_id ORDER BY real DESC LIMIT $3`, guildID, fakeHours, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []leaderboardEntry
	for rows.Next() {
		var e leaderboardEntry
		if err := rows.Scan(&e.InviterID, &e.Real, &e.Left, &e.Fake); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
