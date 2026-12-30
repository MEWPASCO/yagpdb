package pets

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/birthdays"
	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/mediocregopher/radix/v3"
)

type action struct {
	Key, Label, Emoji string
	Cooldown          time.Duration // per member and pet
	food, joy         float64       // for the pet of a member
	sFood, sJoy       float64       // for the server pet, where many help
	coins             int           // for the member
	done              []string      // {who} and {pet}
}

var actions = []*action{
	{Key: "feed", Label: "Feed", Emoji: "🍖", Cooldown: 4 * time.Hour, food: 40, joy: 3, sFood: 5, sJoy: 1, coins: 3, done: []string{
		"{who} gave {pet} something tasty. The bowl didn't stand a chance.",
		"{who} fed {pet}. Nom nom nom.",
		"{pet} ate everything {who} brought and now looks for more.",
	}},
	{Key: "play", Label: "Play", Emoji: "🎾", Cooldown: 3 * time.Hour, joy: 25, sJoy: 8, coins: 3, done: []string{
		"{who} threw the ball. {pet} brought back a stick. Close enough.",
		"{who} and {pet} ran around until both fell over.",
		"{pet} won against {who}. Again.",
	}},
	{Key: "cuddle", Label: "Cuddle", Emoji: "💜", Cooldown: time.Hour, joy: 10, sJoy: 4, coins: 1, done: []string{
		"{who} cuddled {pet}. Fluffiness confirmed.",
		"{pet} got head pats from {who} and melted a little.",
		"{who} whispered \"who's a good one?\" and {pet} knew the answer.",
	}},
}

var warmTexts = []string{
	"{who} kept the egg warm. Something moved in there!",
	"{who} gave the egg a hug. Very careful, very cozy.",
	"{who} told the egg a story. It wobbled at the good part.",
}

func actionByKey(key string) *action {
	for _, a := range actions {
		if a.Key == key {
			return a
		}
	}
	return nil
}

// refusal is an answer that isn't an error: too early, already full, ...
type refusal string

func (r refusal) Error() string { return string(r) }

func cooldownKey(guildID, ownerID, userID int64, a *action) string {
	return fmt.Sprintf("pets_cooldown:%d:%d:%d:%s", guildID, ownerID, userID, a.Key)
}

// lockFor says how long to wait, 0 if it's free. Then it is taken from now on.
func lockFor(key string, d time.Duration) (time.Duration, error) {
	ok, err := common.TryLockRedisKey(key, int(d/time.Second))
	if ok || err != nil {
		return 0, err
	}
	var left int64
	err = common.RedisPool.Do(radix.Cmd(&left, "TTL", key))
	return time.Duration(max(left, 1)) * time.Second, err
}

func unlock(key string) { common.RedisPool.Do(radix.Cmd(nil, "DEL", key)) }

// care does something nice with a pet and returns what happened. A refusal says why it didn't work.
func care(guildID, ownerID, userID int64, a *action, conf *Config, now time.Time) (*Pet, string, error) {
	text, full := "", false
	p, err := withPet(guildID, ownerID, conf, now, func(tx *sql.Tx, p *Pet) error {
		if p.Walking {
			return p.away()
		}
		if err := p.wants(a); err != nil {
			full = true
			return err
		}
		key := cooldownKey(guildID, ownerID, userID, a)
		left, err := lockFor(key, a.Cooldown)
		if err != nil {
			return err
		}
		if left > 0 {
			return refusal(fmt.Sprintf("%s remembers your last visit. You can do that again <t:%d:R>.", p.Name, now.Add(left).Unix()))
		}
		n := a.coins
		if a.Key == "play" && p.Trait == "cheeky" {
			n += cheekyWin
		}
		err = addVisit(tx, guildID, ownerID, userID)
		if err == nil && conf.Personal {
			err = earn(tx, guildID, userID, n)
		}
		if err != nil {
			unlock(key)
			return err
		}
		text = p.receive(a, mention(userID))
		if conf.Personal {
			text += fmt.Sprintf("\u2002+%d %s", n, coinEmoji)
		}
		return nil
	})
	if !conf.Personal || err != nil && !full {
		return p, text, err
	}
	local := now.In(conf.location())
	if full {
		if news := did(guildID, userID, local, "full"); news != "" {
			err = refusal(err.Error() + "\n\n" + news)
		}
		return p, text, err
	}
	stats := []string{a.Key}
	switch ownerID {
	case 0:
		stats = append(stats, "server")
	case userID:
	default:
		stats = append(stats, "help")
	}
	return p, join(text, did(guildID, userID, local, stats...)), nil
}

