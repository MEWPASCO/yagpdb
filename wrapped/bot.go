package wrapped

import (
	"fmt"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/bot"
	"github.com/botlabs-gg/yagpdb/v2/bot/eventsystem"
	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/lib/dcmd"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/lib/dstate"
)

var _ bot.BotInitHandler = (*Plugin)(nil)
var _ bot.LateBotInitHandler = (*Plugin)(nil)
var _ commands.CommandProvider = (*Plugin)(nil)

func (p *Plugin) BotInit() {
	eventsystem.AddHandlerAsyncLastLegacy(p, handleMessage, eventsystem.EventMessageCreate)
}

func (p *Plugin) LateBotInit() { go runLoop() }

func handleMessage(evt *eventsystem.EventData) {
	m := evt.MessageCreate()
	if m.GuildID == 0 || !bot.IsUserMessage(m.Message) || m.Author.Bot {
		return
	}
	if err := countMessage(m.GuildID, m.Author.ID, time.Now()); err != nil {
		logger.WithError(err).WithField("guild", m.GuildID).Error("wrapped: failed counting a message")
	}
}

// Looking once a minute instead of following who joins and leaves: a restart costs a moment at most,
// and nobody gets hours for a leave the bot didn't see.
func runLoop() {
	for range time.Tick(time.Minute) {
		runOnce(time.Now())
	}
}

func runOnce(now time.Time) {
	defer func() {
		if r := recover(); r != nil {
			logger.Errorf("wrapped: panic: %v", r)
		}
	}()
	for _, shard := range bot.ReadyTracker.GetProcessShards() {
		for _, gs := range bot.State.GetShardGuilds(int64(shard)) {
			if len(gs.VoiceStates) == 0 {
				continue
			}
			if err := lookAt(gs, now); err != nil {
				logger.WithError(err).WithField("guild", gs.ID).Error("wrapped: failed counting voice")
			}
		}
	}
}

func lookAt(gs *dstate.GuildSet, now time.Time) error {
	off, err := turnedOff(gs.ID)
	if err != nil {
		return err
	}
	bots := map[int64]bool{}
	for _, vs := range gs.VoiceStates {
		// somebody we know nothing about could be a bot, the next minute is better
		if ms, err := bot.GetMember(gs.ID, vs.UserID); err != nil || ms.User.Bot {
			bots[vs.UserID] = true
		}
	}
	return look(gs.VoiceStates, gs.AfkChannelID, off, bots).save(gs.ID, now)
}

func (p *Plugin) AddCommands() { commands.AddRootCommands(p, cmdWrapped) }

const help = "**Don't count me:** `wrapped off`" + commands.RowGap +
	"**Count me again:** `wrapped on`" + commands.RowGap +
	"**Delete my numbers:** `wrapped delete`"

var cmdWrapped = &commands.YAGCommand{
	CmdCategory:         commands.CategoryFun,
	Name:                "Wrapped",
	Description:         "Your messages and voice time this year, for the recap in December",
	LongDescription:     "Only numbers are saved, never what you write or say.\n`wrapped off` stops counting you, `wrapped on` starts it again, and `wrapped delete` also deletes your numbers.",
	Arguments:           []*dcmd.ArgDef{{Name: "Option", Help: "on, off or delete", Type: dcmd.String}},
	DefaultEnabled:      true,
	SlashCommandEnabled: true,
	RunFunc: func(data *dcmd.Data) (any, error) {
		guildID, userID := data.GuildData.GS.ID, data.Author.ID
		switch strings.ToLower(strings.TrimSpace(data.Args[0].Str())) {
		case "":
			year := time.Now().In(location).Year()
			messages, voice, off, err := totals(guildID, userID, year)
			if err != nil {
				return nil, err
			}
			return overview(year, messages, voice, off), nil
		case "off", "stop":
			return reply("Okay, I'm not counting you anymore", "Your numbers so far stay. `wrapped delete` removes them, `wrapped on` starts again."), setOff(guildID, userID, true)
		case "on", "start":
			return reply("Counting you again", "See you in the recap in December!"), setOff(guildID, userID, false)
		case "delete", "remove":
			return reply("All gone", "I deleted your numbers and I'm not counting you anymore. `wrapped on` starts again from zero."), forget(guildID, userID)
		}
		return reply("I don't know that one", help), nil
	},
}

func reply(title, text string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{Title: title, Description: text}
}

func overview(year, messages, voice int, off bool) *discordgo.MessageEmbed {
	state := "The big recap comes in December. Only numbers are saved, never what you write or say."
	if off {
		state = "**I'm not counting you right now.** `wrapped on` starts it again."
	}
	return reply(fmt.Sprintf("📊\u2002Your %d so far", year), strings.Join([]string{
		fmt.Sprintf("**Messages:** %d", messages), "**Voice:** " + duration(voice), state, help}, commands.RowGap))
}

func duration(minutes int) string {
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}
	return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
}
