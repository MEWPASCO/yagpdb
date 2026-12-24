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
	"github.com/botlabs-gg/yagpdb/v2/lib/dcmd"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/mediocregopher/radix/v3"
)

// The nest: two adult pets that meet on enough days can have eggs, one for each member. The babies
// take after both.

const (
	nestDays    = 7  // days on which they met
	nestRest    = 30 // days until the next egg of a member
	nestAskTime = 24 * time.Hour

	otherKindPercent  = 5  // neither of the parents
	mixPercent        = 30 // both colors
	inheritPercent    = 40 // the pattern, for every parent that has one
	newPatternPercent = 20
	adoptRest         = 7 // days between two adoptions
	shinyPercent      = 1
	shinyParent       = 10 // more for every shiny parent

	dexKey  = "dex:"
	nestKey = "nest_last" // the day of the last egg

	adoptKey = "adopt_last"
)

type Pattern struct{ Key, Name string }

var patterns = []Pattern{{"spots", "Spots"}, {"stripes", "Stripes"}, {"socks", "Socks"}, {"mask", "Mask"}, {"star", "Star"}, {"heart", "Heart"}}

func patternByKey(key string) *Pattern {
	for i := range patterns {
		if patterns[i].Key == key {
			return &patterns[i]
		}
	}
	return nil
}

// special says what sets a pet apart, "" for nothing.
func (p *Pet) special() string {
	var out []string
	if p.Shiny {
		out = append(out, "shiny")
	}
	if x := patternByKey(p.Pattern); x != nil {
		out = append(out, strings.ToLower(x.Name))
	}
	return strings.Join(out, ", ")
}

// Mixed colors: "mix-ocean-pink" starts like the first one and ends like the second one.

const mixPrefix = "mix-"

func mixedColor(rest string) *Color {
	first, second, _ := strings.Cut(rest, "-")
	if first == "" || second == "" || strings.Contains(second, "-") {
		return nil
	}
	a, b := colorByKey(first), colorByKey(second)
	if a == nil || b == nil {
		return nil
	}
	return &Color{Key: mixPrefix + a.Key + "-" + b.Key, Name: a.Name + " and " + b.Name, top: a.top, bottom: b.bottom, light: mix(a.light, b.light, .5), Special: true}
}

func babyColor(r *rand.Rand, a, b string) string {
	one := func(key string) string { // only one side of a mixed color
		if rest, ok := strings.CutPrefix(key, mixPrefix); ok {
			first, second, _ := strings.Cut(rest, "-")
			return []string{first, second}[r.Intn(2)]
		}
		return key
	}
	if x, y := one(a), one(b); r.Intn(100) < mixPercent && x != y {
		if r.Intn(2) == 0 {
			x, y = y, x
		}
		return mixPrefix + x + "-" + y
	}
	return []string{a, b}[r.Intn(2)]
}

// Family is saved as text: both parents, then the parents of the first and those of the second one.

func (p *Pet) label() string {
	if k := kindByKey(p.Kind); k != nil {
		return k.Emoji + " " + p.Name
	}
	return p.Name
}

func (p *Pet) family() []string {
	if p.Family == "" {
		return nil
	}
	return strings.Split(p.Family, "|")
}

func familyOf(a, b *Pet) string {
	out := []string{a.label(), b.label()}
	for _, p := range []*Pet{a, b} {
		if f := p.family(); len(f) >= 2 {
			out = append(out, f[0], f[1])
		} else {
			out = append(out, "", "")
		}
	}
	return strings.Join(out, "|")
}

var babyNames = []string{"Pebble", "Biscuit", "Button", "Noodle", "Peanut", "Pickle", "Sprout", "Muffin", "Bean", "Waffle"}

// freeName is one the member doesn't use yet.
func freeName(r *rand.Rand, used map[string]bool) (name string) {
	for _, i := range r.Perm(len(babyNames)) {
		if name = babyNames[i]; !used[strings.ToLower(name)] {
			break
		}
	}
	return name
}

