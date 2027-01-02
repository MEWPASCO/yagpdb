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
	"github.com/mediocregopher/radix/v3"
)

// awake says why a pet can't do something right now.
func (p *Pet) awake(hour int) error {
	switch {
	case p.Walking:
		return p.away()
	case p.Stage() == Egg:
		return refusal("That's still an egg. Let it hatch first.")
	case isNight(hour):
		return refusal(p.Name + " is sleeping. Try it in the morning.")
	}
	return nil
}

// game loads the own pet, checks that it's awake, waits for the cooldown and runs f.
func game(guildID, userID int64, now time.Time, name string, pause time.Duration, f func(tx *sql.Tx, p *Pet, local time.Time) error) (*Pet, *Config, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, nil, err
	}
	local := now.In(conf.location())
	p, err := withPet(guildID, userID, conf, now, func(tx *sql.Tx, p *Pet) error {
		if err := p.awake(local.Hour()); err != nil {
			return err
		}
		key := fmt.Sprintf("pets_game:%s:%d:%d", name, guildID, userID)
		left, err := lockFor(key, pause)
		if err != nil {
			return err
		}
		if left > 0 {
			return refusal(fmt.Sprintf("%s needs a break. You can do that again <t:%d:R>.", p.Name, now.Add(left).Unix()))
		}
		if err := f(tx, p, local); err != nil {
			unlock(key)
			return err
		}
		return nil
	})
	if errors.Is(err, errNoPet) {
		err = noPet(userID, userID)
	}
	return p, conf, err
}

// Fishing

type Fish struct {
	Key, Name string
	weight    int
	coins     int
	color     uint32
	junk      bool
}

var fishes = []Fish{
	{"sardine", "a sardine", 16, 2, 0x9BB8D0, false},
	{"herring", "a herring", 14, 2, 0x7FA0C8, false},
	{"trout", "a trout", 13, 3, 0xB0A070, false},
	{"carp", "a carp", 12, 3, 0xC08A4A, false},
	{"salmon", "a salmon", 10, 4, 0xF08A78, false},
	{"goldfish", "a goldfish that looks surprised", 8, 5, 0xFFB03A, false},
	{"clownfish", "a clownfish, it knows no jokes", 7, 6, 0xFF7A2A, false},
	{"betta", "a very fancy betta", 5, 8, 0xB060E0, false},
	{"neon", "a neon tetra that glows", 4, 10, 0x4AF0E0, false},
	{"koi", "a lucky koi", 3, 14, 0xFFF0E8, false},
	{"golden", "a fish made of pure gold", 1, 40, 0xFFD23A, false},
	{"ghostfish", "a ghost fish. It says boo", 1, 30, 0xD8E8FF, false},
	{"boot", "an old boot", 12, 1, 0, true},
}

func fishByKey(key string) *Fish {
	for i := range fishes {
		if fishes[i].Key == key {
			return &fishes[i]
		}
	}
	return nil
}

func pickFish(r *rand.Rand) *Fish {
	total := 0
	for _, f := range fishes {
		total += f.weight
	}
	n := r.Intn(total)
	for i := range fishes {
		if n -= fishes[i].weight; n < 0 {
			return &fishes[i]
		}
	}
	return &fishes[0]
}

const fishPause = time.Hour

func goFishing(guildID, userID int64, now time.Time) (*card, error) {
	var f *Fish
	isNew := false
	p, conf, err := game(guildID, userID, now, "fish", fishPause, func(tx *sql.Tx, p *Pet, _ time.Time) error {
		f = pickFish(rand.New(rand.NewSource(rand.Int63())))
		var err error
		if isNew, err = once(tx, guildID, userID, fishKey+f.Key); err != nil {
			return err
		}
		if !isNew {
			if err := addThing(tx, guildID, userID, fishKey+f.Key, 1); err != nil {
				return err
			}
		}
		p.Joy = min(p.Joy+5, 100)
		return earn(tx, guildID, userID, f.coins)
	})
	if err != nil {
		return nil, err
	}
	local := now.In(conf.location())
	text := fmt.Sprintf("**%s** caught %s! +%d %s", p.Name, f.Name, f.coins, coinEmoji)
	stat := []string{"fish"}
	if f.junk {
		text = fmt.Sprintf("**%s** caught %s and is very proud of it. +%d %s", p.Name, f.Name, f.coins, coinEmoji)
		stat = []string{"boot"}
	} else if isNew {
		text += "\n**That's a new kind for your album!**"
	}
	rows := []string{text}
	if news := did(guildID, userID, local, stat...); news != "" {
		rows = append(rows, news)
	}
	mine, err := getThings(common.PQ, guildID, userID)
	if err != nil {
		return nil, err
	}
	rows = append(rows, fmt.Sprintf("-# Kinds of fish: %d of %d", mine.stat("fishkinds"), len(fishes)-1))
	picture, err := paintCatch(p.look(Happy, local, mine), f).png()
	return &card{
		Embed:   &discordgo.MessageEmbed{Title: "🎣\u2002Fishing", Description: strings.Join(rows, commands.RowGap), Image: &discordgo.MessageEmbedImage{URL: "attachment://" + pictureName}},
		Picture: picture,
		Buttons: buttons(p),
	}, err
}

