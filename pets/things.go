package pets

import (
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

// Seasons bring special things. What somebody got stays forever.

type season int

const (
	always season = iota
	christmas
	halloween
	easter
)

func seasonAt(now time.Time) season {
	m, d := now.Month(), now.Day()
	switch {
	case m == time.December || m == time.January && d <= 6:
		return christmas
	case m == time.October && d >= 10 || m == time.November && d <= 2:
		return halloween
	}
	sunday := easterSunday(now.Year(), now.Location())
	if !now.Before(sunday.AddDate(0, 0, -14)) && now.Before(sunday.AddDate(0, 0, 8)) {
		return easter
	}
	return always
}

// easterSunday uses the anonymous Gregorian algorithm.
func easterSunday(y int, loc *time.Location) time.Time {
	a, b, c := y%19, y/100, y%100
	h := (19*a + b - b/4 - (b-(b+8)/25+1)/3 + 15) % 30
	l := (32 + 2*(b%4) + 2*(c/4) - h - c%4) % 7
	m := (a + 11*h + 22*l) / 451
	n := h + l - 7*m + 114
	return time.Date(y, time.Month(n/31), n%31+1, 0, 0, 0, 0, loc)
}

// Item is something to wear, a place or furniture. It comes with a stage or costs coins.
type Item struct {
	Key, Name string
	Stage     Stage // from this one on it's free, if there is no price
	Price     int
	Season    season // only sold then
	Goal      string // reached with a goal, can't be bought
}

var items = []Item{
	{Key: "bow", Name: "Bow", Stage: Baby},
	{Key: "scarf", Name: "Scarf", Stage: Kid},
	{Key: "glasses", Name: "Glasses", Stage: Teen},
	{Key: "hat", Name: "Party hat", Stage: Adult},
	{Key: "crown", Name: "Crown", Stage: Legend},
	{Key: "flower", Name: "Flower", Price: 40},
	{Key: "tophat", Name: "Top hat", Price: 90},
	{Key: "wizard", Name: "Wizard hat", Price: 140},
	{Key: "halo", Name: "Halo", Price: 200},
	{Key: "santa", Name: "Santa hat", Price: 60, Season: christmas},
	{Key: "witch", Name: "Witch hat", Price: 60, Season: halloween},
	{Key: "ears", Name: "Bunny ears", Price: 60, Season: easter},
	{Key: "chef", Name: "Chef hat", Goal: "chef"},
	{Key: "cap", Name: "Cap", Goal: "player"},
	{Key: "phones", Name: "Headphones", Goal: "student"},
	{Key: "star", Name: "Star", Goal: "superstar"},
	{Key: "medal", Name: "Medal", Goal: "champion"},
	{Key: "antenna", Name: "Alien antennas", Goal: "starcatcher"},
	{Key: "laurel", Name: "Laurel wreath", Goal: "guardian"},
}

var places = []Item{
	{Key: "garden", Name: "Garden"},
	{Key: "room", Name: "Room", Stage: Kid},
	{Key: "snow", Name: "Snowy forest", Stage: Teen},
	{Key: "beach", Name: "Beach", Price: 150},
	{Key: "space", Name: "Moon", Price: 400},
	{Key: "market", Name: "Christmas market", Price: 100, Season: christmas},
	{Key: "graveyard", Name: "Haunted hill", Price: 100, Season: halloween},
	{Key: "cave", Name: "Crystal cave", Goal: "caver"},
	{Key: "underwater", Name: "Under the sea", Goal: "diver"},
	{Key: "stage", Name: "Stage", Goal: "superstar"},
	{Key: "clouds", Name: "Castle in the clouds", Goal: "myth"},
}

var furniture = []Item{
	{Key: "ball", Name: "Ball", Price: 30},
	{Key: "cushion", Name: "Cushion", Price: 50},
	{Key: "poster", Name: "Poster", Price: 60},
	{Key: "plant", Name: "Big plant", Price: 70},
	{Key: "lights", Name: "Fairy lights", Price: 80},
	{Key: "aquarium", Name: "Aquarium", Price: 140},
	{Key: "console", Name: "Game console", Price: 180},
}

func byKey(list []Item, key string) *Item {
	key = strings.TrimSpace(key)
	for i, it := range list {
		if strings.EqualFold(it.Key, key) || strings.EqualFold(it.Name, key) {
			return &list[i]
		}
	}
	return nil
}

func itemByKey(key string) *Item  { return byKey(items, key) }
func placeByKey(key string) *Item { return byKey(places, key) }

// Find is what a pet can bring home from a walk, for the album.
type Find struct {
	Key, Emoji, Name string
	weight           int
	Season           season
	Legend           bool // only a legend finds it
}

var finds = []Find{
	{"stick", "🪵", "a really good stick", 10, always, false},
	{"leaf", "🍁", "a colorful leaf", 10, always, false},
	{"feather", "🪶", "a feather", 10, always, false},
	{"mushroom", "🍄", "a red mushroom", 10, always, false},
	{"acorn", "🌰", "a chestnut", 10, always, false},
	{"sock", "🧦", "somebody's left sock", 8, always, false},
	{"shell", "🐚", "a shell", 8, always, false},
	{"stone", "🪨", "a stone that looks like a potato", 8, always, false},
	{"yarn", "🧶", "a ball of yarn", 6, always, false},
	{"clover", "🍀", "a four-leaf clover", 4, always, false},
	{"key", "🗝️", "an old key", 4, always, false},
	{"teddy", "🧸", "a lost teddy", 3, always, false},
	{"map", "🗺️", "a treasure map", 2, always, false},
	{"gem", "💎", "a real gem", 1, always, false},
	{"star", "⭐", "a fallen star", 1, always, false},
	{"candycane", "🍬", "a candy cane", 12, christmas, false},
	{"snowman", "⛄", "a tiny snowman", 5, christmas, false},
	{"candy", "🍭", "a bag full of candy", 12, halloween, false},
	{"spider", "🕸️", "a perfect spider web", 5, halloween, false},
	{"egg", "🥚", "a painted egg", 12, easter, false},
	{"chick", "🐥", "a very small friend", 5, easter, false},
	{"phoenix", "🔥", "a phoenix feather that never burns out", 7, always, true},
	{"moonshard", "🌙", "a piece of the moon", 7, always, true},
	{"pearl", "🔮", "a dragon pearl", 6, always, true},
}

// What the members own. It belongs to the member and stays, even without a pet.

type things map[string]int

const (
	coinsKey  = "coins"
	itemKey   = "item:"
	placeKey  = "place:"
	roomKey   = "room:"
	colorKey  = "color:"
	findKey   = "find:"
	luckyEgg  = "lucky_egg" // the first egg was rolled already
	coinEmoji = "🪙"
)

type queryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func getThings(db queryer, guildID, ownerID int64) (things, error) {
	out := things{}
	if ownerID == 0 {
		return out, nil
	}
	rows, err := db.Query("SELECT key, amount FROM pets_things WHERE guild_id = $1 AND owner_id = $2", guildID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var n int
		if err := rows.Scan(&key, &n); err != nil {
			return nil, err
		}
		out[key] = n
	}
	return out, rows.Err()
}

func addThing(db execer, guildID, ownerID int64, key string, n int) error {
	_, err := db.Exec(`INSERT INTO pets_things (guild_id, owner_id, key, amount) VALUES ($1, $2, $3, $4)
		ON CONFLICT (guild_id, owner_id, key) DO UPDATE SET amount = pets_things.amount + $4`, guildID, ownerID, key, n)
	return err
}

// pay is false if there aren't enough coins.
func pay(db execer, guildID, ownerID int64, price int) (bool, error) {
	res, err := db.Exec("UPDATE pets_things SET amount = amount - $4 WHERE guild_id = $1 AND owner_id = $2 AND key = $3 AND amount >= $4", guildID, ownerID, coinsKey, price)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// owns says if a pet can use something: bought, or old enough.
func (p *Pet) owns(it *Item, prefix string, mine things) bool {
	if p.OwnerID == 0 { // the staff picks what it wears
		return p.Stage() >= it.Stage
	}
	if it.Price > 0 || it.Goal != "" {
		return mine[prefix+it.Key] > 0
	}
	return p.Stage() >= it.Stage
}

func (p *Pet) ownsColor(c *Color, mine things) bool {
	return p.OwnerID == 0 || !c.Special || mine[colorKey+c.Key] > 0
}

func (mine things) furniture() []string {
	var out []string
	for _, it := range furniture {
		if mine[roomKey+it.Key] > 0 {
			out = append(out, it.Key)
		}
	}
	return out
}

func coins(n int) string { return fmt.Sprintf("%s\u2002%d", coinEmoji, n) }

// Shop

type offer struct {
	*Item
	prefix, group string
}

var shelves = []struct {
	name, prefix string
	list         []Item
}{{"Clothes", itemKey, items}, {"Places", placeKey, places}, {"For the room", roomKey, furniture}, {"Potions, for three hours", potionKey, potions}}

func offers(s season) []offer {
	var out []offer
	for _, sh := range shelves {
		for i := range sh.list {
			if it := &sh.list[i]; it.Price > 0 && (it.Season == always || it.Season == s) {
				out = append(out, offer{it, sh.prefix, sh.name})
			}
		}
	}
	return out
}

func offerByKey(key string, s season) *offer {
	key = strings.TrimSpace(key)
	for _, o := range offers(s) {
		if strings.EqualFold(o.Key, key) || strings.EqualFold(o.Name, key) {
			return &o
		}
	}
	return nil
}

// shopCard shows what there is, news is what was just bought.
func shopCard(userID int64, mine things, s season, news string) *card {
	rows := []string{"**You have:** " + coins(mine[coinsKey])}
	if news != "" {
		rows = append([]string{news}, rows...)
	}
	var options []discordgo.SelectMenuOption
	group, lines := "", []string{}
	flush := func() {
		if len(lines) > 0 {
			rows = append(rows, "**"+group+"**\n"+strings.Join(lines, "\n"))
		}
		lines = nil
	}
	for _, o := range offers(s) {
		if o.group != group {
			flush()
			group = o.group
		}
		line := o.Name + "\u2002" + coins(o.Price)
		if o.Season != always {
			line += "\u2002(only for a short time)"
		}
		have := mine[o.prefix+o.Key]
		if have > 0 && o.prefix == potionKey {
			line += fmt.Sprintf("\u2002(you have %d)", have)
		}
		if have > 0 && o.prefix != potionKey {
			line = o.Name + "\u2002✅"
		} else {
			options = append(options, discordgo.SelectMenuOption{Label: o.Name, Value: o.Key, Description: fmt.Sprintf("%d coins", o.Price)})
		}
		lines = append(lines, line)
	}
	flush()
	rows = append(rows, "-# You get coins for looking after pets, for visits and from walks, games, quests and the daily gift.")
	c := &card{Embed: &discordgo.MessageEmbed{Title: "🛍️\u2002Pet shop", Description: strings.Join(rows, commands.RowGap)}, Buttons: []discordgo.TopLevelComponent{}}
	if len(options) > 0 {
		c.Buttons = append(c.Buttons, discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{
			discordgo.SelectMenu{MenuType: discordgo.StringSelectMenu, CustomID: buttonPrefix + "buy:" + discordgo.StrID(userID), Placeholder: "What would you like?", Options: options},
		}})
	}
	return c
}

func openShop(guildID, userID int64, now time.Time, news string) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	mine, err := getThings(common.PQ, guildID, userID)
	if err != nil {
		return nil, err
	}
	return shopCard(userID, mine, seasonAt(now.In(conf.location())), news), nil
}

