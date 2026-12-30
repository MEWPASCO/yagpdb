package pets

import (
	"database/sql"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/mediocregopher/radix/v3"
)

// Everything members do is counted as "stat:...". Goals look at these numbers and give things that
// can't be bought. Quests are small goals for one day.

const (
	statKey   = "stat:"
	goalKey   = "goal:"
	titleKey  = "title:"
	kindKey   = "kind:"
	fishKey   = "fish:"
	trickKey  = "trick:"
	potionKey = "potion:"
	hadKey    = "had:" // kinds that hatched once
)

type Goal struct {
	Key, Title, Emoji string
	Text              string // what to do
	stat              string
	need              int
	rewards           []string // keys of things, coins as "coins:50"
	Secret            bool
}

var goals = []Goal{
	{"friend", "New best friend", "🥚", "Hatch your first pet", "kinds", 1, []string{"coins:15"}, false},
	{"chef", "Chef", "🍳", "Feed pets 30 times", "feed", 30, []string{"item:chef"}, false},
	{"fivestar", "Five star chef", "🌟", "Feed pets 300 times", "feed", 300, []string{"coins:200"}, false},
	{"player", "Ball champion", "🎾", "Play 40 times", "play", 40, []string{"item:cap"}, false},
	{"cuddler", "Professional cuddler", "💜", "Cuddle 75 times", "cuddle", 75, []string{"potion:clone", "coins:50"}, false},
	{"helper", "Good soul", "🤝", "Look after the pets of friends 25 times", "help", 25, []string{"coins:75"}, false},
	{"butterfly", "Social butterfly", "🦋", "Go on 20 visits", "visit", 20, []string{"kind:duck"}, false},
	{"explorer", "Explorer", "🧭", "Go for 10 walks", "walk", 10, []string{"potion:giant", "coins:30"}, false},
	{"caver", "Cave explorer", "🔦", "Go for 50 walks", "walk", 50, []string{"place:cave"}, false},
	{"collector", "Collector", "🌈", "Find everything that is always out there", "finds", 15, []string{"color:rainbow"}, false},
	{"angler", "Angler", "🎣", "Catch 15 fish", "fish", 15, []string{"coins:40"}, false},
	{"diver", "Deep diver", "🤿", "Catch 60 fish", "fish", 60, []string{"place:underwater"}, false},
	{"aquarium", "Fish whisperer", "🐟", "Catch every kind of fish", "fishkinds", 12, []string{"kind:axolotl"}, false},
	{"digger", "Treasure hunter", "⛏️", "Find 10 treasures while digging", "treasure", 10, []string{"potion:ghost", "coins:50"}, false},
	{"student", "Clever one", "🎓", "Learn 3 tricks", "tricks", 3, []string{"item:phones"}, false},
	{"superstar", "Superstar", "🎤", "Learn all 8 tricks", "tricks", 8, []string{"place:stage", "item:star"}, false},
	{"racer", "Speedster", "🏁", "Win 5 races", "win", 5, []string{"color:lava"}, false},
	{"champion", "Champion", "🥇", "Win 20 races", "win", 20, []string{"kind:robot", "item:medal"}, false},
	{"week", "Early bird", "📅", "Get your daily gift 7 days in a row", "streak", 7, []string{"potion:rainbow", "coins:50"}, false},
	{"month", "Never misses a day", "🗓️", "Get your daily gift 30 days in a row", "streak", 30, []string{"kind:unicorn"}, false},
	{"busy", "Busy bee", "🐝", "Finish 20 quests", "quest", 20, []string{"color:ice"}, false},
	{"rich", "Moneybag", "💰", "Earn 1500 coins in total", "earned", 1500, []string{"color:golden"}, false},
	{"decorator", "Interior designer", "🛋️", "Own all the furniture", "furniture", 7, []string{"coins:150"}, false},
	{"alchemist", "Alchemist", "🧪", "Drink 10 potions", "potion", 10, []string{"color:slime"}, false},
	{"starcatcher", "Star catcher", "🌠", "Catch 10 surprises", "catch", 10, []string{"item:antenna"}, false},
	{"zoo", "Zookeeper", "🦓", "Hatch 3 different animals", "kinds", 3, []string{"coins:200"}, false},
	{"grownup", "Proud parent", "🦉", "Raise a pet to an adult", "stage", int(Adult), []string{"kind:owl"}, false},
	{"legend", "Legend", "👑", "Raise a pet to a legend", "stage", int(Legend), []string{"coins:500"}, false},
	{"myth", "Living myth", "🏰", "With a legend, find all three legendary things on walks", "legendfinds", 3, []string{"place:clouds"}, false},
	{"guardian", "Guardian", "🕊️", "With a legend, bless the pets of friends 10 times", "bless", 10, []string{"item:laurel"}, false},
	{"regular", "Regular", "💬", "Be active on 7 days", "days", 7, []string{"coins:50"}, false},
	{"local", "Local hero", "🏠", "Be active on 30 days", "days", 30, []string{"potion:disco", "coins:150"}, false},
	{"loyal", "On fire", "🔥", "Be active 14 days in a row", "daystreak", 14, []string{"potion:rainbow", "coins:100"}, false},
	{"heart", "Heart of the server", "❤️‍🔥", "Be active on 100 days", "days", 100, []string{"color:aurora"}, false},
	{"wildling", "Egg finder", "🌿", "Take a wild egg home", "wild", 1, []string{"coins:50"}, false},
	{"moments", "Never boring", "🎬", "See 10 special moments with your pet", "moment", 10, []string{"coins:150", "potion:clone"}, false},
	{"family", "Little family", "🪺", "Get an egg together with a friend", "nest", 1, []string{"coins:50"}, false},
	{"patterns", "Pattern collector", "🎨", "Hatch all 6 patterns", "patterns", 6, []string{"coins:200", "potion:rainbow"}, false},
	{"shiny", "Lucky one", "✨", "Hatch a shiny pet", "shinies", 1, []string{"coins:150"}, false},
	{"professor", "Professor", "🔬", "Fill 30 places of your collection", "dex", 30, []string{"coins:300"}, false},
	{"nightowl", "Night owl", "🌙", "Look at your sleeping pet between 3 and 5 at night", "night", 1, []string{"color:shadow"}, true},
	{"oldschool", "Old school", "🕹️", "Call your pet Retro", "retro", 1, []string{"color:retro"}, true},
	{"overfeeder", "Overfeeder", "🍔", "Try to feed a completely full pet 5 times", "full", 5, []string{"coins:25"}, true},
	{"almost", "Almost said goodbye", "🥺", "Think about it and keep your pet", "almost", 1, []string{"coins:1"}, true},
}