// egg lays one egg for a member. used are the names of the other pets.
func egg(r *rand.Rand, a, b *Pet, ownerID int64, used map[string]bool, now time.Time) *Pet {
	kind := []string{a.Kind, b.Kind}[r.Intn(2)]
	if r.Intn(100) < otherKindPercent {
		kind = kinds[r.Intn(len(kinds))].Key
	}
	p := newPet(ownerID, freeName(r, used), kind, babyColor(r, a.Color, b.Color), now)
	p.Growth = eggHours - nestHours
	p.BirthColor = p.Color
	p.Family = familyOf(a, b)

	chance := shinyPercent
	for _, x := range []*Pet{a, b} {
		if x.Shiny {
			chance += shinyParent
		}
		if p.Pattern == "" && x.Pattern != "" && r.Intn(100) < inheritPercent {
			p.Pattern = x.Pattern
		}
	}
	if p.Pattern == "" && r.Intn(100) < newPatternPercent {
		p.Pattern = patterns[r.Intn(len(patterns))].Key
	}
	p.Shiny = r.Intn(100) < chance
	return p
}

// openKinds are the animals a member may have.
func openKinds(mine things) (may []Kind) {
	for _, k := range kinds {
		if k.Goal == "" || mine[kindKey+k.Key] > 0 {
			may = append(may, k)
		}
	}
	return may
}

// hide decides how long an egg takes: 8 to 24 hours, and nobody is told.
func (p *Pet) hide(r *rand.Rand) { p.Growth = eggHours - 8 - r.Float64()*16 }

// hint is what an egg gives away.
func (p *Pet) hint() string {
	switch h := p.hatching(); {
	case h < .3:
		return "It's very quiet in there."
	case h < .6:
		return "It wobbles a little now and then."
	case h < .85:
		return "Something is tapping against the shell!"
	}
	return "It wobbles like crazy. Any moment now!"
}

// surpriseEgg is an adopted one: any animal the member may have, any color, and rarely more.
func surpriseEgg(r *rand.Rand, ownerID int64, name string, mine things, now time.Time) *Pet {
	may := openKinds(mine)
	var fur []string
	for _, c := range furColors {
		if !c.Special {
			fur = append(fur, c.Key)
		}
	}
	p := newPet(ownerID, name, may[r.Intn(len(may))].Key, fur[r.Intn(len(fur))], now)
	p.BirthColor = p.Color
	p.hide(r)
	if r.Intn(100) < newPatternPercent {
		p.Pattern = patterns[r.Intn(len(patterns))].Key
	}
	p.Shiny = r.Intn(100) < shinyPercent
	return p
}

// nap is the time in the stable: it stands still, only eggs keep going until they are ready.
func (p *Pet) nap(now time.Time) {
	if gap := now.Sub(p.UpdatedAt).Hours(); p.Stage() == Egg && gap > 0 {
		p.Growth = min(p.Growth+gap, eggHours)
	}
	p.UpdatedAt = now
}

func (p *Pet) napText(now time.Time) string {
	switch {
	case p.Stage() == Egg && p.Family == "":
		return "Egg. " + p.hint()
	case p.Stage() == Egg:
		return fmt.Sprintf("Egg, ready <t:%d:R>", now.Add(time.Duration((eggHours-p.Growth)*float64(time.Hour))).Unix())
	case p.Announced == Egg:
		return "Ready to hatch! Bring it home"
	}
	return p.Stage().String()
}

// The days together

func pair(a, b int64) (int64, int64) { return min(a, b), max(a, b) }

// dayTogether counts today once and returns on how many days they met.
func dayTogether(guildID, a, b int64, today int) (int, error) {
	a, b = pair(a, b)
	if _, err := common.PQ.Exec(`INSERT INTO pets_pairs (guild_id, a, b, days, last_day) VALUES ($1, $2, $3, 1, $4)
		ON CONFLICT (guild_id, a, b) DO UPDATE SET days = pets_pairs.days + 1, last_day = $4 WHERE pets_pairs.last_day < $4`, guildID, a, b, today); err != nil {
		return 0, err
	}
	return daysTogether(common.PQ, guildID, a, b)
}