func personalConfig(guildID int64) (*Config, error) {
	conf, err := GetConfig(guildID)
	if err == nil && !conf.Personal {
		return nil, refusal("Pets are turned off here.")
	}
	return conf, err
}

// buy also puts it on or moves in right away.
func buy(guildID, userID int64, key string, now time.Time) (string, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return "", err
	}
	o := offerByKey(key, seasonAt(now.In(conf.location())))
	if o == nil {
		return "", refusal("The shop doesn't have that. See what there is with `mypet shop`.")
	}
	news := ""
	_, err = withPet(guildID, userID, conf, now, func(tx *sql.Tx, p *Pet) error {
		mine, err := getThings(tx, guildID, userID)
		if err != nil {
			return err
		}
		if mine[o.prefix+o.Key] > 0 && o.prefix != potionKey {
			return refusal("You already have that: " + o.Name + ".")
		}
		ok, err := pay(tx, guildID, userID, o.Price)
		if err != nil {
			return err
		}
		if !ok {
			return refusal(fmt.Sprintf("**%s** costs %s, and you have %s. A walk brings some!", o.Name, coins(o.Price), coins(mine[coinsKey])))
		}
		switch o.prefix {
		case itemKey:
			p.Item = o.Key
			news = "**" + p.Name + "** wears it already: " + o.Name + "."
		case placeKey:
			p.Place = o.Key
			news = "**" + p.Name + "** moved right in: " + o.Name + "."
		case potionKey:
			news = "You have a **" + o.Name + "** now. Drink it with `mypet potion " + o.Key + "`."
		default:
			news = o.Name + " is in the room now."
			if p.Place != "room" {
				news += " See it with `mypet place room`."
				if p.Stage() < Kid {
					news = o.Name + " is waiting in the room. " + p.Name + " can move there as a kid."
				}
			}
		}
		news = "🎉 " + news
		return addThing(tx, guildID, userID, o.prefix+o.Key, 1)
	})
	if errors.Is(err, errNoPet) {
		err = noPet(userID, userID)
	}
	return news, err
}