func goalByKey(key string) *Goal {
	for i := range goals {
		if goals[i].Key == key {
			return &goals[i]
		}
	}
	return nil
}

// stat is a number a goal looks at. Some are counted from the things.
func (mine things) stat(name string) int {
	count := func(prefix string, ok func(key string) bool) (n int) {
		for k, v := range mine {
			if rest, has := strings.CutPrefix(k, prefix); has && v > 0 && ok(rest) {
				n++
			}
		}
		return
	}
	any := func(string) bool { return true }
	switch name {
	case "kinds":
		return count(hadKey, any)
	case "fishkinds":
		return count(fishKey, func(k string) bool { f := fishByKey(k); return f != nil && !f.junk })
	case "tricks":
		return count(trickKey, any)
	case "furniture":
		return len(mine.furniture())
	case "finds":
		return count(findKey, func(k string) bool { f := findByKey(k); return f != nil && f.Season == always && !f.Legend })
	case "dex":
		return mine.dexCount()
	case "patterns":
		return mine.patternCount()
	case "shinies":
		return mine.shinyCount()
	case "legendfinds":
		return count(findKey, func(k string) bool { f := findByKey(k); return f != nil && f.Legend })
	}
	return mine[statKey+name]
}

func findByKey(key string) *Find {
	for i := range finds {
		if finds[i].Key == key {
			return &finds[i]
		}
	}
	return nil
}

// thingName is what a reward is called.
func thingName(key string) string {
	kind, name, _ := strings.Cut(key, ":")
	from := func(list []Item, what string) string {
		if it := byKey(list, name); it != nil {
			return what + " **" + it.Name + "**"
		}
		return ""
	}
	switch kind + ":" {
	case "coins:":
		return coinEmoji + "\u2002" + name
	case itemKey:
		return from(items, "to wear:")
	case placeKey:
		return from(places, "the place")
	case potionKey:
		return from(potions, "a")
	case colorKey:
		if c := colorByKey(name); c != nil {
			return "the color **" + c.Name + "**"
		}
	case kindKey:
		if k := kindByKey(name); k != nil {
			return "a new animal: " + k.Emoji + " **" + k.Name + "**"
		}
	}
	return ""
}

