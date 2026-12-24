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
			commands.AddContainerCommand(container, cmd)
		}
		commands.RegisterSlashCommandsContainer(container, true, func(gs *dstate.GuildSet) ([]int64, error) { return nil, nil })
	}

	server := []*commands.YAGCommand{cmdServerShow, cmdGarden}
	own := []*commands.YAGCommand{cmdShow, cmdAdopt, cmdRename, cmdColor, cmdWear, cmdPlace, cmdWalk, cmdVisit, cmdShop, cmdBuy, cmdAlbum, cmdRelease, cmdRenameFor}
	for _, a := range actions {
		server = append(server, careCommand(a, true))
		own = append(own, careCommand(a, false))
	}
	add("The pet of this server, it lives from your chatting", "pet", server)
	add("Your own little pet", "mypet", own)
	commands.AddRootCommands(p, cmdList)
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

func kindList() string {
	return list(kinds, func(k Kind) string { return k.Emoji + "\u2002" + k.Name })
}

// itemList marks what a pet can use already.
func itemList(all []Item, prefix string, p *Pet, mine things) string {
	var have, later []string
	for i, it := range all {
		switch {
		case p.owns(&all[i], prefix, mine):
			have = append(have, it.Name)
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
	var have, rare []string
	for _, c := range furColors {
		if !c.Special || mine[colorKey+c.Key] > 0 {
			have = append(have, c.Name)
		} else {
			rare = append(rare, c.Name)
		}
	}
	text := "**You have:** " + strings.Join(have, ", ")
	if len(rare) > 0 {
		text += commands.RowGap + "**Rare, from walks and lucky eggs:** " + strings.Join(rare, ", ")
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

func howToAdopt() string {
	return "**Adopt one:** `mypet adopt fox Luna`" + commands.RowGap + "**Animals:** " + kindList() + commands.RowGap +
		"-# It starts as an egg. Feed it, play with it, and it grows up."
}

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
	if !conf.on(ownerID) {
		return off(), nil
	}
	p, err := withPet(guildID, ownerID, conf, now, nil)
	if errors.Is(err, errNoPet) {
		if ownerID == data.Author.ID {
			return reply("You don't have a pet yet", howToAdopt()), nil
		}
		return finish(nil, noPet(ownerID, data.Author.ID))
	}
	if err != nil {
		return nil, err
	}
	return finish(showOwn(guildID, p, conf, now, ""))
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
	Description: "Get a pet, for example: fox Luna",
	Arguments:   []*dcmd.ArgDef{{Name: "Animal", Type: dcmd.String, Choices: choices(kinds, func(k Kind) (string, string) { return k.Name, k.Key })}, {Name: "Name", Type: dcmd.String}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		guildID, now := data.GuildData.GS.ID, time.Now()
		conf, err := GetConfig(guildID)
		if err != nil {
			return nil, err
		}
		if !conf.Personal {
			return off(), nil
		}
		if data.Args[0].Value == nil || data.Args[1].Value == nil {
			return reply("Which pet would you like?", howToAdopt()), nil
		}
		kind := kindByKey(strings.TrimSpace(data.Args[0].Str()))
		if kind == nil {
			return reply("I don't know that animal", howToAdopt()), nil
		}
		name, ok := cleanName(data.Args[1].Str())
		if !ok {
			return badName(), nil
		}

		p := newPet(data.Author.ID, name, kind.Key, kind.Color, now)
		added, err := p.insert(common.PQ, guildID)
		if err != nil {
			return nil, err
		}
		if !added {
			return reply("You already have a pet", "It would be jealous! See it with `mypet`."), nil
		}
		return finish(show(guildID, p, conf, now, "🎉 "+mention(p.OwnerID)+" adopted **"+name+"**! For now it's an egg."))
	},
}

func badName() any {
	return reply("That name doesn't work", "Up to 24 letters and numbers please, spaces are fine too.")
}

// change runs f on a pet and shows the result.
func change(data *dcmd.Data, ownerID int64, f func(p *Pet, mine things) (string, error)) (any, error) {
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
	return finish(showOwn(guildID, p, conf, now, news))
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
		return change(data, data.Author.ID, rename(name))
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
	Description: "Sends your pet on a walk for an hour, it brings something home",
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
	Description: "Clothes, places and furniture for coins",
	RunFunc: func(data *dcmd.Data) (any, error) {
		return finish(openShop(data.GuildData.GS.ID, data.Author.ID, time.Now(), ""))
	},
}

var cmdBuy = &commands.YAGCommand{
	Name:         "Buy",
	Description:  "Buys something from the shop, for example: flower",
	RequiredArgs: 1,
	Arguments:    []*dcmd.ArgDef{{Name: "Thing", Type: dcmd.String}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		guildID, now := data.GuildData.GS.ID, time.Now()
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
			return reply("Are you sure?", "**"+p.Name+"** would be gone forever."+commands.RowGap+"**If you really want that:** `mypet release "+p.Name+"`"), nil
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
			return reply("No pets yet", "Be the first one!"+commands.RowGap+howToAdopt()), nil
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