// Walks

const (
	walkTime = 2 * time.Hour // and up to three more
	walkLong = 4 * 60        // minutes, then there is a second chance to find something
	walkRest = 5 * time.Hour // before the next one

	legendCoins = 15 // more from every walk
)

func (p *Pet) away() refusal {
	return refusal(fmt.Sprintf("%s is on a walk and comes back <t:%d:R>.", p.Name, p.WalkUntil.Unix()))
}

func (p *Pet) walk(conf *Config, now time.Time, minutes int) error {
	hour := now.In(conf.location()).Hour()
	switch {
	case p.Walking:
		return p.away()
	case p.Stage() == Egg:
		return refusal("An egg can only roll. Let it hatch first.")
	case isNight(hour):
		return refusal(p.Name + " is sleeping. Go for a walk in the morning.")
	case p.Food < low:
		return refusal(p.Name + " is too hungry for a walk. Something to eat first?")
	case now.Before(p.WalkUntil.Add(walkRest)):
		return refusal(fmt.Sprintf("%s still has tired paws. The next walk is possible <t:%d:R>.", p.Name, p.WalkUntil.Add(walkRest).Unix()))
	}
	p.Walking, p.WalkMinutes, p.WalkUntil = true, minutes, now.Add(time.Duration(minutes)*time.Minute)
	return nil
}