// give adds a thing by its key, coins too.
func give(db execer, guildID, userID int64, key string) error {
	n := 0
	if _, err := fmt.Sscanf(key, "coins:%d", &n); err == nil {
		return earn(db, guildID, userID, n)
	}
	return addThing(db, guildID, userID, key, 1)
}

func earn(db execer, guildID, userID int64, n int) error {
	if err := addThing(db, guildID, userID, coinsKey, n); err != nil {
		return err
	}
	return addThing(db, guildID, userID, statKey+"earned", n)
}

func setMax(db execer, guildID, userID int64, key string, n int) error {
	_, err := db.Exec(`INSERT INTO pets_things (guild_id, owner_id, key, amount) VALUES ($1, $2, $3, $4)
		ON CONFLICT (guild_id, owner_id, key) DO UPDATE SET amount = GREATEST(pets_things.amount, $4)`, guildID, userID, key, n)
	return err
}

// once adds a thing only if it isn't there yet, and says if it did.
func once(db execer, guildID, userID int64, key string) (bool, error) {
	res, err := db.Exec("INSERT INTO pets_things (guild_id, owner_id, key, amount) VALUES ($1, $2, $3, 1) ON CONFLICT DO NOTHING", guildID, userID, key)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// did counts what somebody did and returns the news about quests and goals. It never fails loudly:
// the thing itself worked already.
func did(guildID, userID int64, local time.Time, stats ...string) string {
	var news []string
	for _, s := range stats {
		if err := addThing(common.PQ, guildID, userID, statKey+s, 1); err != nil {
			logger.WithError(err).WithField("guild", guildID).Error("pets: failed counting " + s)
			continue
		}
		text, err := questProgress(guildID, userID, local, s)
		if err != nil {
			logger.WithError(err).WithField("guild", guildID).Error("pets: failed counting a quest")
		}
		news = append(news, text)
	}
	text, err := checkGoals(guildID, userID)
	if err != nil {
		logger.WithError(err).WithField("guild", guildID).Error("pets: failed checking goals")
	}
	return join(append(news, text)...)
}

// join puts news below each other.
func join(news ...string) string {
	var out []string
	for _, n := range news {
		if n != "" {
			out = append(out, n)
		}
	}
	return strings.Join(out, "\n")
}

func reached(mine things) []*Goal {
	var out []*Goal
	for i := range goals {
		if g := &goals[i]; mine[goalKey+g.Key] == 0 && mine.stat(g.stat) >= g.need {
			out = append(out, g)
		}
	}
	return out
}

func checkGoals(guildID, userID int64) (string, error) {
	mine, err := getThings(common.PQ, guildID, userID)
	if err != nil {
		return "", err
	}
	var news []string
	for _, g := range reached(mine) {
		err := common.SqlTX(func(tx *sql.Tx) error {
			first, err := once(tx, guildID, userID, goalKey+g.Key)
			if err != nil || !first {
				return err
			}
			for _, r := range g.rewards {
				if err := give(tx, guildID, userID, r); err != nil {
					return err
				}
			}
			news = append(news, g.news())
			return nil
		})
		if err != nil {
			return join(news...), err
		}
	}
	return join(news...), nil
}

func (g *Goal) news() string {
	what := "Goal reached"
	if g.Secret {
		what = "Secret found"
	}
	names := make([]string, len(g.rewards))
	for i, r := range g.rewards {
		names[i] = thingName(r)
	}
	return fmt.Sprintf("🏆 **%s: %s!** %s, and you get %s.", what, g.Title, g.Text, strings.Join(names, " and "))
}

// goalsCard lists the goals. The menu picks a title for the pet.
func goalsCard(userID int64, mine things, news string) *card {
	var open, done []string
	var options []discordgo.SelectMenuOption
	secrets, found := 0, 0
	for i := range goals {
		g := &goals[i]
		has := mine[goalKey+g.Key] > 0
		if g.Secret {
			secrets++
			found += b2i(has)
		}
		if has {
			done = append(done, g.Emoji+" "+g.Title)
			options = append(options, discordgo.SelectMenuOption{Label: g.Title, Value: g.Key, Description: g.Text, Default: mine[titleKey+g.Key] > 0})
			continue
		}
		if g.Secret {
			continue
		}
		names := make([]string, len(g.rewards))
		for i, r := range g.rewards {
			names[i] = strings.ReplaceAll(thingName(r), "**", "")
		}
		open = append(open, fmt.Sprintf("%s\u2002%s (%d/%d)\n-# %s", g.Emoji, g.Text, min(mine.stat(g.stat), g.need), g.need, strings.Join(names, ", ")))
	}
	var rows []string
	if news != "" {
		rows = append(rows, news)
	}
	if len(done) > 0 {
		rows = append(rows, fmt.Sprintf("**Reached (%d of %d):** %s", len(done), len(goals), strings.Join(done, ", ")))
	}
	if len(open) > 0 {
		rows = append(rows, strings.Join(open, "\n"))
	}
	rows = append(rows, fmt.Sprintf("🤫\u2002**Secrets:** %d of %d found. No hints!", found, secrets))
	c := &card{Embed: &discordgo.MessageEmbed{Title: "🏆\u2002Goals", Description: strings.Join(rows, commands.RowGap)}, Buttons: []discordgo.TopLevelComponent{}}
	if len(options) > 0 {
		if len(options) > 24 { // Discord allows 25, the newest goals are the most interesting ones
			options = options[len(options)-24:]
		}
		options = append(options, discordgo.SelectMenuOption{Label: "No title", Value: "none", Description: "Just the name"})
		c.Buttons = append(c.Buttons, discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{
			discordgo.SelectMenu{MenuType: discordgo.StringSelectMenu, CustomID: buttonPrefix + "title:" + discordgo.StrID(userID), Placeholder: "Pick a title for your pet", Options: options},
		}})
	}
	return c
}