func daysTogether(db queryer, guildID, a, b int64) (int, error) {
	a, b = pair(a, b)
	rows, err := db.Query("SELECT days FROM pets_pairs WHERE guild_id = $1 AND a = $2 AND b = $3", guildID, a, b)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return 0, err
		}
	}
	return n, rows.Err()
}

func restLeft(mine things, today int) int {
	if mine[nestKey] == 0 {
		return 0
	}
	return max(mine[nestKey]+nestRest-today, 0)
}

// canNest says why two pets can't have an egg, nil if they can. It returns the names in use.
func canNest(db queryer, guildID int64, a, b *Pet, today int) (used map[string]bool, err error) {
	used = map[string]bool{}
	for _, p := range []*Pet{a, b} {
		if p.Stage() < Adult {
			return nil, refusal("**" + p.Name + "** is too young for that. Both pets have to be adults.")
		}
	}
	days, err := daysTogether(db, guildID, a.OwnerID, b.OwnerID)
	if err != nil {
		return nil, err
	}
	if days < nestDays {
		return nil, refusal(fmt.Sprintf("**%s** and **%s** don't know each other well enough yet: they met on %d of %d days. Go on visits, one a day counts: `mypet visit @friend`", a.Name, b.Name, days, nestDays))
	}
	for _, p := range []*Pet{a, b} {
		mine, err := getThings(db, guildID, p.OwnerID)
		if err != nil {
			return nil, err
		}
		if left := restLeft(mine, today); left > 0 {
			return nil, refusal(fmt.Sprintf("%s had an egg not long ago. The next one is possible in %s.", mention(p.OwnerID), duration(float64(left)*24)))
		}
		all, _, err := resting(db, guildID, p.OwnerID)
		if err != nil {
			return nil, err
		}
		if len(all) >= stableSize {
			return nil, refusal("The stable of " + mention(p.OwnerID) + " is full, there is no room for an egg.")
		}
		used[strings.ToLower(p.Name)] = true
		for _, x := range all {
			used[strings.ToLower(x.Name)] = true
		}
	}
	return used, nil
}

func askKey(id int64) string { return "pets_egg:" + discordgo.StrID(id) }

// askForEgg posts the question, the friend has to say yes.
func askForEgg(guildID, userID, friendID int64, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	if userID == friendID {
		return nil, refusal("It takes two: `nest egg @friend`")
	}
	a, b, err := both(guildID, userID, friendID, userID, conf, now)
	if err != nil {
		return nil, err
	}
	local := now.In(conf.location())
	if _, err := canNest(common.PQ, guildID, a, b, dayNumber(local)); err != nil {
		return nil, err
	}
	id := rand.Int63()
	if err := common.RedisPool.Do(radix.FlatCmd(nil, "SET", askKey(id), fmt.Sprintf("%d:%d", userID, friendID), "EX", int(nestAskTime/time.Second))); err != nil {
		return nil, err
	}
	picture, err := nestPicture(guildID, a, b, local)
	if err != nil {
		return nil, err
	}
	e := reply("🪺\u2002"+a.Name+" and "+b.Name+" built a nest", strings.Join([]string{
		mention(friendID) + ", " + mention(userID) + " asks if the two may have eggs. Each of you gets one!",
		"The babies take after both, and some are very special.",
		"-# Only " + mention(friendID) + " can say yes, within a day",
	}, commands.RowGap))
	e.Image = &discordgo.MessageEmbedImage{URL: "attachment://" + pictureName}
	return &card{Embed: e, Picture: picture, Buttons: []discordgo.TopLevelComponent{
		discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{button("Yes, eggs!", "🥚", buttonPrefix+"egg:"+discordgo.StrID(id))}},
	}}, nil
}