func (p *Pet) wants(a *action) error {
	if a.food > 0 && p.Stage() != Egg && p.Food > 97 {
		return refusal(p.Name + " is completely full. How about playing instead?")
	}
	return nil
}

const warmHours = 0.5

func (p *Pet) receive(a *action, who string) string {
	texts := a.done
	if p.Stage() == Egg {
		p.Growth += warmHours
		texts = warmTexts
	} else {
		food, joy := a.food, a.joy
		if p.OwnerID == 0 {
			food, joy = a.sFood, a.sJoy
		}
		if a.Key == "cuddle" && p.Trait == "shy" {
			joy += shyJoy
		}
		p.Food = min(max(p.Food+food, 0), 100)
		p.Joy = min(p.Joy+joy, 100)
	}
	return strings.NewReplacer("{who}", who, "{pet}", "**"+p.Name+"**").Replace(texts[rand.Intn(len(texts))])
}

// chat is what one message does for the server pet.
func (p *Pet) chat(conf *Config, firstToday bool) {
	if p.Stage() == Egg {
		p.Growth += 5.0 / 60
		return
	}
	p.Food = min(p.Food+serverFoodPerHour*24/float64(max(conf.Messages, 1)), 100)
	if firstToday {
		p.Joy = min(p.Joy+3, 100)
	}
}

var moodTexts = map[Mood][]string{
	Happy:  {"{pet} is having the best day ever.", "{pet} does a little dance when you look.", "{pet} is happy you're here.", "{pet} has the zoomies."},
	Fine:   {"{pet} looks around and wonders what you're all doing.", "{pet} is busy watching a butterfly.", "{pet} tilts the head at you."},
	Hungry: {"{pet} stares at the empty bowl. Then at you. Then at the bowl.", "{pet}'s tummy is making whale noises.", "{pet} tried to eat a shoe. Please help."},
	Sad:    {"{pet} would really like some company.", "{pet} is sitting in the corner, sighing loudly.", "{pet} hopes somebody comes to play."},
	Asleep: {"{pet} is sleeping. Shhh.", "{pet} dreams of a giant bowl of food.", "{pet} snores a little. Don't tell."},
}

var walkTexts = []string{"{pet} is out exploring.", "{pet} follows a very interesting smell.", "{pet} met a squirrel. This may take a while."}

// feeling says in words what the picture shows, so nobody has to guess.
func (p *Pet) feeling(m Mood) string {
	switch {
	case p.trick != "":
		return "🎓 Showing a trick: " + p.trick
	case p.Walking:
		return "🐾 Out for a walk"
	case m == Asleep && p.Food < low:
		return "😴 Asleep, with an empty tummy"
	case m == Asleep && p.Joy < low:
		return "😴 Asleep, and a bit lonely"
	}
	return map[Mood]string{
		Happy: "💜 Happy", Fine: "🙂 Doing fine", Asleep: "😴 Asleep",
		Hungry: "🍖 Hungry, feed it", Sad: "💔 Lonely, play or cuddle",
	}[m]
}

func bar(v float64) string {
	n := int(math.Round(v / 10))
	return strings.Repeat("▰", n) + strings.Repeat("▱", 10-n) + fmt.Sprintf(" %d%%", int(math.Round(v)))
}

func duration(hours float64) string {
	unit := func(n int, name string) string {
		if n == 1 {
			return "1 " + name
		}
		return fmt.Sprintf("%d %ss", n, name)
	}
	switch {
	case hours < 1:
		return unit(max(int(math.Ceil(hours*60)), 1), "minute")
	case hours < 48:
		return unit(int(math.Ceil(hours)), "hour")
	}
	return unit(int(math.Ceil(hours/24)), "day")
}

// card is everything a message about a pet needs.
type card struct {
	Embed   *discordgo.MessageEmbed
	Buttons []discordgo.TopLevelComponent
	Picture []byte // nil if the embed links to an own picture
	file    string // the name of the picture, "" = pictureName
}

