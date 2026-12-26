package birthdays

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/bot/paginatedmessages"
	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/lib/dcmd"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/lib/dstate"
)

var _ commands.CommandProvider = (*Plugin)(nil)

const howTo = "**With a year:** `birthday set 24 March 1999`" + commands.RowGap +
	"**Without:** `birthday set 24 March`" + commands.RowGap +
	"**Forget it again:** `birthday remove`"

func (p *Plugin) AddCommands() {
	container, _ := commands.CommandSystem.Root.Sub("birthday", "bday")
	container.Description = "Save your birthday and get celebrated"

	for _, cmd := range []*commands.YAGCommand{cmdShow, cmdSet, cmdRemove, cmdYear, cmdSetFor, cmdRemoveFor} {
		cmd.Plugin = p
		commands.AddContainerCommand(container, cmd)
	}
	commands.RegisterSlashCommandsContainer(container, true, func(gs *dstate.GuildSet) ([]int64, error) { return nil, nil })

	commands.AddRootCommands(p, cmdList)
}

func reply(title, text string, u *discordgo.User) *discordgo.MessageEmbed {
	e := &discordgo.MessageEmbed{Title: title, Description: text}
	if u != nil {
		e.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: u.AvatarURL("256")}
	}
	return e
}

// load returns the settings and the time on this server, or an answer if birthdays are off.
func load(data *dcmd.Data) (conf *Config, now time.Time, off any, err error) {
	conf, err = GetConfig(data.GuildData.GS.ID)
	if err != nil {
		return nil, now, nil, err
	}
	if !conf.Enabled {
		return nil, now, reply("Birthdays are turned off here", "Somebody from the staff can turn them on in the dashboard.", nil), nil
	}
	return conf, time.Now().In(conf.location()), nil, nil
}

func countdown(b Birthday, now time.Time) string {
	day, _ := b.next(now)
	switch n := daysUntil(now, day); n {
	case 0:
		return "today! 🎉"
	case 1:
		return "tomorrow"
	default:
		return fmt.Sprintf("in %d days", n)
	}
}

func details(b Birthday, conf *Config, now time.Time) string {
	text := "**Date:** " + b.dateText() + commands.RowGap + "**Next party:** " + countdown(b, now)
	if _, age := b.next(now); age > 0 && conf.ShowAge {
		text += commands.RowGap + fmt.Sprintf("**Turns:** %d", age)
	}
	return text
}

var cmdShow = &commands.YAGCommand{
	CmdCategory:    commands.CategoryFun,
	Name:           "Show",
	Aliases:        []string{""},
	Description:    "Shows your birthday, or the one of somebody else",
	Arguments:      []*dcmd.ArgDef{{Name: "User", Type: dcmd.User}},
	DefaultEnabled: true,
	RunFunc: func(data *dcmd.Data) (any, error) {
		conf, now, off, err := load(data)
		if off != nil || err != nil {
			return off, err
		}
		target := data.Author
		if data.Args[0].Value != nil {
			target = data.Args[0].Value.(*discordgo.User)
		}
		b, err := getBirthday(data.GuildData.GS.ID, target.ID)
		if err != nil {
			return nil, err
		}
		switch {
		case b != nil:
			return reply("🎂\u2002"+displayName(target)+"'s birthday", details(*b, conf, now), target), nil
		case target.ID == data.Author.ID:
			return reply("When is your birthday?", "Tell me and we'll throw you a party!"+commands.RowGap+howTo, nil), nil
		}
		return reply("It's a secret", mention(target.ID)+" hasn't told me their birthday yet.", target), nil
	},
}

func save(data *dcmd.Data, target *discordgo.User, text string) (any, error) {
	conf, now, off, err := load(data)
	if off != nil || err != nil {
		return off, err
	}
	b, err := parseDate(text, now)
	if err != nil {
		return reply(err.Error(), "Try it like this:"+commands.RowGap+howTo, nil), nil
	}
	b.UserID = target.ID
	if err := setBirthday(data.GuildData.GS.ID, b); err != nil {
		return nil, err
	}
	return reply("🎂\u2002Birthday saved!", "**Member:** "+mention(target.ID)+commands.RowGap+details(b, conf, now), target), nil
}

func forget(data *dcmd.Data, target *discordgo.User) (any, error) {
	found, err := removeBirthday(data.GuildData.GS.ID, target.ID)
	if err != nil {
		return nil, err
	}
	if !found {
		return reply("There was nothing to forget", "I don't have a birthday for "+mention(target.ID)+".", nil), nil
	}
	return reply("Birthday removed", "I forgot the birthday of "+mention(target.ID)+".", nil), nil
}

var cmdSet = &commands.YAGCommand{
	CmdCategory:    commands.CategoryFun,
	Name:           "Set",
	Description:    "Saves your birthday, for example 24 March or 24 March 1999. The year is optional.",
	RequiredArgs:   1,
	Arguments:      []*dcmd.ArgDef{{Name: "Date", Type: dcmd.String}},
	DefaultEnabled: true,
	RunFunc:        func(data *dcmd.Data) (any, error) { return save(data, data.Author, data.Args[0].Str()) },
}

var cmdRemove = &commands.YAGCommand{
	CmdCategory:    commands.CategoryFun,
	Name:           "Remove",
	Aliases:        []string{"delete", "forget"},
	Description:    "Forgets your birthday",
	DefaultEnabled: true,
	RunFunc:        func(data *dcmd.Data) (any, error) { return forget(data, data.Author) },
}

