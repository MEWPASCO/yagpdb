package pets

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/dcmd"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/lib/dstate"
)

var _ commands.CommandProvider = (*Plugin)(nil)

func (p *Plugin) AddCommands() {
	add := func(description, name string, cmds []*commands.YAGCommand) {
		container, _ := commands.CommandSystem.Root.Sub(name)
		container.Description = description
		for _, cmd := range cmds {
			cmd.CmdCategory = commands.CategoryFun
			cmd.DefaultEnabled = true
			cmd.Plugin = p
			cmd.RunFunc = noticeOwner(cmd.RunFunc)
			commands.AddContainerCommand(container, cmd)
		}
		commands.RegisterSlashCommandsContainer(container, true, func(gs *dstate.GuildSet) ([]int64, error) { return nil, nil })
	}

	server := []*commands.YAGCommand{cmdServerShow, cmdGarden, cmdGuide}
	own := []*commands.YAGCommand{cmdShow, cmdAdopt, cmdRename, cmdColor, cmdWear, cmdPlace, cmdWalk, cmdVisit, cmdShop, cmdAlbum, cmdRelease, cmdRenameFor,
		cmdFish, cmdDig, cmdTrick, cmdPotion, cmdRace, cmdGoals, cmdQuests, cmdDaily, cmdStable, cmdBless} // 25 with feed, play and cuddle, more isn't possible
	for _, a := range actions {
		server = append(server, careCommand(a, true))
		own = append(own, careCommand(a, false))
	}
	add("The pet of this server, it lives from your chatting", "pet", server)
	add("Your own little pet", "mypet", own)
	add("Eggs with two parents, the family of your pet and your collection", "nest", []*commands.YAGCommand{cmdNest, cmdNestEgg, cmdNestDex})
	commands.AddRootCommands(p, cmdList)
}

// noticeOwner notices when somebody gets to see the own pet, then a ping about it did its job.
func noticeOwner(run dcmd.RunFunc) dcmd.RunFunc {
	return func(data *dcmd.Data) (any, error) {
		answer, err := run(data)
		if m, ok := answer.(*discordgo.MessageSend); ok && err == nil {
			if _, owner := shape(m.Components); owner != 0 && owner == data.Author.ID {
				seen(data.GuildData.GS.ID, owner)
			}
		}
		return answer, err
	}
}

func reply(title, text string) *discordgo.MessageEmbed {
	return &discordgo.MessageEmbed{Title: title, Description: text}
}

func list[T any](all []T, text func(T) string) string {
	out := make([]string, len(all))
	for i, x := range all {
		out[i] = text(x)
	}
	return strings.Join(out, ", ")
}

// choices are what slash commands offer.
func choices[T any](all []T, f func(T) (name, key string)) []*discordgo.ApplicationCommandOptionChoice {
	out := make([]*discordgo.ApplicationCommandOptionChoice, len(all))
	for i, x := range all {
		name, key := f(x)
		out[i] = &discordgo.ApplicationCommandOptionChoice{Name: name, Value: key}
	}
	return out
}

func kindList(mine things) string {
	var have, later []string
	for _, k := range kinds {
		if k.Goal == "" || mine[kindKey+k.Key] > 0 {
			have = append(have, k.Emoji+"\u2002"+k.Name)
		} else if g := goalByKey(k.Goal); g != nil {
			later = append(later, k.Emoji+"\u2002"+k.Name+": "+g.Text)
		}
	}
	text := "**Can hatch:** " + strings.Join(have, ", ")
	if len(later) > 0 {
		text += commands.RowGap + "**You can still unlock:**\n" + strings.Join(later, "\n")
	}
	return text
}

