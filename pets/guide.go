package pets

import (
	"strings"

	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/common"
	prfx "github.com/botlabs-gg/yagpdb/v2/common/prefix"
	"github.com/botlabs-gg/yagpdb/v2/lib/dcmd"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

// The guide is a post that stays in the channel, to be pinned. ! stands for the prefix.

const guideText = `Everybody can have a little pet here. It starts as an egg, grows up with you, and **it never dies**. If you are away for a while it only gets hungry and misses you.

🥚\u2002**Start**
` + "`!mypet adopt Luna`" + ` You pick the name, the egg picks the rest: animal, color and sometimes something special. It hatches after about 12 hours.
` + "`!mypet`" + ` Shows your pet. The buttons under it do the most important things.

🍖\u2002**Look after it**
` + "`!mypet feed`, `play`, `cuddle`" + ` Fills food and mood, and brings coins. Add a name like ` + "`@friend`" + ` to help a friend.
A full pet grows: baby, kid, teen, adult and one day a legend. Chatting helps too, but spamming doesn't.

🪙\u2002**Coins and games**
` + "`!mypet daily`" + ` A gift every day
` + "`!mypet quests`" + ` Three small tasks every day
` + "`!mypet walk`" + ` Three hours outside, it brings something home
` + "`!mypet fish`, `dig`, `race`" + ` Little games
` + "`!mypet trick`" + ` Teaches it a new trick

🎀\u2002**Make it yours**
` + "`!mypet shop`" + ` Clothes, places, furniture and potions
` + "`!mypet wear`, `place`, `color`" + ` Changes how it looks and where it lives
` + "`!mypet goals`" + ` Everything you can unlock

💞\u2002**Together**
` + "`!mypet visit @friend`" + ` Both pets get happy, and you both get coins
` + "`!nest egg @friend`" + ` Two adult pets that met on 7 days can have eggs, one for each of you
` + "`!nest`" + ` The family of your pet
` + "`!nest collection`" + ` All the animals and patterns you hatched
` + "`!pet garden`" + ` All our pets in one picture

-# One pet at a time: you can adopt the next one once yours is an adult`

func guideCard(prefix string) *card {
	return &card{
		Embed: reply("🐾\u2002How pets work", strings.NewReplacer("`!", "`"+prefix, `\u2002`, "\u2002").Replace(guideText)),
		Buttons: []discordgo.TopLevelComponent{discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{ // everybody sees their own
			button("Quests", "📜", buttonPrefix+"quests:0"), button("Goals", "🏆", buttonPrefix+"goals:0"), button("Shop", "🛍️", buttonPrefix+"shop:0"),
		}}},
	}
}

var cmdGuide = &commands.YAGCommand{
	Name:                "Guide",
	Description:         "Staff: posts and pins the explanation of all pet commands here",
	RequireDiscordPerms: []int64{discordgo.PermissionManageGuild},
	RunFunc: func(data *dcmd.Data) (any, error) {
		guildID := data.GuildData.GS.ID
		if _, err := personalConfig(guildID); err != nil {
			return finish(nil, err)
		}
		prefix, err := prfx.GetCommandPrefixRedis(guildID)
		if err != nil {
			return nil, err
		}
		m, err := common.BotSession.ChannelMessageSendComplex(data.ChannelID, guideCard(prefix).message())
		if err != nil {
			return nil, err
		}
		if err := common.BotSession.ChannelMessagePin(data.ChannelID, m.ID); err != nil {
			return reply("", "The guide is up, but I'm not allowed to pin it. Please pin it yourself."), nil
		}
		if data.TriggerType == dcmd.TriggerTypeSlashCommands {
			return "📌 The guide is up and pinned.", nil
		}
		return nil, nil
	},
}