// Digging: nine spots, three tries

const (
	digPause = 6 * time.Hour
	digTime  = time.Hour
	digTries = 3
)

type spot struct {
	emoji string
	text  string
	coins int
	find  bool
}

var spots = map[byte]spot{
	'T': {"💰", "The treasure!", 40, false},
	'c': {"🪙", "Some coins", 8, false},
	'f': {"🎁", "Something for the album", 0, true},
	'w': {"🪱", "A worm. It says hi", 1, false},
	'b': {"🦴", "An old bone, {pet} is happy", 3, false},
	'.': {"🕳️", "Just a hole", 0, false},
}

func newBoard(r *rand.Rand) string {
	b := []byte("Tccfwb...")
	r.Shuffle(len(b), func(i, j int) { b[i], b[j] = b[j], b[i] })
	return string(b) + "|"
}

// digAt opens a spot. The board is "nine letters|opened numbers".
func digAt(board string, n int) (after string, found spot, over bool, err error) {
	hidden, opened, ok := strings.Cut(board, "|")
	if !ok || len(hidden) != 9 || n < 0 || n > 8 {
		return "", spot{}, false, refusal("This hole is closed already. Dig again with `mypet dig`.")
	}
	if len(opened) >= digTries || strings.Contains(opened, fmt.Sprint(n)) {
		return "", spot{}, false, refusal("There is nothing left here.")
	}
	opened += fmt.Sprint(n)
	return hidden + "|" + opened, spots[hidden[n]], len(opened) >= digTries, nil
}

func digKey(guildID, userID int64) string { return fmt.Sprintf("pets_dig:%d:%d", guildID, userID) }

func digCard(userID int64, petName, board, news string) *card {
	hidden, opened, _ := strings.Cut(board, "|")
	over := len(opened) >= digTries
	left := digTries - len(opened)
	text := news
	if text == "" {
		text = "**" + petName + "** smells something! Where should it dig?"
	}
	rows := []string{text}
	if !over {
		rows = append(rows, fmt.Sprintf("**Tries left:** %d", left))
	} else {
		rows = append(rows, "-# That's all for now, see what else was there. The next time is possible in 6 hours.")
	}
	c := &card{Embed: reply("⛏️\u2002Digging for treasure", strings.Join(rows, commands.RowGap))}
	for y := range 3 {
		row := discordgo.ActionsRow{}
		for x := range 3 {
			n := y*3 + x
			was := strings.Contains(opened, fmt.Sprint(n))
			b := discordgo.Button{Style: discordgo.SecondaryButton, Emoji: &discordgo.ComponentEmoji{Name: "🟫"}, CustomID: fmt.Sprintf("%sdig%d:%d", buttonPrefix, n, userID), Disabled: was || over}
			if was || over {
				b.Emoji.Name = spots[hidden[n]].emoji
			}
			if was {
				b.Style = discordgo.SuccessButton
			}
			row.Components = append(row.Components, b)
		}
		c.Buttons = append(c.Buttons, row)
	}
	return c
}

func startDigging(guildID, userID int64, now time.Time) (*card, error) {
	board := newBoard(rand.New(rand.NewSource(rand.Int63())))
	p, conf, err := game(guildID, userID, now, "dig", digPause, func(*sql.Tx, *Pet, time.Time) error {
		return common.RedisPool.Do(radix.FlatCmd(nil, "SET", digKey(guildID, userID), board, "EX", int(digTime/time.Second)))
	})
	if err != nil {
		return nil, err
	}
	return digCard(userID, p.Name, board, did(guildID, userID, now.In(conf.location()), "digs")), nil
}