func walkMinutes() int { return int(walkTime/time.Minute) + rand.Intn(13)*15 }

type loot struct {
	coins int
	find  *Find
	offer *offer // something from the shop
	color *Color
}

// findThings decides what a walk brings.
func findThings(r *rand.Rand, mine things, s season, legend bool) loot {
	l := loot{coins: 10 + r.Intn(16)}
	switch n := r.Intn(100); {
	case n < 4: // a special color
		var left []*Color
		for i := range furColors {
			if c := &furColors[i]; c.Special && c.Goal == "" && mine[colorKey+c.Key] == 0 && (c.Season == always || c.Season == s) {
				left = append(left, c)
			}
		}
		if len(left) > 0 {
			l.color = left[r.Intn(len(left))]
			return l
		}
	case n < 10: // something small from the shop
		var left []offer
		for _, o := range offers(s) {
			if o.Price <= 80 && mine[o.prefix+o.Key] == 0 {
				left = append(left, o)
			}
		}
		if len(left) > 0 {
			l.offer = &left[r.Intn(len(left))]
			return l
		}
	case n >= 70:
		return l
	}
	l.find = pickFind(r, s, legend)
	return l
}

func pickFind(r *rand.Rand, s season, legend bool) *Find {
	var out *Find
	total := 0
	for i := range finds {
		f := &finds[i]
		if f.Season != always && f.Season != s || f.Legend && !legend {
			continue
		}
		total += f.weight
		if r.Intn(total) < f.weight {
			out = f
		}
	}
	return out
}