func (c *card) fileName() string {
	if c.file != "" {
		return c.file
	}
	return pictureName
}

const pictureName = "pet.png"

// show builds the message of a pet. news is what just happened, "" if somebody only looks.
func show(guildID int64, p *Pet, conf *Config, now time.Time, news string) (*card, error) {
	local := now.In(conf.location())
	hour := local.Hour()
	mood, stage := p.mood(hour), p.Stage()
	mine, err := getThings(common.PQ, guildID, p.OwnerID)
	if err != nil {
		return nil, err
	}

	title := p.Name
	if k := kindByKey(p.Kind); k != nil {
		title = k.Emoji + "\u2002" + p.Name
	}
	var rows []string
	if p.OwnerID != 0 {
		rows = append(rows, "**Belongs to:** "+mention(p.OwnerID))
	}
	if t := mine.title(); t != "" && stage != Egg {
		rows = append(rows, "-# "+t)
	}
	if stage == Egg {
		title = "🥚\u2002" + p.Name
		if news == "" {
			news = p.hint()
		}
		rows = append(rows, news)
		if p.OwnerID == 0 || p.Family != "" { // the others are a surprise
			rows = append(rows, "**Hatches in:** about "+duration(p.stageHours(Baby)-p.Growth))
		}
		if f := p.family(); len(f) > 1 {
			rows = append(rows, "**Parents:** "+f[0]+" and "+f[1])
		}
		if p.OwnerID == 0 {
			rows = append(rows, "Chat a lot and keep it warm, then it's faster.")
		} else {
			rows = append(rows, "Keep it warm and chat a bit, then it's faster.\n-# You get a ping when it hatches.")
		}
	} else {
		if news == "" {
			texts := moodTexts[mood]
			if t := traitByKey(p.Trait); t != nil && (mood == Fine || mood == Happy) && rand.Intn(2) == 0 {
				texts = t.texts
			}
			if p.Walking {
				texts = walkTexts
			}
			news = strings.ReplaceAll(texts[rand.Intn(len(texts))], "{pet}", p.Name)
		} else {
			// awake for the news, and happy about it if nothing is wrong
			if mood = p.mood(12); mood == Fine {
				mood = Happy
			}
		}
		if now.Before(p.PotionUntil) && p.Potion != "" {
			if it := potionByKey(p.Potion); it != nil {
				news += fmt.Sprintf("\n-# %s, wears off <t:%d:R>", it.Name, p.PotionUntil.Unix())
			}
		}
		if p.Walking {
			news += fmt.Sprintf("\n**Back:** <t:%d:R>", p.WalkUntil.Unix())
		}
		rows = append(rows, news, "**Feeling:** "+p.feeling(mood)+"\n**Food:** "+bar(p.Food)+"\n**Mood:** "+bar(p.Joy))
		age := "**Stage:** " + stage.String()
		switch {
		case stage == Legend:
			age += "\n-# As big and as great as it gets"
		case p.Food < low || p.Joy < low:
			age += "\n-# Only grows while it's doing well"
		default:
			age += "\n-# " + (stage + 1).String() + " in about " + duration(p.stageHours(stage+1)-p.Growth) + ", if it's doing well"
		}
		if t := traitByKey(p.Trait); t != nil {
			age += "\n**Character:** " + t.Name + "\n-# " + strings.ToUpper(t.bonus[:1]) + t.bonus[1:]
		}
		if s := p.special(); s != "" {
			age += "\n**Special:** " + s
		}
		rows = append(rows, age)
	}

	friend, err := bestFriend(guildID, p.OwnerID)
	if err != nil {
		return nil, err
	}
	if p.OwnerID != 0 {
		rows = append(rows, "**Coins:** "+coins(mine[coinsKey]))
	}
	if friend != 0 {
		rows = append(rows, "**Best friend:** "+mention(friend)+"\n-# Helped the most by feeding, playing and cuddling")
	}

	c := &card{Embed: &discordgo.MessageEmbed{Title: title, Description: strings.Join(rows, commands.RowGap)}, Buttons: buttons(p)}
	url := ""
	l := p.look(mood, local, mine)
	if p.OwnerID == 0 {
		url = conf.picture(stage)
	} else if party, err := birthdays.IsToday(guildID, p.OwnerID, now); err != nil {
		logger.WithError(err).WithField("guild", guildID).Warn("pets: couldn't check for a birthday")
	} else if party {
		l.Item = "hat"
		c.Embed.Description += commands.RowGap + "🎂 It's a big day: happy birthday, " + mention(p.OwnerID) + "!"
	}
	if url == "" {
		url = "attachment://" + pictureName
		if c.Picture, err = paint(l).png(); err != nil {
			return nil, err
		}
	}
	c.Embed.Image = &discordgo.MessageEmbedImage{URL: url}
	return c, nil
}