// itemList marks what a pet can use already.
func itemList(all []Item, prefix string, p *Pet, mine things) string {
	var have, later []string
	for i, it := range all {
		switch {
		case p.owns(&all[i], prefix, mine):
			have = append(have, it.Name)
		case it.Goal != "":
			later = append(later, it.Name+" (goal)")
		case it.Price > 0:
			later = append(later, it.Name+" (shop)")
		default:
			later = append(later, it.Name+" ("+strings.ToLower(it.Stage.String())+")")
		}
	}
	if len(have) == 0 {
		have = []string{"nothing yet"}
	}
	text := "**You have:** " + strings.Join(have, ", ")
	if len(later) > 0 {
		text += commands.RowGap + "**You can still get:** " + strings.Join(later, ", ")
	}
	return text
}

func colorList(mine things) string {
	var have, rare, earned []string
	for _, c := range furColors {
		if !c.Special || mine[colorKey+c.Key] > 0 {
			have = append(have, c.Name)
		} else if c.Goal != "" {
			earned = append(earned, c.Name)
		} else {
			rare = append(rare, c.Name)
		}
	}
	text := "**You have:** " + strings.Join(have, ", ")
	if len(rare) > 0 {
		text += commands.RowGap + "**Rare, from walks and lucky eggs:** " + strings.Join(rare, ", ")
	}
	if len(earned) > 0 {
		text += commands.RowGap + "**From goals and secrets:** " + strings.Join(earned, ", ")
	}
	return text
}

// ownPet loads the pet and the things of the one who asks.
func ownPet(data *dcmd.Data) (*Pet, things, error) {
	guildID := data.GuildData.GS.ID
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, nil, err
	}
	p, err := withPet(guildID, data.Author.ID, conf, time.Now(), nil)
	if errors.Is(err, errNoPet) {
		err = noPet(data.Author.ID, data.Author.ID)
	}
	if err != nil {
		return nil, nil, err
	}
	mine, err := getThings(common.PQ, guildID, data.Author.ID)
	return p, mine, err
}

// adoptCard has the button that asks for the name.
func adoptCard(mine things) *card {
	return &card{
		Embed: reply("🥚\u2002Your own pet", "Press the button and give it a name. The animal, the color and maybe something special are a surprise!"+commands.RowGap+kindList(mine)+commands.RowGap+
			"-# It starts as an egg and grows up while you chat here. You get a ping when it hatches."),
		Buttons: []discordgo.TopLevelComponent{discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{adoptButton()}}},
	}
}

const noServerPet = refusal("There is no server pet here, but you can have your own: `mypet`")

func off() any {
	return reply("Pets are turned off here", "Somebody from the staff can turn them on in the dashboard.")
}

// finish turns refusals into friendly answers.
func finish(c *card, err error) (any, error) {
	if text, ok := asRefusal(err); ok {
		return &discordgo.MessageEmbed{Description: text}, nil
	}
	if err != nil {
		return nil, err
	}
	return c.message(), nil
}

func view(data *dcmd.Data, ownerID int64) (any, error) {
	guildID, now := data.GuildData.GS.ID, time.Now()
	conf, err := GetConfig(guildID)
	if err != nil {
		return nil, err
	}
	if ownerID == 0 && !conf.Enabled && conf.Personal {
		return finish(nil, noServerPet)
	}
	if !conf.on(ownerID) {
		return off(), nil
	}
	p, err := withPet(guildID, ownerID, conf, now, nil)
	if errors.Is(err, errNoPet) {
		if ownerID == data.Author.ID {
			if err := mayAdopt(guildID, ownerID, now); err != nil {
				return finish(nil, err)
			}
			mine, err := getThings(common.PQ, guildID, ownerID)
			return adoptCard(mine).message(), err
		}
		return finish(nil, noPet(ownerID, data.Author.ID))
	}
	if err != nil {
		return nil, err
	}
	news := ""
	if local := now.In(conf.location()); ownerID == data.Author.ID && p.Stage() != Egg && !p.Walking && local.Hour() >= 3 && local.Hour() < 5 {
		news = did(guildID, ownerID, local, "night")
	}
	if news == "" && ownerID == data.Author.ID {
		if p, news, err = maybeMoment(guildID, p, conf, now); err != nil {
			return nil, err
		}
	}
	return finish(showOwn(guildID, data.Author.ID, p, conf, now, news))
}