func (l loot) text(p *Pet, isNew bool) string {
	text := fmt.Sprintf("🐾 **%s** is back from the walk and brought %s", p.Name, coins(l.coins))
	switch {
	case l.color != nil:
		return text + "\n✨ And something very rare: the color **" + l.color.Name + "**! Try it with `mypet color " + l.color.Key + "`."
	case l.offer != nil:
		return text + "\n🎁 And a present: **" + l.offer.Name + "**!"
	case l.find != nil:
		text += "\n" + l.find.Emoji + " And found " + l.find.Name + "."
		if l.find.Legend {
			text += " Only a legend can find that!"
		}
		if isNew {
			text += " **New in your album!**"
		}
		return text
	}
	return text + "."
}

// comeHome ends a walk that is over.
func (p *Pet) comeHome(tx *sql.Tx, guildID int64, s season) error {
	mine, err := getThings(tx, guildID, p.OwnerID)
	if err != nil {
		return err
	}
	r := rand.New(rand.NewSource(rand.Int63()))
	l := findThings(r, mine, s, p.Stage() == Legend)
	if p.WalkMinutes >= walkLong && l.find == nil && l.offer == nil && l.color == nil {
		l = findThings(r, mine, s, p.Stage() == Legend)
	}
	if p.WalkMinutes > 0 {
		l.coins = l.coins * p.WalkMinutes / 180
	}
	if p.Trait == "brave" {
		l.coins += braveWalk
	}
	if p.Stage() == Legend { // legends know the good places
		l.coins += legendCoins
	}
	key := ""
	switch {
	case l.color != nil:
		key = colorKey + l.color.Key
	case l.offer != nil:
		key = l.offer.prefix + l.offer.Key
	case l.find != nil:
		key = findKey + l.find.Key
	}
	if key != "" {
		if err := addThing(tx, guildID, p.OwnerID, key, 1); err != nil {
			return err
		}
	}
	if err := earn(tx, guildID, p.OwnerID, l.coins); err != nil {
		return err
	}
	p.Walking = false
	p.Joy = min(p.Joy+20, 100)
	p.homeNews = l.text(p, mine[key] == 0)
	return nil
}

func startWalk(guildID, ownerID, userID int64, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	if ownerID != userID {
		return nil, refusal("Only " + mention(ownerID) + " can go for a walk with this pet.")
	}
	p, err := withPet(guildID, ownerID, conf, now, func(_ *sql.Tx, p *Pet) error { return p.walk(conf, now, walkMinutes()) })
	if errors.Is(err, errNoPet) {
		err = noPet(ownerID, userID)
	}
	if err != nil {
		return nil, err
	}
	return showOwn(guildID, userID, p, conf, now, join("**"+p.Name+"** is off for a walk. Who knows what it brings home?", did(guildID, userID, now.In(conf.location()), "walk")))
}

// A lucky egg: the first pet of a member can hatch in a special color, in a season more often.

const (
	luckyPercent = 8
	seasonEgg    = 4 // one of so many
)

func rollEgg(r *rand.Rand, s season) *Color {
	for i := range furColors {
		if c := &furColors[i]; c.Special && c.Season != always && c.Season == s && r.Intn(seasonEgg) == 0 {
			return c
		}
	}
	if r.Intn(100) >= luckyPercent {
		return nil
	}
	var all []*Color
	for i := range furColors {
		if c := &furColors[i]; c.Special && c.Season == always && c.Goal == "" {
			all = append(all, c)
		}
	}
	return all[r.Intn(len(all))]
}

// Visits

const (
	visitPause = 12 * time.Hour
	visitCoins = 5
	visitJoy   = 15
)