func dig(guildID, userID int64, n int, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	local := now.In(conf.location())
	var board, text string
	var stats []string
	p, err := withPet(guildID, userID, conf, now, func(tx *sql.Tx, p *Pet) error { // the lock on the pet keeps fast clicks in order
		key := digKey(guildID, userID)
		if err := common.RedisPool.Do(radix.Cmd(&board, "GET", key)); err != nil {
			return err
		}
		after, s, _, err := digAt(board, n)
		if err != nil {
			return err
		}
		text = s.emoji + " " + strings.ReplaceAll(s.text, "{pet}", p.Name) + "."
		if s.coins > 0 {
			text += fmt.Sprintf(" +%d %s", s.coins, coinEmoji)
			if err := earn(tx, guildID, userID, s.coins); err != nil {
				return err
			}
		}
		if s.coins >= 40 {
			stats = append(stats, "treasure")
		}
		if s.find {
			f := pickFind(rand.New(rand.NewSource(rand.Int63())), seasonAt(local), false)
			text = f.Emoji + " You found " + f.Name + "!"
			if err := addThing(tx, guildID, userID, findKey+f.Key, 1); err != nil {
				return err
			}
		}
		board = after
		return common.RedisPool.Do(radix.FlatCmd(nil, "SET", key, after, "EX", int(digTime/time.Second)))
	})
	if errors.Is(err, errNoPet) {
		err = noPet(userID, userID)
	}
	if err != nil {
		return nil, err
	}
	return digCard(userID, p.Name, board, join(text, did(guildID, userID, local, stats...))), nil
}

// Tricks

type Trick struct {
	Key, Name string
	need      int    // trainings
	effect    string // how it looks
	place     string
	texts     []string
}

var tricks = []Trick{
	{"sit", "Sit", 2, "", "", []string{"{pet} sits. Like a real professional.", "{pet} sits down, and stands up, and sits. Show-off."}},
	{"paw", "High five", 2, "mirror", "", []string{"{pet} gives a high five! It was more of a face five, but still.", "High five! {pet} waits for a snack now."}},
	{"roll", "Roll over", 3, "side", "", []string{"{pet} rolls over and forgets to stop.", "{pet} rolled over. And over. And over."}},
	{"dance", "Dance", 4, "disco", "", []string{"{pet} has moves nobody taught it.", "{pet} owns the dance floor."}},
	{"backflip", "Backflip", 4, "jump", "", []string{"{pet} does a BACKFLIP! The crowd goes wild!", "Backflip! {pet} landed it. Mostly."}},
	{"moonwalk", "Moonwalk", 5, "mirror", "space", []string{"{pet} does the moonwalk. On the actual moon.", "One small step for {pet}, backwards."}},
	{"vanish", "Vanish", 6, "invisible", "", []string{"{pet} is gone! Well, almost.", "Where is {pet}? Nobody knows. Two eyes are looking at you."}},
	{"fly", "Fly", 8, "fly", "", []string{"{pet} can FLY?! Science has no answer.", "{pet} ignores gravity and looks very calm about it."}},
}

func trickByKey(key string) *Trick {
	key = strings.TrimSpace(key)
	for i := range tricks {
		if strings.EqualFold(tricks[i].Key, key) || strings.EqualFold(tricks[i].Name, key) {
			return &tricks[i]
		}
	}
	return nil
}

func nextTrick(mine things) *Trick {
	for i := range tricks {
		if mine[trickKey+tricks[i].Key] == 0 {
			return &tricks[i]
		}
	}
	return nil
}

const trainPause = 2 * time.Hour

func train(guildID, userID int64, now time.Time) (*card, error) {
	text := ""
	p, conf, err := game(guildID, userID, now, "train", trainPause, func(tx *sql.Tx, p *Pet, _ time.Time) error {
		mine, err := getThings(tx, guildID, userID)
		if err != nil {
			return err
		}
		t := nextTrick(mine)
		if t == nil {
			return refusal(p.Name + " knows every trick there is! Show one: `mypet trick fly`")
		}
		p.Joy = min(p.Joy+5, 100)
		n := mine["training"] + 1
		if n < t.need {
			text = fmt.Sprintf("**%s** is learning **%s**. %s (%d/%d)", p.Name, t.Name, []string{"It looks at you like you're crazy.", "Almost! Almost.", "It wants a snack first.", "That was something. Not this trick, but something."}[rand.Intn(4)], n, t.need)
			return set(tx, guildID, userID, "training", n)
		}
		p.stunt, p.stuntPlace, p.trick = t.effect, t.place, t.Name
		text = fmt.Sprintf("🎓 **%s** learned a new trick: **%s**! Show it with `mypet trick %s`.", p.Name, t.Name, t.Key)
		if err := set(tx, guildID, userID, "training", 0); err != nil {
			return err
		}
		return addThing(tx, guildID, userID, trickKey+t.Key, 1)
	})
	if err != nil {
		return nil, err
	}
	return showOwn(guildID, userID, p, conf, now, join(text, did(guildID, userID, now.In(conf.location()), "train")))
}