func target(data *dcmd.Data) int64 {
	if data.Args[0].Value != nil {
		return data.Args[0].Value.(*discordgo.User).ID
	}
	return data.Author.ID
}

var userArg = []*dcmd.ArgDef{{Name: "User", Type: dcmd.User}}

var cmdServerShow = &commands.YAGCommand{
	Name:        "Show",
	Aliases:     []string{""},
	Description: "Shows the pet of this server",
	RunFunc:     func(data *dcmd.Data) (any, error) { return view(data, 0) },
}

var cmdShow = &commands.YAGCommand{
	Name:        "Show",
	Aliases:     []string{""},
	Description: "Shows your pet, or the one of somebody else",
	Arguments:   userArg,
	RunFunc:     func(data *dcmd.Data) (any, error) { return view(data, target(data)) },
}

func careCommand(a *action, server bool) *commands.YAGCommand {
	cmd := &commands.YAGCommand{
		Name:        a.Label,
		Description: a.Label + map[string]string{"play": " with"}[a.Key] + " the pet of this server",
	}
	if !server {
		cmd.Description = a.Label + map[string]string{"play": " with"}[a.Key] + " your pet, or the one of a friend"
		cmd.Arguments = userArg
	}
	cmd.RunFunc = func(data *dcmd.Data) (any, error) {
		owner := int64(0)
		if !server {
			owner = target(data)
		}
		return finish(clicked(data.GuildData.GS.ID, owner, data.Author.ID, a, time.Now()))
	}
	return cmd
}

var cmdAdopt = &commands.YAGCommand{
	Name:        "Adopt",
	Description: "Get an egg. It asks you for a name, the rest is a surprise",
	Arguments:   []*dcmd.ArgDef{{Name: "Name", Type: dcmd.String}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		guildID, now, text := data.GuildData.GS.ID, time.Now(), data.Args[0].Str()
		if strings.TrimSpace(text) != "" {
			return finish(adoptNamed(guildID, data.Author.ID, text, now))
		}
		if err := mayAdopt(guildID, data.Author.ID, now); err != nil {
			return finish(nil, err)
		}
		mine, err := getThings(common.PQ, guildID, data.Author.ID)
		return adoptCard(mine).message(), err
	},
}

func badName() any {
	return reply("That name doesn't work", "Up to 24 letters and numbers please, spaces are fine too.")
}

// change runs f on a pet and shows the result.
func change(data *dcmd.Data, ownerID int64, f func(p *Pet, mine things) (string, error), after ...func() string) (any, error) {
	guildID, now := data.GuildData.GS.ID, time.Now()
	conf, err := GetConfig(guildID)
	if err != nil {
		return nil, err
	}
	if !conf.Personal {
		return off(), nil
	}
	news := ""
	p, err := withPet(guildID, ownerID, conf, now, func(tx *sql.Tx, p *Pet) error {
		mine, err := getThings(tx, guildID, ownerID)
		if err != nil {
			return err
		}
		news, err = f(p, mine)
		return err
	})
	if errors.Is(err, errNoPet) {
		err = noPet(ownerID, data.Author.ID)
	}
	if err != nil {
		return finish(nil, err)
	}
	for _, more := range after {
		news = join(news, more())
	}
	return finish(showOwn(guildID, data.Author.ID, p, conf, now, news))
}

// retro is a secret.
func retro(guildID, userID int64, name string, now time.Time) string {
	if !strings.EqualFold(name, secretName) {
		return ""
	}
	return did(guildID, userID, now, "retro")
}

func rename(name string) func(p *Pet, _ things) (string, error) {
	return func(p *Pet, _ things) (string, error) {
		old := p.Name
		p.Name = name
		return "**" + old + "** is now called **" + name + "**.", nil
	}
}