var visitTexts = []string{
	"**{a}** and **{b}** chased each other in circles until nobody knew who was chasing who.",
	"**{a}** brought a snack for **{b}**. Half of it even arrived.",
	"**{a}** and **{b}** shared secrets. Nobody will ever know.",
	"**{b}** showed **{a}** the best spot for a nap. They tested it for an hour.",
}

func (p *Pet) canMeet(hour int) error {
	switch {
	case p.Walking:
		return p.away()
	case p.Stage() == Egg:
		return refusal(p.Name + " is still an egg. Wait until it hatched.")
	case isNight(hour):
		return refusal("The pets are sleeping. Try it in the morning.")
	}
	return nil
}

func visit(guildID, userID, hostID int64, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	if userID == hostID {
		return nil, refusal("Pick a friend: `mypet visit @friend`")
	}
	hour := now.In(conf.location()).Hour()
	load := func(id int64, change func(tx *sql.Tx, p *Pet) error) (*Pet, error) {
		p, err := withPet(guildID, id, conf, now, func(tx *sql.Tx, p *Pet) error {
			if err := p.canMeet(hour); err != nil || change == nil {
				return err
			}
			return change(tx, p)
		})
		if errors.Is(err, errNoPet) {
			err = noPet(id, userID)
		}
		return p, err
	}
	if _, err := load(hostID, nil); err != nil {
		return nil, err
	}
	guest, err := load(userID, nil)
	if err != nil {
		return nil, err
	}

	key := fmt.Sprintf("pets_visit:%d:%d", guildID, userID)
	left, err := lockFor(key, visitPause)
	if err != nil {
		return nil, err
	}
	if left > 0 {
		return nil, refusal(fmt.Sprintf("%s was just out with friends. The next visit is possible <t:%d:R>.", guest.Name, now.Add(left).Unix()))
	}
	nice := func(tx *sql.Tx, p *Pet) error {
		p.Joy = min(p.Joy+visitJoy, 100)
		return earn(tx, guildID, p.OwnerID, visitCoins)
	}
	host, err := load(hostID, nice)
	if err == nil {
		guest, err = load(userID, nice)
	}
	if err != nil {
		unlock(key)
		return nil, err
	}

	hostThings, err := getThings(common.PQ, guildID, hostID)
	if err != nil {
		return nil, err
	}
	guestThings, err := getThings(common.PQ, guildID, userID)
	if err != nil {
		return nil, err
	}
	local := now.In(conf.location())
	a, b := host.look(Happy, local, hostThings), guest.look(Happy, local, guestThings)
	picture, err := paint(a, b).png()
	if err != nil {
		return nil, err
	}
	text := strings.NewReplacer("{a}", guest.Name, "{b}", host.Name).Replace(visitTexts[rand.Intn(len(visitTexts))])
	rows := []string{text, "**Both got:** " + coins(visitCoins), "**Owners:** " + mention(userID) + " and " + mention(hostID)}
	if host.Stage() >= Adult && guest.Stage() >= Adult {
		days, err := dayTogether(guildID, userID, hostID, dayNumber(local))
		if err != nil {
			return nil, err
		}
		if days >= nestDays {
			rows = append(rows, "🪺 They really like each other. How about an egg? `nest egg @friend`")
		} else {
			rows = append(rows, fmt.Sprintf("**Getting closer:** %d of %d days", days, nestDays))
		}
	}
	if news := did(guildID, userID, local, "visit"); news != "" {
		rows = append(rows, news)
	}
	return &card{
		Embed: &discordgo.MessageEmbed{
			Title:       "💞\u2002" + guest.Name + " visits " + host.Name,
			Description: strings.Join(rows, commands.RowGap),
			Image:       &discordgo.MessageEmbedImage{URL: "attachment://" + pictureName},
		},
		Picture: picture,
	}, nil
}

// Album