var staffOnly = []int64{discordgo.PermissionManageGuild, discordgo.PermissionBanMembers}

var cmdSetFor = &commands.YAGCommand{
	CmdCategory:         commands.CategoryFun,
	Name:                "SetFor",
	Description:         "Staff: saves the birthday of somebody else",
	RequiredArgs:        2,
	Arguments:           []*dcmd.ArgDef{{Name: "User", Type: dcmd.User}, {Name: "Date", Type: dcmd.String}},
	RequireDiscordPerms: staffOnly,
	DefaultEnabled:      true,
	RunFunc: func(data *dcmd.Data) (any, error) {
		return save(data, data.Args[0].Value.(*discordgo.User), data.Args[1].Str())
	},
}

var cmdRemoveFor = &commands.YAGCommand{
	CmdCategory:         commands.CategoryFun,
	Name:                "RemoveFor",
	Description:         "Staff: forgets the birthday of somebody else",
	RequiredArgs:        1,
	Arguments:           []*dcmd.ArgDef{{Name: "User", Type: dcmd.User}},
	RequireDiscordPerms: staffOnly,
	DefaultEnabled:      true,
	RunFunc:             func(data *dcmd.Data) (any, error) { return forget(data, data.Args[0].Value.(*discordgo.User)) },
}

// The whole year, month by month

const pageLength = 3500 // Discord takes 4096

var cmdYear = &commands.YAGCommand{
	CmdCategory:    commands.CategoryFun,
	Name:           "Year",
	Aliases:        []string{"list", "calendar", "all"},
	Description:    "Shows all birthdays of the year, month by month",
	DefaultEnabled: true,
	RunFunc: func(data *dcmd.Data) (any, error) {
		_, now, off, err := load(data)
		if off != nil || err != nil {
			return off, err
		}
		list, err := allBirthdays(data.GuildData.GS.ID)
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return reply("No birthdays yet", "Be the first one!"+commands.RowGap+howTo, nil), nil
		}
		pages := yearPages(list, now, pageLength)
		page := func(n int) *discordgo.MessageEmbed {
			return reply("🎂\u2002Birthdays of the year", pages[n-1], nil)
		}
		if len(pages) == 1 {
			return page(1), nil
		}
		return paginatedmessages.NewPaginatedResponse(data.GuildData.GS.ID, data.ChannelID, 1, len(pages),
			func(_ *paginatedmessages.PaginatedMessage, n int) (*discordgo.MessageEmbed, error) {
				return page(min(max(n, 1), len(pages))), nil
			}), nil
	},
}

// yearPages lists everybody from January to December, one row per day. A page never gets longer than
// limit, a month that doesn't fit goes on under its name on the next one.
func yearPages(list []Birthday, now time.Time, limit int) []string {
	list = slices.Clone(list)
	slices.SortFunc(list, func(a, b Birthday) int {
		return cmp.Or(cmp.Compare(a.Month, b.Month), cmp.Compare(a.Day, b.Day), cmp.Compare(a.UserID, b.UserID))
	})
	today := daysToCelebrate(now)

	var pages []string
	page, month, day := "", time.Month(0), 0
	for _, b := range list {
		header := "**" + b.Month.String() + "**"
		row := fmt.Sprintf("\n`%2d`\u2002", b.Day)
		if slices.ContainsFunc(today, func(d Birthday) bool { return d.Day == b.Day && d.Month == b.Month }) {
			row += "🎉 "
		}
		row += mention(b.UserID)

		add := ", " + mention(b.UserID)
		switch {
		case page == "":
			add = header + row
		case b.Month != month:
			add = commands.RowGap + header + row
		case b.Day != day:
			add = row
		}
		if page != "" && len([]rune(page+add)) > limit {
			pages = append(pages, page)
			page, add = "", header+row
		}
		page += add
		month, day = b.Month, b.Day
	}
	return append(pages, page)
}

const listLength = 10

var cmdList = &commands.YAGCommand{
	CmdCategory:         commands.CategoryFun,
	Name:                "Birthdays",
	Aliases:             []string{"bdays"},
	Description:         "Shows the next birthdays",
	DefaultEnabled:      true,
	SlashCommandEnabled: true,
	RunFunc: func(data *dcmd.Data) (any, error) {
		_, now, off, err := load(data)
		if off != nil || err != nil {
			return off, err
		}
		list, err := allBirthdays(data.GuildData.GS.ID)
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return reply("No birthdays yet", "Be the first one!"+commands.RowGap+howTo, nil), nil
		}
		return reply("🎂\u2002Next birthdays", listText(list, now), nil), nil
	},
}

func listText(list []Birthday, now time.Time) string {
	sortByNext(list, now)
	total := len(list)
	list = list[:min(total, listLength)]
	rows := make([]string, len(list))
	for i, b := range list {
		rows[i] = fmt.Sprintf("**%s:** %s\n-# %s", b.dateText(), mention(b.UserID), countdown(b, now))
	}
	text := strings.Join(rows, "\n")
	if total > listLength {
		text += commands.RowGap + fmt.Sprintf("And %d more. See everybody: `birthday year`", total-listLength)
	}
	return text
}