var cmdRename = &commands.YAGCommand{
	Name:         "Rename",
	Aliases:      []string{"name"},
	Description:  "Gives your pet another name",
	RequiredArgs: 1,
	Arguments:    []*dcmd.ArgDef{{Name: "Name", Type: dcmd.String}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		name, ok := cleanName(data.Args[0].Str())
		if !ok {
			return badName(), nil
		}
		guildID, now := data.GuildData.GS.ID, time.Now()
		if err := nameIsFree(guildID, data.Author.ID, name); err != nil {
			return finish(nil, err)
		}
		return change(data, data.Author.ID, func(p *Pet, mine things) (string, error) {
			return rename(name)(p, mine)
		}, func() string { return retro(guildID, data.Author.ID, name, now) })
	},
}

var cmdRenameFor = &commands.YAGCommand{
	Name:                "RenameFor",
	Description:         "Staff: gives the pet of somebody else another name",
	RequiredArgs:        2,
	Arguments:           []*dcmd.ArgDef{{Name: "User", Type: dcmd.User}, {Name: "Name", Type: dcmd.String}},
	RequireDiscordPerms: []int64{discordgo.PermissionManageGuild, discordgo.PermissionBanMembers},
	RunFunc: func(data *dcmd.Data) (any, error) {
		name, ok := cleanName(data.Args[1].Str())
		if !ok {
			return badName(), nil
		}
		if err := nameIsFree(data.GuildData.GS.ID, target(data), name); err != nil {
			return finish(nil, err)
		}
		return change(data, target(data), rename(name))
	},
}

var cmdColor = &commands.YAGCommand{
	Name:        "Color",
	Aliases:     []string{"colour"},
	Description: "Changes the color of your pet",
	Arguments:   []*dcmd.ArgDef{{Name: "Color", Type: dcmd.String, Choices: choices(furColors, func(c Color) (string, string) { return c.Name, c.Key })}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		c := colorByKey(strings.TrimSpace(data.Args[0].Str()))
		if c == nil {
			_, mine, err := ownPet(data)
			if err != nil {
				return finish(nil, err)
			}
			return reply("Which color?", colorList(mine)+commands.RowGap+"**Like this:** `mypet color purple`"), nil
		}
		return change(data, data.Author.ID, func(p *Pet, mine things) (string, error) {
			if !p.ownsColor(c, mine) {
				if g := goalByKey(c.Goal); g != nil {
					return "", refusal("**" + c.Name + "** " + g.how())
				}
				return "", refusal("**" + c.Name + "** is a rare color. Pets find it on walks, or hatch with it.")
			}
			p.Color = c.Key
			return "**" + p.Name + "** is " + strings.ToLower(c.Name) + " now. Fancy!", nil
		})
	},
}

var cmdWear = &commands.YAGCommand{
	Name:        "Wear",
	Description: "Dresses up your pet, there's something new with every stage",
	Arguments:   []*dcmd.ArgDef{{Name: "Item", Type: dcmd.String, Choices: choices(append([]Item{{Key: "nothing", Name: "Nothing"}}, items...), itemChoice)}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		text := strings.TrimSpace(data.Args[0].Str())
		it := itemByKey(text)
		nothing := strings.EqualFold(text, "nothing") || strings.EqualFold(text, "none")
		if it == nil && !nothing {
			p, mine, err := ownPet(data)
			if err != nil {
				return finish(nil, err)
			}
			return reply("What should it wear?", itemList(items, itemKey, p, mine)+commands.RowGap+"**Like this:** `mypet wear bow` or `mypet wear nothing`"), nil
		}
		return change(data, data.Author.ID, func(p *Pet, mine things) (string, error) {
			if nothing {
				p.Item = ""
				return "**" + p.Name + "** goes natural today.", nil
			}
			if !p.owns(it, itemKey, mine) {
				return "", p.missing(it)
			}
			p.Item = it.Key
			return "**" + p.Name + "** looks amazing!", nil
		})
	},
}

func itemChoice(i Item) (string, string) { return i.Name, i.Key }