func album(mine things, name string) *discordgo.MessageEmbed {
	count := func(list []Item, prefix string) (have, all int) {
		for _, it := range list {
			if it.Price > 0 || it.Goal != "" {
				all++
				have += b2i(mine[prefix+it.Key] > 0)
			}
		}
		return
	}
	line := func(what string, have, all int) string { return fmt.Sprintf("**%s:** %d of %d", what, have, all) }

	var found []string
	have := 0
	for _, f := range finds {
		if n := mine[findKey+f.Key]; n > 0 {
			have++
			found = append(found, fmt.Sprintf("%s\u2002%s%s", f.Emoji, strings.ToUpper(f.Name[:1])+f.Name[1:], map[bool]string{true: fmt.Sprintf(" ×%d", n)}[n > 1]))
		}
	}
	rows := []string{line("Finds", have, len(finds))}
	if len(found) > 0 {
		rows[0] += "\n" + strings.Join(found, "\n")
	} else {
		rows[0] += "\n-# Nothing yet. Pets find things on walks: `mypet walk`"
	}
	var names []string
	special := 0
	for _, c := range furColors {
		if c.Special {
			special++
			if mine[colorKey+c.Key] > 0 {
				names = append(names, c.Name)
			}
		}
	}
	rare := line("Rare colors", len(names), special)
	if len(names) > 0 {
		rare += "\n" + strings.Join(names, ", ")
	}
	var caught []string
	for _, f := range fishes {
		if n := mine[fishKey+f.Key]; n > 0 && !f.junk {
			name := strings.ToUpper(f.Key[:1]) + f.Key[1:]
			if n > 1 {
				name += fmt.Sprintf(" ×%d", n)
			}
			caught = append(caught, name)
		}
	}
	fish := line("Fish", len(caught), len(fishes)-1)
	if len(caught) > 0 {
		fish += "\n" + strings.Join(caught, ", ")
	}
	rare = fish + commands.RowGap + rare
	reachedGoals := 0
	for _, g := range goals {
		reachedGoals += b2i(mine[goalKey+g.Key] > 0)
	}
	a, b := count(items, itemKey)
	c, d := count(places, placeKey)
	e, f := count(furniture, roomKey)
	rows = append(rows, rare, strings.Join([]string{line("Clothes", a, b), line("Places", c, d), line("Furniture", e, f),
		line("Tricks", mine.stat("tricks"), len(tricks)), line("Animals", mine.stat("kinds"), len(kinds)), line("Collection", mine.stat("dex"), dexSize()), line("Goals", reachedGoals, len(goals))}, "\n"),
		"**Coins:** "+coins(mine[coinsKey]))
	return reply("📖\u2002Album of "+name, strings.Join(rows, commands.RowGap))
}

// The garden with everybody's pets

const gardenPets = 17

func gardenCard(guildID int64, now time.Time) (*card, error) {
	conf, err := GetConfig(guildID)
	if err != nil {
		return nil, err
	}
	if !conf.Personal && !conf.Enabled {
		return nil, refusal("Pets are turned off here.")
	}
	var all []*Pet
	if conf.Enabled {
		p, err := withPet(guildID, 0, conf, now, nil)
		if err != nil {
			return nil, err
		}
		all = append(all, p)
	}
	if conf.Personal {
		others, err := oldestPets(guildID, gardenPets)
		if err != nil {
			return nil, err
		}
		all = append(all, others...)
	}
	if len(all) == 0 {
		return nil, refusal("The garden is still empty. Be the first one with `mypet adopt`!")
	}
	local := now.In(conf.location())
	var looks []look
	var names []string
	for _, p := range all {
		if p.OwnerID != 0 {
			p.advance(now)
		}
		mine, err := getThings(common.PQ, guildID, p.OwnerID)
		if err != nil {
			return nil, err
		}
		name := p.Name
		if p.Walking && now.Before(p.WalkUntil) {
			name += " (on a walk)"
		} else {
			l := p.look(p.mood(local.Hour()), local, mine)
			l.Away = false // back already, only nobody looked yet
			looks = append(looks, l)
		}
		names = append(names, name)
	}
	picture, err := paintAll(looks, local.Hour(), seasonAt(local)).png()
	if err != nil {
		return nil, err
	}
	return &card{
		Embed: &discordgo.MessageEmbed{
			Title:       "🌳\u2002The garden of our pets",
			Description: strings.Join(names, ", "),
			Image:       &discordgo.MessageEmbedImage{URL: "attachment://" + pictureName},
		},
		Picture: picture,
	}, nil
}
