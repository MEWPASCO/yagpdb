package pets

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/common"
	prfx "github.com/botlabs-gg/yagpdb/v2/common/prefix"
	"github.com/botlabs-gg/yagpdb/v2/lib/dcmd"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

// The guide is a post that stays in the channel. Picking a topic opens its page only for the one who
// clicked, so everybody can read at their own speed. «...» is a command, with the prefix.

type page struct{ emoji, title, short, text string }

const guideIntro = `Everybody can have a little pet here. It starts as an egg, grows up with you, and **it never dies**. If you are away for a while it only gets hungry and misses you.

**Get your egg:** press **Get my egg** below, or «mypet adopt»
It asks you for a name. What hatches is a surprise!

**See your pet:** «mypet»
The buttons under it do the most important things.

**Want to know more?** Pick a topic below. Only you can see it.`

var guidePages = []page{
	{"🥚", "Your first pet", "How to get your egg", `**Get your egg:** «mypet adopt»
Press the button, then it asks you for a name. No idea? Leave it empty and you get one. Everything else is a surprise!

**See it:** «mypet»

**Another name:** «mypet rename» and your idea behind it. Every name is there only once, so nobody mixes them up.

-# You can adopt when you have no pet, once every 7 days. More pets come from wild eggs and from two parents.`},
	{"🐣", "Hatching", "How long an egg takes", `An egg takes **8 to 24 hours**, and nobody knows exactly how long.

**Look at it now and then:** it gives you hints. First it's quiet, then it wobbles, then something is tapping, and then it wobbles like crazy!

**Make it faster:** press **Keep warm**, once an hour. Your friends can do that too. Chatting on the server warms it as well.

**You get a ping** when it hatches and when it grows up, between 9 and 22 o'clock. The message with your pet changes on its own.`},
	{"🎲", "What can hatch", "Animals, colors, patterns and shiny pets", `**Animals:** dog, cat, wolf, fox, bunny, dragon and penguin
**To unlock:** duck, owl, axolotl, robot and unicorn

**Colors:** 11 normal ones, and sometimes a rare one

**Patterns:** spots, stripes, socks, a mask, a star or a heart. About 1 of 5 has one.

**Shiny:** it sparkles! Only about 1 of 100.`},
	{"🎭", "Characters", "Lazy, brave, cheeky or shy", `Every pet has its own character. You see it once it hatched.

**Lazy:** gets hungry more slowly
**Brave:** brings 5 more coins from every walk
**Cheeky:** earns 2 more coins when you play, and gets into trouble more often
**Shy:** gets much happier from cuddles

It also changes what your pet says.`},
	{"🍖", "Food and mood", "Feed, play and cuddle", `«mypet feed» Fills the bowl, every 4 hours
«mypet play» Makes it happy, every 3 hours
«mypet cuddle» Makes it a bit happier, every hour

You get a few coins every time.

**Chatting feeds it too,** a little bit for every active minute, up to an hour a day. If you're here a lot, it looks after itself.

A full bowl lasts about 5 days. **Your pet never dies.** If nobody comes, it gets hungry and sad and stops growing until you're back.

**What the picture shows:** 💜 a heart is happy, 🍖 a food bubble is hungry, 💔 a broken heart is lonely, and zzz is asleep. The line **Feeling** says it in words too.

**At night** pets sleep, from 23 to 7. Feeding still works.`},
	{"🌱", "Growing up", "The ages of a pet", `**Baby:** right after hatching
**Kid:** after 3 good days, it can move into the room
**Teen:** after 10 good days, it can live in the snowy forest
**Adult:** after 30 good days, now it can have eggs
**Legend:** after 100 good days

A good day is one on which it's not very hungry or sad.

**Chatting helps:** 5 active minutes on a day make your pet 3 hours older. Only one message a minute counts, so spamming brings nothing.

**You get a ping** every time it reaches a new age.`},
	{"🌿", "Wild eggs", "Eggs that show up in the channel", `Sometimes a wild egg lies in the pet channel. Nobody knows when!

**The first one who clicks takes it home,** and after 3 hours it's gone. You need room for it: all your adopted and found pets have to be adults, and your stable needs a free place.

**Why they are great:** patterns, rare colors and shiny pets are more likely, and even animals you didn't unlock yet can be inside.`},
	{"🏡", "More than one pet", "The stable", `**One pet is at home.** That's the one you feed, walk and play with.
**Up to 4 others sleep in the stable.** Time stands still for them: they don't get hungry, and they don't grow. Only eggs keep going.

«mypet stable» Shows who is there
«mypet stable» and a name: brings that one home, the other one goes to sleep

**Shared by all your pets:** coins, clothes, places, tricks, goals and the collection
**Every pet has its own:** age, color, pattern, character and family

**Say goodbye forever:** «mypet release». It asks you first.`},
	{"💞", "Friends and visits", "What you can do together", `«mypet visit @friend» Your pet visits a friend, every 12 hours. Both pets get happier, and you both get 5 coins.

**Help a friend:** «mypet feed @friend»
Playing and cuddling work too, and you get the coins for it.

**Best friend:** that's the friend who fed, played with and cuddled the pet most often. It stands in the message of the pet, and the owner doesn't count.

**See the pet of somebody:** «mypet @friend»`},
	{"🪺", "Eggs with two parents", "How two pets have babies", `**1.** Both pets are adults and meet on 7 different days: «mypet visit @friend»
**2.** You ask: «nest egg @friend»
**3.** Your friend clicks yes, and **each of you gets an egg**
**4.** After 3 days it's ready: bring it home with «mypet stable» and its name

The next one is possible after 30 days.

**How many days do we have?** «nest»`},
	{"🧬", "What babies inherit", "Colors, patterns and the family", `**Animal:** one of the parents, and rarely a surprise
**Color:** from one of the parents, or both colors mixed
**Pattern:** often from a parent that has one, and sometimes a new one
**Shiny:** a lot more likely with shiny parents

**The family of your pet:** «nest» shows parents and grandparents. If you changed its color, you can also get the color from birth back there.`},
	{"📚", "The collection", "How it works and how to fill it", `«nest collection» shows all 12 animals. The ones you never had are only a shadow.

**Every animal has 8 places:** the animal itself, 6 patterns and shiny. That's 96 in total.

**How to fill it:** a place is yours as soon as such a pet hatches for you, from any egg. It stays yours, even if you let the pet go.

**The dots under an animal, from left to right:** spots, stripes, socks, mask, star, heart, and the golden one is shiny.

**Look at the one of a friend:** «nest collection @friend»`},
	{"🪙", "Coins", "Where they come from", `**Every day:** «mypet daily» and «mypet quests»
**Looking after pets:** 1 to 3 coins every time
**Walks:** the longer, the more
**Games:** fishing, digging and races
**Visits:** 5 coins for both of you
**Chatting:** 1 coin for 10 active minutes, up to an hour a day

**What for?** Clothes, places, furniture and potions: «mypet shop»`},
	{"🎁", "Daily gift and quests", "Something new every day", `«mypet daily» A gift every day. The more days in a row, the more coins, from 12 up to 30. Every 7th day has a potion.

«mypet quests» Three small tasks, the same for everybody. Each one brings 10 coins, and all three together 15 more and a potion.

Both start again at midnight.`},
	{"🐾", "Walks", "What your pet brings home", `«mypet walk» Your pet is outside for 2 to 5 hours, and then it rests for 5 hours.

**It always brings coins.** Often it also finds something for your album, and with luck a present or a rare color.

**Longer walks bring more.**

While it's outside, you can't feed it or play with it. It doesn't go out at night or when it's hungry.

**Everything you found:** «mypet album»`},
	{"🎣", "Fishing and digging", "Two little games", `«mypet fish» Every hour
There are 12 kinds of fish. The rare ones bring up to 40 coins. And there is an old boot.

«mypet dig» Every 6 hours
Nine spots, three tries, one treasure with 40 coins. There are also coins, a find for your album, and a worm.`},
	{"🎓", "Tricks", "What your pet can learn", `«mypet trick» Trains the next trick, every 2 hours. Every trick needs a few tries.
«mypet trick fly» Shows one it knows

**In this order:** sit, high five, roll over, dance, backflip, moonwalk, vanish, fly

All your pets know the tricks you learned.`},
	{"🏁", "Races", "Everybody against everybody", `«mypet race» Starts a race. The others have 90 seconds to press **Join**, up to 6 pets can run.

It's free, and **everybody gets coins:** 15 for the winner, then 8, 4 and 2. If there are not enough of you, strangers run too.

Happy pets are a tiny bit faster. You can run once an hour.

-# The result is hidden, so watch the race first!`},
	{"🎀", "Clothes and colors", "How your pet looks", `«mypet wear» Shows your clothes
«mypet wear bow» Puts one on
«mypet color» Shows your colors
«mypet color purple» Changes it

**With the age:** bow, scarf, glasses, party hat and crown
**In the shop:** flower, top hat, wizard hat and halo
**For goals:** chef hat, cap, headphones, star, medal and more

Rare colors come from walks, eggs and goals.`},
	{"🏖️", "Places and furniture", "Where your pet lives", `«mypet place» Shows your places
«mypet place beach» Moves there

**With the age:** garden, room and snowy forest
**In the shop:** beach and moon
**For goals:** crystal cave, under the sea, stage and castle in the clouds

**Furniture** from the shop stands in the room: ball, cushion, poster, plant, fairy lights, aquarium and game console.`},
	{"🧪", "Shop and potions", "How to buy and what potions do", `«mypet shop» Shows everything
«mypet shop beach» Buys something

**Potions** last 3 hours: «mypet potion giant»
**Giant:** really, really big
**Upside down:** it stands on its head
**Ghost:** you can look through it
**Rainbow:** all colors at once
**Clone:** suddenly there are three
**Disco:** it brings its own disco ball

Around Christmas, Easter and Halloween the shop has more.`},
	{"🌠", "Surprises and moments", "Things that just happen", `**Surprises** show up in the pet channel when people chat: a shooting star, a golden mouse, a sleeping wizard. The first click gets it! They come 4 to 12 hours apart, and sometimes it's a wild egg.

**Special moments** are only yours. Every few days something happens when you look at your pet with «mypet». Maybe it has the hiccups, or it fell into a bucket of paint.`},
	{"🏆", "Goals and titles", "What you can unlock", `«mypet goals» Shows every goal and what you get for it

**Some of the best ones**
Go on 20 visits: duck
Raise an adult: owl
Catch every fish: axolotl
Win 20 races: robot
Get your gift 30 days in a row: unicorn

Every goal is also a **title** for your pet, pick one in the menu there. And four goals are secret.`},
	{"👑", "Legends", "What happens after 100 good days", `A legend has wings, a glow and a gem, different for every animal.

**Walks:** 15 more coins every time, and three things only legends can find

**Blessing:** «mypet bless @friend», about once a day
The pet of your friend is full, happy and grows a bit, and your friend gets 10 coins.

**Only for legends:** the castle in the clouds and the laurel wreath`},
	{"🐺", "The server pet", "The one that belongs to everybody", `«pet» shows the pet of our server. It lives from chatting: when it's quiet here, it gets hungry.

**Everybody can help:** «pet feed», «pet play», «pet cuddle»

«pet garden» All our pets in one picture
«pets» The ones that grew up the most`},
}