func openGoals(guildID, userID int64, news string) (*card, error) {
	if _, err := personalConfig(guildID); err != nil {
		return nil, err
	}
	more, err := checkGoals(guildID, userID)
	if err != nil {
		return nil, err
	}
	mine, err := getThings(common.PQ, guildID, userID)
	if err != nil {
		return nil, err
	}
	return goalsCard(userID, mine, join(news, more)), nil
}

func pickTitle(guildID, userID int64, key string) (*card, error) {
	err := common.SqlTX(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM pets_things WHERE guild_id = $1 AND owner_id = $2 AND key LIKE 'title:%'", guildID, userID); err != nil {
			return err
		}
		if goalByKey(key) == nil {
			return nil
		}
		// only a title that was reached
		_, err := tx.Exec(`INSERT INTO pets_things (guild_id, owner_id, key, amount)
			SELECT guild_id, owner_id, $4, 1 FROM pets_things WHERE guild_id = $1 AND owner_id = $2 AND key = $3 AND amount > 0`,
			guildID, userID, goalKey+key, titleKey+key)
		return err
	})
	if err != nil {
		return nil, err
	}
	return openGoals(guildID, userID, "Your pet has a new title. See it with `mypet`!")
}

func (mine things) title() string {
	for i := range goals {
		if g := &goals[i]; mine[titleKey+g.Key] > 0 {
			return g.Emoji + " " + g.Title
		}
	}
	return ""
}

// Quests

type quest struct {
	stat, text string
	need       int
}

const serverQuest = "server" // only if there is a server pet

var soloQuests = []quest{
	{"walk", "Go for a walk", 1}, {"fish", "Catch 2 fish", 2}, {"digs", "Dig for treasure", 1}, {"train", "Train a trick 2 times", 2},
	{"play", "Play with a pet 2 times", 2}, {"cuddle", "Cuddle 3 times", 3}, {"feed", "Feed a pet", 1},
}

var socialQuests = []quest{
	{serverQuest, "Look after the server pet", 1}, {"help", "Look after the pet of a friend", 1}, {"visit", "Visit a friend", 1},
	{"race", "Join a race", 1}, {"active", "Chat a bit, 5 minutes in total", 5},
}

const (
	questCoins = 10
	questBonus = 15
)

// questsAt are the same for everybody, so members can do them together.
func questsAt(guildID int64, local time.Time, serverPet bool) []quest {
	y, m, d := local.Date()
	r := rand.New(rand.NewSource(guildID ^ int64(y*10000+int(m)*100+d)*7919))
	i := r.Perm(len(soloQuests))
	social := socialQuests[r.Intn(len(socialQuests))]
	for social.stat == serverQuest && !serverPet {
		social = socialQuests[r.Intn(len(socialQuests))]
	}
	return []quest{soloQuests[i[0]], soloQuests[i[1]], social}
}

