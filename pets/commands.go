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

	server := []*commands.YAGCommand{cmdServerShow}
	own := []*commands.YAGCommand{cmdShow, cmdAdopt, cmdRename, cmdColor, cmdWear, cmdRelease, cmdRenameFor}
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
func colorList() string { return list(furColors, func(c Color) string { return c.Name }) }
func itemList() string {
	return list(items, func(i Item) string { return i.Name + " (" + strings.ToLower(i.Stage.String()) + ")" })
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
func change(data *dcmd.Data, ownerID int64, f func(p *Pet) (string, error)) (any, error) {
	guildID, now := data.GuildData.GS.ID, time.Now()
	conf, err := GetConfig(guildID)
	if err != nil {
		return nil, err
	}
	if !conf.Personal {
		return off(), nil
	}
	news := ""
	p, err := withPet(guildID, ownerID, conf, now, func(_ *sql.Tx, p *Pet) (err error) {
		news, err = f(p)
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

func rename(name string) func(p *Pet) (string, error) {
	return func(p *Pet) (string, error) {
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
			return reply("Which color?", "**Pick one:** "+colorList()+commands.RowGap+"**Like this:** `mypet color purple`"), nil
		}
		return change(data, data.Author.ID, func(p *Pet) (string, error) {
			p.Color = c.Key
			return "**" + p.Name + "** is " + strings.ToLower(c.Name) + " now. Fancy!", nil
		})
	},
}

var cmdWear = &commands.YAGCommand{
	Name:        "Wear",
	Description: "Dresses up your pet, there's something new with every stage",
	Arguments:   []*dcmd.ArgDef{{Name: "Item", Type: dcmd.String, Choices: choices(append([]Item{{Key: "nothing", Name: "Nothing"}}, items...), func(i Item) (string, string) { return i.Name, i.Key })}},
	RunFunc: func(data *dcmd.Data) (any, error) {
		text := strings.TrimSpace(data.Args[0].Str())
		it := itemByKey(text)
		nothing := strings.EqualFold(text, "nothing") || strings.EqualFold(text, "none")
		if it == nil && !nothing {
			return reply("What should it wear?", "**Pick one:** "+itemList()+", Nothing"+commands.RowGap+"**Like this:** `mypet wear scarf`"), nil
		}
		return change(data, data.Author.ID, func(p *Pet) (string, error) {
			if nothing {
				p.Item = ""
				return "**" + p.Name + "** goes natural today.", nil
			}
			if p.Stage() < it.Stage {
				return "", refusal(fmt.Sprintf("%s is too small for that. The %s fits once it's a%s %s.", p.Name, strings.ToLower(it.Name),
					map[bool]string{true: "n"}[it.Stage == Adult], strings.ToLower(it.Stage.String())))
			}
			p.Item = it.Key
			return "**" + p.Name + "** looks amazing!", nil
		})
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
		return reply("Goodbye, "+p.Name+"!", "It moved to a big meadow with a lot of friends and a bowl that is never empty."), nil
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