func nestPicture(guildID int64, a, b *Pet, local time.Time) ([]byte, error) {
	var looks [2]look
	for i, p := range []*Pet{a, b} {
		mine, err := getThings(common.PQ, guildID, p.OwnerID)
		if err != nil {
			return nil, err
		}
		looks[i] = p.look(Happy, local, mine)
		looks[i].Away = false
	}
	return paint(looks[0], looks[1]).png()
}

// both lets the time pass for two pets and returns them.
func both(guildID, userID, friendID, asking int64, conf *Config, now time.Time) (a, b *Pet, err error) {
	load := func(id int64) (*Pet, error) {
		p, err := withPet(guildID, id, conf, now, nil)
		if errors.Is(err, errNoPet) {
			err = noPet(id, asking)
		}
		return p, err
	}
	if a, err = load(userID); err != nil {
		return nil, nil, err
	}
	b, err = load(friendID)
	return a, b, err
}

func parseAsk(s string) (userID, friendID int64, ok bool) {
	n, err := fmt.Sscanf(s, "%d:%d", &userID, &friendID)
	return userID, friendID, err == nil && n == 2
}

// layEggs is the yes of the friend.
func layEggs(guildID, id, clicked int64, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	var ask string
	if err := common.RedisPool.Do(radix.Cmd(&ask, "GET", askKey(id))); err != nil {
		return nil, err
	}
	userID, friendID, ok := parseAsk(ask)
	if !ok {
		return nil, refusal("That was too long ago. Ask again with `nest egg @friend`.")
	}
	if clicked != friendID {
		return nil, refusal("Only " + mention(friendID) + " can say yes here.")
	}
	a, b, err := both(guildID, userID, friendID, clicked, conf, now)
	if err != nil {
		return nil, err
	}
	local := now.In(conf.location())
	today, r := dayNumber(local), rand.New(rand.NewSource(rand.Int63()))
	var eggs []*Pet
	err = common.SqlTX(func(tx *sql.Tx) error {
		x, y := pair(userID, friendID)
		// two clicks at once wait for each other here, the second one finds no days anymore
		var days int
		err := tx.QueryRow("SELECT days FROM pets_pairs WHERE guild_id = $1 AND a = $2 AND b = $3 FOR UPDATE", guildID, x, y).Scan(&days)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// and so do eggs with different friends, always the smaller id first
		for _, owner := range []int64{x, y} {
			if _, err := tx.Exec("SELECT 1 FROM pets WHERE guild_id = $1 AND owner_id = $2 FOR UPDATE", guildID, owner); err != nil {
				return err
			}
		}
		used, err := canNest(tx, guildID, a, b, today)
		if err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE pets_pairs SET days = 0 WHERE guild_id = $1 AND a = $2 AND b = $3", guildID, x, y); err != nil {
			return err
		}
		for _, owner := range []int64{userID, friendID} {
			p := egg(r, a, b, owner, used, now)
			used[strings.ToLower(p.Name)] = true
			if _, err := p.insertInto(tx, "pets_stable", guildID); err != nil {
				return err
			}
			if err := set(tx, guildID, owner, nestKey, today); err != nil {
				return err
			}
			eggs = append(eggs, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	unlock(askKey(id))

	picture, err := nestPicture(guildID, a, b, local)
	if err != nil {
		return nil, err
	}
	rows := []string{"**" + a.Name + "** and **" + b.Name + "** are parents! Two eggs are in the nest."}
	var lines, news []string
	for _, p := range eggs {
		lines = append(lines, fmt.Sprintf("🥚\u2002**%s** belongs to %s", p.Name, mention(p.OwnerID)))
		if n := did(guildID, p.OwnerID, local, "nest"); n != "" {
			news = append(news, mention(p.OwnerID)+"\n"+n)
		}
	}
	rows = append(rows, strings.Join(lines, "\n"),
		fmt.Sprintf("**Ready:** <t:%d:R>\nThey wait in your stable. Bring yours home to hatch it: `mypet stable %s`", now.Add(nestHours*time.Hour).Unix(), eggs[0].Name))
	rows = append(rows, news...)
	e := reply("🥚\u2002Eggs!", strings.Join(rows, commands.RowGap))
	e.Image = &discordgo.MessageEmbedImage{URL: "attachment://" + pictureName}
	return &card{Embed: e, Picture: picture, Buttons: []discordgo.TopLevelComponent{}}, nil
}

// birthColor gives a pet the color back it hatched with, mixed ones can't be picked anywhere else.
func birthColor(guildID, ownerID, userID int64, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	if ownerID != userID {
		return nil, refusal("Only " + mention(ownerID) + " can do that with this pet.")
	}
	p, err := withPet(guildID, userID, conf, now, func(_ *sql.Tx, p *Pet) error {
		if p.BirthColor == "" {
			return refusal("Nobody remembers the first color of " + p.Name + ".")
		}
		p.Color = p.BirthColor
		return nil
	})
	if errors.Is(err, errNoPet) {
		err = noPet(userID, userID)
	}
	if err != nil {
		return nil, err
	}
	return showOwn(guildID, p, conf, now, "**"+p.Name+"** looks like on its first day again.")
}

func familyText(p *Pet) string {
	f := p.family()
	if len(f) < 2 {
		return "**Parents:** nobody knows, " + p.Name + " was adopted"
	}
	text := "**Parents:** " + f[0] + " and " + f[1]
	for i, parent := range f[:2] {
		if at := 2 + 2*i; len(f) > at+1 && f[at] != "" {
			text += "\n-# Parents of " + parent + ": " + f[at] + " and " + f[at+1]
		}
	}
	return text
}

func nestCard(guildID, userID int64, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	p, err := withPet(guildID, userID, conf, now, nil)
	if errors.Is(err, errNoPet) {
		err = noPet(userID, userID)
	}
	if err != nil {
		return nil, err
	}
	mine, err := getThings(common.PQ, guildID, userID)
	if err != nil {
		return nil, err
	}
	all, _, err := resting(common.PQ, guildID, userID)
	if err != nil {
		return nil, err
	}
	friends, err := friendLines(guildID, userID)
	if err != nil {
		return nil, err
	}

	rows := []string{familyText(p)}
	if s := p.special(); s != "" && p.Stage() != Egg {
		rows = append(rows, "**Special:** "+s)
	}
	var eggs []string
	last := ""
	for _, x := range all {
		if x.nap(now); x.Announced == Egg {
			last = x.Name
			eggs = append(eggs, "🥚\u2002**"+x.Name+":** "+x.napText(now))
		}
	}
	if len(eggs) > 0 {
		rows = append(rows, strings.Join(eggs, "\n")+"\n-# Bring one home: `mypet stable "+last+"`")
	}
	if len(friends) > 0 {
		rows = append(rows, "**Days together:**\n"+strings.Join(friends, "\n"))
	}
	next := fmt.Sprintf("Two adult pets that met on %d different days can have eggs, one for each of you: `nest egg @friend`", nestDays)
	if left := restLeft(mine, dayNumber(now.In(conf.location()))); left > 0 {
		next = "**Next egg:** possible in " + duration(float64(left)*24)
	} else if p.Stage() < Adult {
		next += "\n-# " + p.Name + " isn't an adult yet"
	}
	c := &card{Embed: reply("🪺\u2002The nest of "+p.Name, strings.Join(append(rows, next), commands.RowGap)), Buttons: []discordgo.TopLevelComponent{}}
	if p.BirthColor != "" && p.BirthColor != p.Color && p.Stage() != Egg {
		c.Buttons = append(c.Buttons, discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{button("Color from birth", "🎨", buttonPrefix+"birth:"+discordgo.StrID(userID))}})
	}
	return c, nil
}

func friendLines(guildID, userID int64) ([]string, error) {
	rows, err := common.PQ.Query(`SELECT CASE WHEN a = $2 THEN b ELSE a END, days FROM pets_pairs
		WHERE guild_id = $1 AND (a = $2 OR b = $2) AND days > 0 ORDER BY days DESC, last_day DESC LIMIT 5`, guildID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id int64
		var days int
		if err := rows.Scan(&id, &days); err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("%s: %d of %d", mention(id), min(days, nestDays), nestDays))
	}
	return out, rows.Err()
}

// The collection: every animal plain, with every pattern and shiny.

func (p *Pet) dexKeys() []string {
	what := "plain"
	if p.Pattern != "" {
		what = p.Pattern
	}
	out := []string{dexKey + p.Kind + ":" + what}
	if p.Shiny {
		out = append(out, dexKey+p.Kind+":shiny")
	}
	return out
}

func (mine things) dexHas(kind, what string) bool {
	return mine[dexKey+kind+":"+what] > 0 || what == "plain" && mine[hadKey+kind] > 0
}

func dexSize() int { return len(kinds) * (len(patterns) + 2) }

func (mine things) dexCount() int {
	n := mine.shinyCount()
	for _, k := range kinds {
		n += b2i(mine.dexHas(k.Key, "plain"))
		for _, p := range patterns {
			n += b2i(mine.dexHas(k.Key, p.Key))
		}
	}
	return n
}

func (mine things) shinyCount() (n int) {
	for _, k := range kinds {
		n += b2i(mine.dexHas(k.Key, "shiny"))
	}
	return
}

func (mine things) patternCount() (n int) {
	for _, p := range patterns {
		for _, k := range kinds {
			if mine.dexHas(k.Key, p.Key) {
				n++
				break
			}
		}
	}
	return
}

func dexCard(guildID, userID int64, name string) (*card, error) {
	if _, err := personalConfig(guildID); err != nil {
		return nil, err
	}
	mine, err := getThings(common.PQ, guildID, userID)
	if err != nil {
		return nil, err
	}
	picture, err := paintDex(mine).png()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(patterns))
	for i, p := range patterns {
		names[i] = strings.ToLower(p.Name)
	}
	e := reply("📚\u2002Collection of "+name, strings.Join([]string{
		fmt.Sprintf("**Found:** %d of %d\n**Animals:** %d of %d\n**Patterns:** %d of %d\n**Shiny:** %d of %d", mine.dexCount(), dexSize(),
			mine.stat("kinds"), len(kinds), mine.patternCount(), len(patterns), mine.shinyCount(), len(kinds)),
		"**How it works:** when a pet hatches for you, its animal, its pattern and shiny are yours forever. Animals you never had are only a shadow.",
		"-# The dots from left to right: " + strings.Join(names, ", ") + ", shiny",
	}, commands.RowGap))
	e.Image = &discordgo.MessageEmbedImage{URL: "attachment://" + pictureName}
	return &card{Embed: e, Picture: picture}, nil
}