func perform(guildID, userID int64, t *Trick, now time.Time) (*card, error) {
	text := ""
	p, conf, err := game(guildID, userID, now, "perform", 10*time.Second, func(tx *sql.Tx, p *Pet, _ time.Time) error {
		mine, err := getThings(tx, guildID, userID)
		if err != nil {
			return err
		}
		if mine[trickKey+t.Key] == 0 {
			return refusal(fmt.Sprintf("%s doesn't know **%s** yet. Train with `mypet trick`!", p.Name, t.Name))
		}
		p.stunt, p.stuntPlace, p.trick = t.effect, t.place, t.Name
		text = strings.ReplaceAll(t.texts[rand.Intn(len(t.texts))], "{pet}", "**"+p.Name+"**")
		return nil
	})
	if err != nil {
		return nil, err
	}
	return showOwn(guildID, userID, p, conf, now, text)
}

func trickList() string {
	return list(tricks, func(t Trick) string { return t.Name })
}

// Potions

var potions = []Item{
	{Key: "giant", Name: "Giant potion", Price: 25},
	{Key: "upside", Name: "Upside down potion", Price: 20},
	{Key: "ghost", Name: "Ghost potion", Price: 25},
	{Key: "rainbow", Name: "Rainbow potion", Price: 30},
	{Key: "clone", Name: "Clone potion", Price: 30},
	{Key: "disco", Name: "Disco potion", Price: 35},
}

func potionByKey(key string) *Item {
	key = strings.TrimSpace(key)
	if it := byKey(potions, key); it != nil {
		return it
	}
	return byKey(potions, key+" potion")
}

const potionTime = 3 * time.Hour

var potionTexts = map[string]string{
	"giant":   "{pet} grows, and grows, and GROWS! Please mind the clouds.",
	"upside":  "{pet} is upside down now. Or are you?",
	"ghost":   "{pet} went woooo and is see-through now.",
	"rainbow": "{pet} has all the colors. All of them.",
	"clone":   "There are three {pet} now. Nobody knows which one is real.",
	"disco":   "{pet} brought its own disco ball!",
}

func drink(guildID, userID int64, it *Item, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	p, err := withPet(guildID, userID, conf, now, func(tx *sql.Tx, p *Pet) error {
		if p.Walking {
			return p.away()
		}
		if p.Stage() == Egg {
			return refusal("Eggs can't drink. Let it hatch first.")
		}
		res, err := tx.Exec("UPDATE pets_things SET amount = amount - 1 WHERE guild_id = $1 AND owner_id = $2 AND key = $3 AND amount > 0", guildID, userID, potionKey+it.Key)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return refusal(fmt.Sprintf("You don't have a **%s**. Get one: `mypet shop %s`", it.Name, it.Key))
		}
		p.Potion, p.PotionUntil = it.Key, now.Add(potionTime)
		return nil
	})
	if errors.Is(err, errNoPet) {
		err = noPet(userID, userID)
	}
	if err != nil {
		return nil, err
	}
	text := "🧪 " + strings.ReplaceAll(potionTexts[it.Key], "{pet}", "**"+p.Name+"**")
	return showOwn(guildID, userID, p, conf, now, join(text, did(guildID, userID, now.In(conf.location()), "potion")))
}

// Blessings: only a legend can do that

func bless(guildID, userID, friendID int64, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	if userID == friendID {
		return nil, refusal("A blessing is for others: `mypet bless @friend`")
	}
	local := now.In(conf.location())
	// look at the friend first, so nothing is used up if it doesn't work
	friend, err := withPet(guildID, friendID, conf, now, nil)
	if errors.Is(err, errNoPet) {
		err = noPet(friendID, userID)
	}
	if err != nil {
		return nil, err
	}
	if friend.Stage() == Egg {
		return nil, refusal(friend.Name + " is still an egg. Wait until it hatched.")
	}
	legend, _, err := game(guildID, userID, now, "bless", 20*time.Hour, func(_ *sql.Tx, p *Pet, _ time.Time) error {
		if p.Stage() != Legend {
			return refusal("Only a legend can bless others. " + p.Name + " is on the way!")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	friend, err = withPet(guildID, friendID, conf, now, func(tx *sql.Tx, p *Pet) error {
		p.Food, p.Joy = 100, 100
		p.Growth += 6 // a quarter of a good day
		return earn(tx, guildID, friendID, 10)
	})
	if err != nil {
		return nil, err
	}
	news := join(fmt.Sprintf("🕊️ The legend **%s** blessed **%s**! It's full, happy, a bit more grown up and got %s.", legend.Name, friend.Name, coins(10)),
		did(guildID, userID, local, "bless"))
	return showOwn(guildID, userID, friend, conf, now, news)
}