// picture is the own picture for a stage, "" if there is none. Later stages use the last one.
func (c *Config) picture(s Stage) string {
	links := strings.Fields(c.Pictures)
	if len(links) == 0 {
		return ""
	}
	return links[min(int(s), len(links)-1)]
}

const buttonPrefix = "pets:"

func button(label, emoji, id string) discordgo.Button {
	return discordgo.Button{Label: label, Style: discordgo.SecondaryButton, Emoji: &discordgo.ComponentEmoji{Name: emoji}, CustomID: id}
}

func buttons(p *Pet) []discordgo.TopLevelComponent {
	id := func(a *action) string { return buttonPrefix + a.Key + ":" + discordgo.StrID(p.OwnerID) }
	if p.Stage() == Egg {
		return []discordgo.TopLevelComponent{discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{
			button("Keep warm", "🔥", id(actionByKey("cuddle"))),
		}}}
	}
	row := discordgo.ActionsRow{}
	for _, a := range actions {
		if !p.Walking {
			row.Components = append(row.Components, button(a.Label, a.Emoji, id(a)))
		}
	}
	if p.OwnerID != 0 {
		if !p.Walking {
			row.Components = append(row.Components, button("Walk", "🐾", buttonPrefix+"walk:"+discordgo.StrID(p.OwnerID)))
		}
		row.Components = append(row.Components, button("Shop", "🛍️", buttonPrefix+"shop:"+discordgo.StrID(p.OwnerID)))
	}
	if p.OwnerID == 0 || p.Walking {
		return []discordgo.TopLevelComponent{row}
	}
	more := discordgo.ActionsRow{}
	for _, b := range [][3]string{{"Fish", "🎣", "fish"}, {"Dig", "⛏️", "dig"}, {"Train", "🎓", "train"}, {"Quests", "📜", "quests"}, {"Goals", "🏆", "goals"}} {
		more.Components = append(more.Components, button(b[0], b[1], buttonPrefix+b[2]+":"+discordgo.StrID(p.OwnerID)))
	}
	return []discordgo.TopLevelComponent{row, more}
}

// noticeGrowth marks a new stage as told and returns the news about it.
func (p *Pet) noticeGrowth() string {
	s := p.Stage()
	if s <= p.Announced {
		return ""
	}
	hatched := p.Announced == Egg
	p.Announced = s
	kind := "pet"
	if k := kindByKey(p.Kind); k != nil {
		kind = strings.ToLower(k.Name)
	}
	if hatched {
		text := fmt.Sprintf("🎉 The egg hatched! Say hello to **%s**, a tiny %s.", p.Name, kind)
		if t := traitByKey(p.Trait); t != nil {
			text += " It's a " + strings.ToLower(t.Name) + " one."
		}
		if s := p.special(); s != "" {
			text += "\n✨ And it is special: **" + s + "**!"
		}
		return text
	}
	text := fmt.Sprintf("🎉 **%s** grew up: %s!", p.Name, s)
	if s == Legend && p.OwnerID != 0 {
		text = fmt.Sprintf("👑 **%s is a LEGEND now!** It got wings and a gem, brings more coins home, finds things nobody else can find, and can bless the pets of friends: `mypet bless @friend`.", p.Name)
	}
	for _, it := range items {
		if it.Stage == s && it.Price == 0 {
			text += " There's something new to wear: " + strings.ToLower(it.Name) + "."
		}
	}
	for _, it := range places {
		if it.Stage == s && it.Price == 0 && p.OwnerID != 0 {
			text += " And a new place to live: " + strings.ToLower(it.Name) + "."
		}
	}
	return text
}

func asRefusal(err error) (string, bool) {
	var r refusal
	if errors.As(err, &r) {
		return string(r), true
	}
	return "", false
}
