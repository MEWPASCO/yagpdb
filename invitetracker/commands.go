package invitetracker

import (
	"fmt"
	"strings"

	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/lib/dcmd"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

var _ commands.CommandProvider = (*Plugin)(nil)

func (p *Plugin) AddCommands() {
	commands.AddRootCommands(p, cmdInvites, cmdInviteLeaderboard)
}

var cmdInvites = &commands.YAGCommand{
	CmdCategory: commands.CategoryTool,
	Name:        "Invites",
	Description: "Shows how many members someone invited (still here / left / fake)",
	Arguments: []*dcmd.ArgDef{
		{Name: "User", Type: dcmd.UserID, Default: int64(0)},
	},
	DefaultEnabled:      true,
	SlashCommandEnabled: true,
	RunFunc: func(data *dcmd.Data) (any, error) {
		conf, err := cachedConfig(data.GuildData.GS.ID)
		if err != nil {
			return nil, err
		}
		if !conf.Enabled {
			return "The invite tracker is turned off on this server.", nil
		}
		target := data.Args[0].Int64()
		if target == 0 {
			target = data.Author.ID
		}
		s, err := inviterStats(data.GuildData.GS.ID, target, conf.FakeHours)
		if err != nil {
			return nil, err
		}
		return &discordgo.MessageEmbed{Title: "✉️\u2002Invites", Description: strings.Join([]string{
			fmt.Sprintf("**Member:** <@%d>", target),
			fmt.Sprintf("**Still here:** %d\n**Left again:** %d\n**Fake:** %d", s.Real, s.Left, s.Fake),
			fmt.Sprintf("-# Fake means they left within %d hours", conf.FakeHours),
		}, commands.RowGap)}, nil
	},
}

var cmdInviteLeaderboard = &commands.YAGCommand{
	CmdCategory:         commands.CategoryTool,
	Name:                "InviteLeaderboard",
	Aliases:             []string{"topinvites", "invitelb"},
	Description:         "Top 10 inviters by members still in the server",
	DefaultEnabled:      true,
	SlashCommandEnabled: true,
	RunFunc: func(data *dcmd.Data) (any, error) {
		conf, err := cachedConfig(data.GuildData.GS.ID)
		if err != nil {
			return nil, err
		}
		if !conf.Enabled {
			return "The invite tracker is turned off on this server.", nil
		}
		entries, err := leaderboard(data.GuildData.GS.ID, conf.FakeHours, 10)
		if err != nil {
			return nil, err
		}
		if len(entries) == 0 {
			return "No tracked invites yet.", nil
		}
		var b strings.Builder
		for i, e := range entries {
			fmt.Fprintf(&b, "**%d.** <@%d>: **%d**\n-# %d left again, %d fake\n", i+1, e.InviterID, e.Real, e.Left, e.Fake)
		}
		return &discordgo.MessageEmbed{Title: "✉️\u2002Best inviters", Description: strings.TrimSpace(b.String())}, nil
	},
}