// missing says how to get something.
func (p *Pet) missing(it *Item) refusal {
	if g := goalByKey(it.Goal); g != nil {
		return refusal("**" + it.Name + "** " + g.how())
	}
	if it.Price == 0 {
		return refusal(fmt.Sprintf("%s is too small for that. **%s** comes once it's a%s %s.", p.Name, it.Name,
			map[bool]string{true: "n"}[it.Stage == Adult], strings.ToLower(it.Stage.String())))
	}
	when := ""
	if it.Season != always {
		when = map[season]string{christmas: " around Christmas", halloween: " around Halloween", easter: " around Easter"}[it.Season]
	}
	return refusal(fmt.Sprintf("**%s** is in the shop%s for %s: `mypet buy %s`", it.Name, when, coins(it.Price), it.Key))
}

var cmdPlace = &commands.YAGCommand{
	Name:        "Place",
	Aliases:     []string{"home"},
	Description: "Moves your pet to another place, for example the room",
	Arguments:   []*dcmd.ArgDef{{Name: "Place", Type: dcmd.String, Choices: choices(places, itemChoice)}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		it := placeByKey(data.Args[0].Str())
		if it == nil {
			p, mine, err := ownPet(data)
			if err != nil {
				return finish(nil, err)
			}
			return reply("Where should it live?", itemList(places, placeKey, p, mine)+commands.RowGap+"**Like this:** `mypet place room`"), nil
		}
		return change(data, data.Author.ID, func(p *Pet, mine things) (string, error) {
			if !p.owns(it, placeKey, mine) {
				return "", p.missing(it)
			}
			p.Place = it.Key
			return "**" + p.Name + "** moved: " + it.Name + ". Cozy!", nil
		})
	},
}

var cmdWalk = &commands.YAGCommand{
	Name:        "Walk",
	Description: "Sends your pet on a walk for 2 to 5 hours, it brings something home",
	RunFunc: func(data *dcmd.Data) (any, error) {
		return finish(startWalk(data.GuildData.GS.ID, data.Author.ID, data.Author.ID, time.Now()))
	},
}

var cmdVisit = &commands.YAGCommand{
	Name:         "Visit",
	Description:  "Your pet visits the one of a friend",
	RequiredArgs: 1,
	Arguments:    userArg,
	RunFunc: func(data *dcmd.Data) (any, error) {
		return finish(visit(data.GuildData.GS.ID, data.Author.ID, target(data), time.Now()))
	},
}

var cmdShop = &commands.YAGCommand{
	Name:        "Shop",
	Description: "Clothes, places, furniture and potions for coins. Name something to buy it",
	Aliases:     []string{"buy"},
	Arguments:   []*dcmd.ArgDef{{Name: "Thing", Type: dcmd.String}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		guildID, now := data.GuildData.GS.ID, time.Now()
		if strings.TrimSpace(data.Args[0].Str()) == "" {
			return finish(openShop(guildID, data.Author.ID, now, ""))
		}
		news, err := buy(guildID, data.Author.ID, data.Args[0].Str(), now)
		if err != nil {
			return finish(nil, err)
		}
		return finish(openShop(guildID, data.Author.ID, now, news))
	},
}

var cmdAlbum = &commands.YAGCommand{
	Name:        "Album",
	Description: "Shows everything you collected, or somebody else",
	Arguments:   userArg,
	RunFunc: func(data *dcmd.Data) (any, error) {
		if _, err := personalConfig(data.GuildData.GS.ID); err != nil {
			return finish(nil, err)
		}
		who := data.Author
		if data.Args[0].Value != nil {
			who = data.Args[0].Value.(*discordgo.User)
		}
		mine, err := getThings(common.PQ, data.GuildData.GS.ID, who.ID)
		if err != nil {
			return nil, err
		}
		name := who.Globalname
		if name == "" {
			name = who.Username
		}
		return album(mine, name), nil
	},
}