func questsToday(guildID int64, local time.Time) ([]quest, error) {
	conf, err := cachedConfig(guildID)
	if err != nil {
		return nil, err
	}
	return questsAt(guildID, local, conf.Enabled), nil
}

func questRedisKey(guildID, userID int64, local time.Time, what string) string {
	return fmt.Sprintf("pets_quest:%d:%d:%s:%s", guildID, userID, local.Format(time.DateOnly), what)
}

func countToday(key string) (n int, err error) {
	if err = common.RedisPool.Do(radix.Cmd(&n, "INCR", key)); err == nil {
		err = common.RedisPool.Do(radix.Cmd(nil, "EXPIRE", key, "172800"))
	}
	return n, err
}

func questProgress(guildID, userID int64, local time.Time, stat string) (string, error) {
	today, err := questsToday(guildID, local)
	if err != nil {
		return "", err
	}
	for _, q := range today {
		if q.stat != stat {
			continue
		}
		n, err := countToday(questRedisKey(guildID, userID, local, stat))
		if err != nil || n != q.need {
			return "", err
		}
		if err := earn(common.PQ, guildID, userID, questCoins); err != nil {
			return "", err
		}
		if err := addThing(common.PQ, guildID, userID, statKey+"quest", 1); err != nil {
			return "", err
		}
		news := fmt.Sprintf("📜 **Quest done:** %s. +%d %s", q.text, questCoins, coinEmoji)
		done, err := countToday(questRedisKey(guildID, userID, local, "done"))
		if err != nil || done != 3 {
			return news, err
		}
		p := potions[rand.Intn(len(potions))]
		if err := earn(common.PQ, guildID, userID, questBonus); err != nil {
			return news, err
		}
		err = addThing(common.PQ, guildID, userID, potionKey+p.Key, 1)
		return news + fmt.Sprintf("\n🎁 **All quests of today done!** +%d %s and a **%s**.", questBonus, coinEmoji, p.Name), err
	}
	return "", nil
}

func questsEmbed(guildID, userID int64, local time.Time) (*discordgo.MessageEmbed, error) {
	today, err := questsToday(guildID, local)
	if err != nil {
		return nil, err
	}
	var rows []string
	for _, q := range today {
		var n int
		if err := common.RedisPool.Do(radix.Cmd(&n, "GET", questRedisKey(guildID, userID, local, q.stat))); err != nil {
			return nil, err
		}
		mark := "▫️"
		if n >= q.need {
			mark = "✅"
		}
		rows = append(rows, fmt.Sprintf("%s\u2002%s (%d/%d)", mark, q.text, min(n, q.need), q.need))
	}
	y, m, d := local.Date()
	tomorrow := time.Date(y, m, d+1, 0, 0, 0, 0, local.Location())
	return reply("📜\u2002Quests of today", strings.Join([]string{
		strings.Join(rows, "\n"),
		fmt.Sprintf("**Each one:** %s\n**All three:** %s more and a potion", coins(questCoins), coins(questBonus)),
		fmt.Sprintf("**New ones:** <t:%d:R>", tomorrow.Unix()),
	}, commands.RowGap)), nil
}

func questCard(guildID, userID int64, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	e, err := questsEmbed(guildID, userID, now.In(conf.location()))
	return &card{Embed: e, Buttons: []discordgo.TopLevelComponent{}}, err
}

// The daily gift