// alone is the last page if there is no server pet.
var alone = page{"🌳", "All our pets", "Everybody together", `«pet garden» All our pets in one picture
«pets» The ones that grew up the most`}

func pagesFor(serverPet bool) []page {
	if serverPet {
		return guidePages
	}
	return append(slices.Clone(guidePages[:len(guidePages)-1]), alone)
}

func guideFill(text, prefix string) string {
	return strings.NewReplacer("«", "`"+prefix, "»", "`").Replace(text)
}

func guideMenu(id string, at int, all []page) discordgo.ActionsRow {
	options := make([]discordgo.SelectMenuOption, len(all))
	for i, p := range all {
		options[i] = discordgo.SelectMenuOption{Label: p.title, Value: strconv.Itoa(i), Description: p.short, Emoji: &discordgo.ComponentEmoji{Name: p.emoji}, Default: i == at}
	}
	return discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{
		discordgo.SelectMenu{MenuType: discordgo.StringSelectMenu, CustomID: buttonPrefix + id + ":0", Placeholder: "What do you want to know?", Options: options},
	}}
}

func guideCard(prefix string, all []page) *card {
	return &card{
		Embed: reply("🐾\u2002How pets work", guideFill(guideIntro, prefix)),
		Buttons: []discordgo.TopLevelComponent{guideMenu("guide", -1, all), discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{
			adoptButton(), button("Start reading", "📖", buttonPrefix+"read:0"),
			button("Quests", "📜", buttonPrefix+"quests:0"), button("Goals", "🏆", buttonPrefix+"goals:0"), button("Shop", "🛍️", buttonPrefix+"shop:0"),
		}}},
	}
}

