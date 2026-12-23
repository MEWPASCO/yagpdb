package pets

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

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
	done              []string      // {who} and {pet}
}

var actions = []*action{
	{Key: "feed", Label: "Feed", Emoji: "🍖", Cooldown: time.Hour, food: 40, joy: 3, sFood: 5, sJoy: 1, done: []string{
		"{who} gave {pet} something tasty. The bowl didn't stand a chance.",
		"{who} fed {pet}. Nom nom nom.",
		"{pet} ate everything {who} brought and now looks for more.",
	}},
	{Key: "play", Label: "Play", Emoji: "🎾", Cooldown: time.Hour, joy: 25, sJoy: 8, done: []string{
		"{who} threw the ball. {pet} brought back a stick. Close enough.",
		"{who} and {pet} ran around until both fell over.",
		"{pet} won against {who}. Again.",
	}},
	{Key: "cuddle", Label: "Cuddle", Emoji: "💜", Cooldown: 15 * time.Minute, joy: 10, sJoy: 4, done: []string{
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

// care does something nice with a pet and returns what happened. A refusal says why it didn't work.
func care(guildID, ownerID, userID int64, a *action, conf *Config, now time.Time) (*Pet, string, error) {
	text := ""
	p, err := withPet(guildID, ownerID, conf, now, func(tx *sql.Tx, p *Pet) error {
		if err := p.wants(a); err != nil {
			return err
		}
		key := cooldownKey(guildID, ownerID, userID, a)
		ok, err := common.TryLockRedisKey(key, int(a.Cooldown/time.Second))
		if err != nil {
			return err
		}
		if !ok {
			var left int64
			if err := common.RedisPool.Do(radix.Cmd(&left, "TTL", key)); err != nil {
				return err
			}
			return refusal(fmt.Sprintf("%s remembers your last visit. You can do that again <t:%d:R>.", p.Name, now.Unix()+max(left, 1)))
		}
		if err := addVisit(tx, guildID, ownerID, userID); err != nil {
			common.RedisPool.Do(radix.Cmd(nil, "DEL", key))
			return err
		}
		text = p.receive(a, mention(userID))
		return nil
	})
	return p, text, err
}

func (p *Pet) wants(a *action) error {
	if a.food > 0 && p.Stage() != Egg && p.Food > 97 {
		return refusal(p.Name + " is completely full. How about playing instead?")
	}
	return nil
}

const warmHours = 0.25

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

var eggTexts = []string{"Something is moving in there!", "It's warm and wobbles a little.", "If you're quiet, you can hear a tiny snore."}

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
}

const pictureName = "pet.png"

// show builds the message of a pet. news is what just happened, "" if somebody only looks.
func show(guildID int64, p *Pet, conf *Config, now time.Time, news string) (*card, error) {
	hour := now.In(conf.location()).Hour()
	mood, stage := p.mood(hour), p.Stage()

	title := p.Name
	if k := kindByKey(p.Kind); k != nil {
		title = k.Emoji + "\u2002" + p.Name
	}
	var rows []string
	if stage == Egg {
		title = "🥚\u2002" + p.Name
		if news == "" {
			news = eggTexts[rand.Intn(len(eggTexts))]
		}
		rows = append(rows, news, "**Hatches in:** about "+duration(p.stageHours(Baby)-p.Growth))
		if p.OwnerID == 0 {
			rows = append(rows, "Chat a lot and keep it warm, then it's faster.")
		} else {
			rows = append(rows, "Keep it warm, then it's faster.")
		}
	} else {
		if news == "" {
			texts := moodTexts[mood]
			news = strings.ReplaceAll(texts[rand.Intn(len(texts))], "{pet}", p.Name)
		} else {
			// awake for the news, and happy about it if nothing is wrong
			if mood = p.mood(12); mood == Fine {
				mood = Happy
			}
		}
		rows = append(rows, news, "**Food:** "+bar(p.Food)+"\n**Mood:** "+bar(p.Joy))
		age := "**Stage:** " + stage.String()
		switch {
		case stage == Legend:
			age += "\n-# As big and as great as it gets"
		case p.Food < low || p.Joy < low:
			age += "\n-# Only grows while it's doing well"
		default:
			age += "\n-# " + (stage + 1).String() + " in about " + duration(p.stageHours(stage+1)-p.Growth) + ", if it's doing well"
		}
		rows = append(rows, age)
	}

	friend, err := bestFriend(guildID, p.OwnerID)
	if err != nil {
		return nil, err
	}
	people := ""
	if p.OwnerID != 0 {
		people = "**Owner:** " + mention(p.OwnerID)
	}
	if friend != 0 {
		people = strings.TrimPrefix(people+"\n**Best friend:** "+mention(friend), "\n")
	}
	if people != "" {
		rows = append(rows, people)
	}

	c := &card{Embed: &discordgo.MessageEmbed{Title: title, Description: strings.Join(rows, commands.RowGap)}, Buttons: buttons(p)}
	url := ""
	if p.OwnerID == 0 {
		url = conf.picture(stage)
	}
	if url == "" {
		url = "attachment://" + pictureName
		if c.Picture, err = paint(p.look(mood, hour)).png(); err != nil {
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

func buttons(p *Pet) []discordgo.TopLevelComponent {
	id := func(a *action) string { return buttonPrefix + a.Key + ":" + discordgo.StrID(p.OwnerID) }
	if p.Stage() == Egg {
		return []discordgo.TopLevelComponent{discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{
			discordgo.Button{Label: "Keep warm", Style: discordgo.SecondaryButton, Emoji: &discordgo.ComponentEmoji{Name: "🔥"}, CustomID: id(actionByKey("cuddle"))},
		}}}
	}
	row := discordgo.ActionsRow{}
	for _, a := range actions {
		row.Components = append(row.Components, discordgo.Button{Label: a.Label, Style: discordgo.SecondaryButton, Emoji: &discordgo.ComponentEmoji{Name: a.Emoji}, CustomID: id(a)})
	}
	return []discordgo.TopLevelComponent{row}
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
		return fmt.Sprintf("🎉 The egg hatched! Say hello to **%s**, a tiny %s.", p.Name, kind)
	}
	text := fmt.Sprintf("🎉 **%s** grew up: %s!", p.Name, s)
	for _, it := range items {
		if it.Stage == s {
			text += " There's something new to wear: " + strings.ToLower(it.Name) + "."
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