func dayNumber(local time.Time) int {
	y, m, d := local.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// nextStreak says how long the streak is with today, 0 if today was counted already.
func nextStreak(last, streak, today int) int {
	switch last {
	case today:
		return 0
	case today - 1:
		return streak + 1
	}
	return 1
}

func dailyCoins(streak int) int { return 10 + 2*min(streak, 10) }

func set(db execer, guildID, userID int64, key string, n int) error {
	_, err := db.Exec(`INSERT INTO pets_things (guild_id, owner_id, key, amount) VALUES ($1, $2, $3, $4)
		ON CONFLICT (guild_id, owner_id, key) DO UPDATE SET amount = $4`, guildID, userID, key, n)
	return err
}

// streakDay counts a day under two keys, the last day and the length, and returns the new length or 0.
func streakDay(tx *sql.Tx, guildID, userID int64, name string, today int) (int, error) {
	// the row is there afterwards, so it can be locked
	if _, err := once(tx, guildID, userID, name+"_last"); err != nil {
		return 0, err
	}
	var last int
	if err := tx.QueryRow("SELECT amount FROM pets_things WHERE guild_id = $1 AND owner_id = $2 AND key = $3 FOR UPDATE", guildID, userID, name+"_last").Scan(&last); err != nil {
		return 0, err
	}
	mine, err := getThings(tx, guildID, userID)
	if err != nil {
		return 0, err
	}
	n := nextStreak(last, mine[name+"_now"], today)
	if n == 0 {
		return 0, nil
	}
	if err := set(tx, guildID, userID, name+"_last", today); err != nil {
		return 0, err
	}
	if err := set(tx, guildID, userID, name+"_now", n); err != nil {
		return 0, err
	}
	return n, setMax(tx, guildID, userID, statKey+name, n)
}

func daily(guildID, userID int64, now time.Time) (*discordgo.MessageEmbed, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	local := now.In(conf.location())
	streak, gift := 0, (*Item)(nil)
	err = common.SqlTX(func(tx *sql.Tx) (err error) {
		if streak, err = streakDay(tx, guildID, userID, "streak", dayNumber(local)); err != nil || streak == 0 {
			return err
		}
		if err := earn(tx, guildID, userID, dailyCoins(streak)); err != nil {
			return err
		}
		if streak%7 == 0 {
			gift = &potions[rand.Intn(len(potions))]
			return addThing(tx, guildID, userID, potionKey+gift.Key, 1)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	y, m, d := local.Date()
	tomorrow := time.Date(y, m, d+1, 0, 0, 0, 0, local.Location()).Unix()
	if streak == 0 {
		return nil, refusal(fmt.Sprintf("You already had your gift today. The next one is there <t:%d:R>.", tomorrow))
	}
	rows := []string{fmt.Sprintf("You got %s!", coins(dailyCoins(streak)))}
	if gift != nil {
		rows[0] += " And a **" + gift.Name + "**, because it's a special day."
	}
	rows = append(rows, fmt.Sprintf("**Days in a row:** %d\n-# Every day is worth a bit more, and every 7th day has a potion", streak))
	if news := did(guildID, userID, local, "daily"); news != "" {
		rows = append(rows, news)
	}
	return reply("🎁\u2002Your daily gift", strings.Join(rows, commands.RowGap)), nil
}

// Being active: one message a minute counts, up to an hour a day. More messages don't bring more.

const (
	activeDay  = 5  // minutes, then the day counts
	activeMax  = 60 // minutes a day
	activeCoin = 10 // minutes for one coin

	activeGrowth = 3 // hours the own pet grows on top, for every active day

	activeFood = .5       // for the own pet, every active minute. An hour a day is more than it needs
	activeWarm = 5.0 / 60 // hours for an egg
)

func wasActive(guildID, userID int64, local time.Time) error {
	n, err := countToday(questRedisKey(guildID, userID, local, "minutes"))
	if err != nil || n > activeMax {
		return err
	}
	if err := addThing(common.PQ, guildID, userID, statKey+"minutes", 1); err != nil {
		return err
	}
	if _, err := common.PQ.Exec(`UPDATE pets SET food = CASE WHEN growth < $5 THEN food ELSE LEAST(food + $3, 100) END,
		joy = CASE WHEN growth < $5 THEN joy ELSE LEAST(joy + $3, 100) END,
		growth = CASE WHEN growth < $5 THEN growth + $4 ELSE growth END WHERE guild_id = $1 AND owner_id = $2`, guildID, userID, activeFood, activeWarm, eggHours); err != nil {
		return err
	}
	if n%activeCoin == 0 {
		if err := earn(common.PQ, guildID, userID, 1); err != nil {
			return err
		}
	}
	if n <= activeDay {
		if _, err := questProgress(guildID, userID, local, "active"); err != nil {
			return err
		}
	}
	if n != activeDay {
		return nil
	}
	return common.SqlTX(func(tx *sql.Tx) error {
		streak, err := streakDay(tx, guildID, userID, "daystreak", dayNumber(local))
		if err != nil || streak == 0 {
			return err
		}
		// an active owner makes the pet grow faster, eggs and pets in the stable not
		if _, err := tx.Exec("UPDATE pets SET growth = growth + $3 WHERE guild_id = $1 AND owner_id = $2 AND growth >= 12", guildID, userID, activeGrowth); err != nil {
			return err
		}
		return addThing(tx, guildID, userID, statKey+"days", 1)
	})
}