var cmdGarden = &commands.YAGCommand{
	Name:        "Garden",
	Description: "All pets of this server in one picture",
	RunFunc: func(data *dcmd.Data) (any, error) {
		return finish(gardenCard(data.GuildData.GS.ID, time.Now()))
	},
}

var cmdRelease = &commands.YAGCommand{
	Name:        "Release",
	Description: "Says goodbye to your pet forever, needs its name",
	Arguments:   []*dcmd.ArgDef{{Name: "Name", Type: dcmd.String}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		guildID := data.GuildData.GS.ID
		conf, err := GetConfig(guildID)
		if err != nil {
			return nil, err
		}
		p, err := withPet(guildID, data.Author.ID, conf, time.Now(), nil)
		if errors.Is(err, errNoPet) {
			return finish(nil, noPet(data.Author.ID, data.Author.ID))
		}
		if err != nil {
			return nil, err
		}
		if name, _ := cleanName(data.Args[0].Str()); !strings.EqualFold(name, p.Name) {
			text := "**" + p.Name + "** would be gone forever." + commands.RowGap + "**If you really want that:** `mypet release " + p.Name + "`"
			if news := did(guildID, data.Author.ID, time.Now().In(conf.location()), "almost"); news != "" {
				text += commands.RowGap + news
			}
			return reply("Are you sure?", text), nil
		}
		if err := releasePet(guildID, data.Author.ID); err != nil {
			return nil, err
		}
		return reply("Goodbye, "+p.Name+"!", "It moved to a big meadow with a lot of friends and a bowl that is never empty."+commands.RowGap+"-# Your coins and everything you collected stay with you."), nil
	},
}

const listLength = 10

var cmdList = &commands.YAGCommand{
	CmdCategory:         commands.CategoryFun,
	Name:                "Pets",
	Description:         "Shows the most grown up pets of the members",
	DefaultEnabled:      true,
	SlashCommandEnabled: true,
	RunFunc: func(data *dcmd.Data) (any, error) {
		conf, err := GetConfig(data.GuildData.GS.ID)
		if err != nil {
			return nil, err
		}
		if !conf.Personal {
			return off(), nil
		}
		pets, err := oldestPets(data.GuildData.GS.ID, listLength)
		if err != nil {
			return nil, err
		}
		if len(pets) == 0 {
			return reply("No pets yet", "Be the first one with `mypet adopt`!"), nil
		}
		rows := make([]string, len(pets))
		for i, p := range pets {
			emoji := "🥚"
			if k := kindByKey(p.Kind); k != nil && p.Stage() != Egg {
				emoji = k.Emoji
			}
			rows[i] = fmt.Sprintf("%s\u2002**%s:** %s\n-# %s", emoji, p.Name, mention(p.OwnerID), p.Stage())
		}
		return reply("🐾\u2002Our pets", strings.Join(rows, "\n")), nil
	},
}

// how is the end of a sentence about a reward.
func (g *Goal) how() string {
	if g.Secret {
		return "belongs to a secret. Nobody will tell you!"
	}
	return "can't be bought, it's for a goal: " + g.Text + "."
}

var cmdFish = &commands.YAGCommand{
	Name:        "Fish",
	Description: "Your pet goes fishing, every hour",
	RunFunc: func(data *dcmd.Data) (any, error) {
		return finish(goFishing(data.GuildData.GS.ID, data.Author.ID, time.Now()))
	},
}

var cmdDig = &commands.YAGCommand{
	Name:        "Dig",
	Description: "Nine spots, three tries: find the treasure",
	RunFunc: func(data *dcmd.Data) (any, error) {
		return finish(startDigging(data.GuildData.GS.ID, data.Author.ID, time.Now()))
	},
}