// Commands

var cmdNest = &commands.YAGCommand{
	Name:        "Show",
	Aliases:     []string{"", "family"},
	Description: "The family of your pet, its eggs, and who it could have eggs with",
	RunFunc: func(data *dcmd.Data) (any, error) {
		return finish(nestCard(data.GuildData.GS.ID, data.Author.ID, time.Now()))
	},
}

var cmdNestEgg = &commands.YAGCommand{
	Name:         "Egg",
	Aliases:      []string{"eggs"},
	Description:  "Asks a friend if your pets may have eggs, one for each of you",
	RequiredArgs: 1,
	Arguments:    userArg,
	RunFunc: func(data *dcmd.Data) (any, error) {
		return finish(askForEgg(data.GuildData.GS.ID, data.Author.ID, target(data), time.Now()))
	},
}

var cmdNestDex = &commands.YAGCommand{
	Name:        "Collection",
	Aliases:     []string{"dex"},
	Description: "Every animal, pattern and shiny pet you hatched, or somebody else",
	Arguments:   userArg,
	RunFunc: func(data *dcmd.Data) (any, error) {
		who := data.Author
		if data.Args[0].Value != nil {
			who = data.Args[0].Value.(*discordgo.User)
		}
		name := who.Globalname
		if name == "" {
			name = who.Username
		}
		return finish(dexCard(data.GuildData.GS.ID, who.ID, name))
	},
}