func guidePage(n int, prefix string, all []page) *card {
	n = min(max(n, 0), len(all)-1)
	p := all[n]
	back, next := button("Back", "◀️", buttonPrefix+"page:"+strconv.Itoa(n-1)), button("Next", "▶️", buttonPrefix+"page:"+strconv.Itoa(n+1))
	back.Disabled, next.Disabled = n == 0, n == len(all)-1
	return &card{
		Embed:   reply(p.emoji+"\u2002"+p.title, guideFill(p.text, prefix)+commands.RowGap+fmt.Sprintf("-# Page %d of %d", n+1, len(all))),
		Buttons: []discordgo.TopLevelComponent{guideMenu("pages", n, all), discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{back, next}}},
	}
}

// openGuide is a click in the guide: a picked topic, or the number of the page.
func openGuide(guildID, n int64, picked []string) (*card, error) {
	if len(picked) > 0 {
		i, err := strconv.Atoi(picked[0])
		if err != nil {
			return nil, err
		}
		n = int64(i)
	}
	conf, err := cachedConfig(guildID)
	if err != nil {
		return nil, err
	}
	prefix, err := prfx.GetCommandPrefixRedis(guildID)
	if err != nil {
		return nil, err
	}
	return guidePage(int(n), prefix, pagesFor(conf.Enabled)), nil
}

var cmdGuide = &commands.YAGCommand{
	Name:                "Guide",
	Description:         "Staff: posts and pins the explanation of the pets here",
	RequireDiscordPerms: []int64{discordgo.PermissionManageGuild},
	RunFunc: func(data *dcmd.Data) (any, error) {
		guildID := data.GuildData.GS.ID
		conf, err := personalConfig(guildID)
		if err != nil {
			return finish(nil, err)
		}
		prefix, err := prfx.GetCommandPrefixRedis(guildID)
		if err != nil {
			return nil, err
		}
		m, err := common.BotSession.ChannelMessageSendComplex(data.ChannelID, guideCard(prefix, pagesFor(conf.Enabled)).message())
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