var cmdTrick = &commands.YAGCommand{
	Name:        "Trick",
	Aliases:     []string{"tricks", "train"},
	Description: "Trains your pet, or shows a trick it knows",
	Arguments:   []*dcmd.ArgDef{{Name: "Trick", Type: dcmd.String, Choices: choices(tricks, func(t Trick) (string, string) { return t.Name, t.Key })}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		guildID, now, name := data.GuildData.GS.ID, time.Now(), data.Args[0].Str()
		if strings.TrimSpace(name) == "" {
			return finish(train(guildID, data.Author.ID, now))
		}
		t := trickByKey(name)
		if t == nil {
			return reply("Which trick?", trickList()+commands.RowGap+"**Train the next one:** `mypet trick`"), nil
		}
		return finish(perform(guildID, data.Author.ID, t, now))
	},
}

var cmdPotion = &commands.YAGCommand{
	Name:        "Potion",
	Aliases:     []string{"potions", "drink"},
	Description: "Gives your pet a potion. Strange things happen for three hours",
	Arguments:   []*dcmd.ArgDef{{Name: "Potion", Type: dcmd.String, Choices: choices(potions, itemChoice)}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		it := potionByKey(data.Args[0].Str())
		if it != nil {
			return finish(drink(data.GuildData.GS.ID, data.Author.ID, it, time.Now()))
		}
		_, mine, err := ownPet(data)
		if err != nil {
			return finish(nil, err)
		}
		rows := make([]string, len(potions))
		for i, it := range potions {
			rows[i] = fmt.Sprintf("**%s:** %d", it.Name, mine[potionKey+it.Key])
		}
		return reply("🧪\u2002Your potions", strings.Join(rows, "\n")+commands.RowGap+"**Drink one:** `mypet potion giant`"+commands.RowGap+"-# From the shop, quests, goals and surprises"), nil
	},
}

var cmdRace = &commands.YAGCommand{
	Name:        "Race",
	Description: "Starts a race that everybody can join",
	RunFunc: func(data *dcmd.Data) (any, error) {
		if err := openRace(data.GuildData.GS.ID, data.ChannelID, data.Author.ID, time.Now()); err != nil {
			return finish(nil, err)
		}
		if data.TriggerType == dcmd.TriggerTypeSlashCommands {
			return "🏁 The race is open!", nil
		}
		return nil, nil
	},
}

var cmdGoals = &commands.YAGCommand{
	Name:        "Goals",
	Aliases:     []string{"titles", "title"},
	Description: "Everything you can unlock, and the titles for your pet",
	RunFunc: func(data *dcmd.Data) (any, error) {
		return finish(openGoals(data.GuildData.GS.ID, data.Author.ID, ""))
	},
}

var cmdQuests = &commands.YAGCommand{
	Name:        "Quests",
	Description: "Three small quests, new ones every day",
	RunFunc: func(data *dcmd.Data) (any, error) {
		return finish(questCard(data.GuildData.GS.ID, data.Author.ID, time.Now()))
	},
}

var cmdDaily = &commands.YAGCommand{
	Name:        "Daily",
	Description: "Your gift of today, worth more every day in a row",
	RunFunc: func(data *dcmd.Data) (any, error) {
		e, err := daily(data.GuildData.GS.ID, data.Author.ID, time.Now())
		return finish(&card{Embed: e}, err)
	},
}

var cmdStable = &commands.YAGCommand{
	Name:        "Stable",
	Aliases:     []string{"swap"},
	Description: "Your other pets. Name one to bring it home",
	Arguments:   []*dcmd.ArgDef{{Name: "Name", Type: dcmd.String}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		guildID, name := data.GuildData.GS.ID, strings.TrimSpace(data.Args[0].Str())
		if name == "" {
			return finish(stableCard(guildID, data.Author.ID, time.Now()))
		}
		return finish(swap(guildID, data.Author.ID, name, time.Now()))
	},
}

var cmdBless = &commands.YAGCommand{
	Name:         "Bless",
	Description:  "Only for legends: makes the pet of a friend full, happy and bigger",
	RequiredArgs: 1,
	Arguments:    userArg,
	RunFunc: func(data *dcmd.Data) (any, error) {
		return finish(bless(data.GuildData.GS.ID, data.Author.ID, target(data), time.Now()))
	},
}
