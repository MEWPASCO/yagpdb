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

// Wild eggs show up in the channel of the pets when nobody expects them. The number of the egg
// decides what is inside, so the picture has the right color already.

const (
	wildPercent = 40 // of all surprises

	wildAnyKind = 15 // percent, animals that have to be unlocked too
	wildRare    = 15 // a color that has to be found otherwise
	wildPattern = 35
	wildShiny   = 3
)

func wildKey(id int64) string { return "pets_wild:" + discordgo.StrID(id) }

func wildEgg(id, ownerID int64, name string, mine things, now time.Time) *Pet {
	r := rand.New(rand.NewSource(id))
	// the color comes first: it has to be the same for everybody
	var fur, rare []string
	for _, c := range furColors {
		if !c.Special {
			fur = append(fur, c.Key)
		} else if c.Goal == "" && c.Season == always {
			rare = append(rare, c.Key)
		}
	}
	color := fur[r.Intn(len(fur))]
	if r.Intn(100) < wildRare {
		color = rare[r.Intn(len(rare))]
	}
	may := openKinds(mine)
	if r.Intn(100) < wildAnyKind {
		may = kinds
	}
	p := newPet(ownerID, name, may[r.Intn(len(may))].Key, color, now)
	p.BirthColor = color
	p.hide(r)
	if r.Intn(100) < wildPattern {
		p.Pattern = patterns[r.Intn(len(patterns))].Key
	}
	p.Shiny = r.Intn(100) < wildShiny
	return p
}

func postWild(guildID int64, conf *Config, now time.Time) error {
	id := rand.Int63()
	if err := common.RedisPool.Do(radix.FlatCmd(nil, "SET", wildKey(id), 1, "EX", int(surpriseTime/time.Second))); err != nil {
		return err
	}
	local := now.In(conf.location())
	picture, err := paint(look{Color: wildEgg(id, 0, "", nil, now).Color, Hour: local.Hour(), Season: seasonAt(local)}).png()
	if err != nil {
		return err
	}
	e := reply("🥚\u2002A wild egg!", strings.Join([]string{
		"It just lies here in the grass, all alone. Something is moving in there.",
		"Wild eggs hatch into special pets more often than others.",
		"-# The first one who has room takes it home. Pets that are still growing up want you for themselves.",
	}, commands.RowGap))
	e.Image = &discordgo.MessageEmbedImage{URL: "attachment://" + pictureName}
	c := &card{Embed: e, Picture: picture, Buttons: []discordgo.TopLevelComponent{
		discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{button("Take it home", "🥚", buttonPrefix+"wild:"+discordgo.StrID(id))}},
	}}
	_, err = common.BotSession.ChannelMessageSendComplex(conf.Channel, c.message())
	return err
}

// household is the pet at home, nil if there is none, and those in the stable.
func household(tx *sql.Tx, guildID, userID int64) (home *Pet, all []*Pet, err error) {
	if all, _, err = resting(tx, guildID, userID); err != nil {
		return nil, nil, err
	}
	p := &Pet{}
	err = tx.QueryRow("SELECT "+petColumns+" FROM pets WHERE guild_id = $1 AND owner_id = $2 FOR UPDATE", guildID, userID).Scan(p.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, all, nil
	}
	return p, all, err
}

func takeWild(guildID, id, userID int64, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	var there int
	if err := common.RedisPool.Do(radix.Cmd(&there, "EXISTS", wildKey(id))); err != nil {
		return nil, err
	}
	gone := refusal("Too late, somebody else took it home!")
	if there == 0 {
		return nil, gone
	}
	var p *Pet
	atHome := false
	err = common.SqlTX(func(tx *sql.Tx) error {
		home, all, err := household(tx, guildID, userID)
		if err != nil {
			return err
		}
		mine, err := getThings(tx, guildID, userID)
		if err != nil {
			return err
		}
		used, everybody := map[string]bool{}, all
		if home != nil {
			everybody = append([]*Pet{home}, all...)
		}
		for _, x := range everybody {
			used[strings.ToLower(x.Name)] = true
		}
		if small := stillGrowing(everybody); small != nil {
			return refusal(fmt.Sprintf("**%s** is still growing up and wants you for itself. You can take a wild egg once it's an adult.", small.Name))
		}
		if home != nil && len(all) >= stableSize {
			return refusal("Your stable is full, there is no room for another egg.")
		}
		p, atHome = wildEgg(id, userID, freeName(rand.New(rand.NewSource(rand.Int63())), used), mine, now), home == nil
		table := "pets_stable"
		if atHome {
			table = "pets"
		}
		added, err := p.insertInto(tx, table, guildID)
		if err != nil {
			return err
		}
		if !added {
			return refusal("That was a bit too fast. Try it again.")
		}
		// last, so that nobody loses the egg to somebody who has no room for it
		var first int
		if err := common.RedisPool.Do(radix.Cmd(&first, "DEL", wildKey(id))); err != nil {
			return err
		}
		if first == 0 {
			return gone
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	where := "It waits in the stable, bring it home with `mypet stable " + p.Name + "`."
	if atHome {
		where = "It's at home already, see it with `mypet`."
	}
	rows := []string{mention(userID) + " took the egg home and called it **" + p.Name + "**.", where, "-# Another name: `mypet rename Luna`, when it's at home"}
	if news := did(guildID, userID, now.In(conf.location()), "wild"); news != "" {
		rows = append(rows, news)
	}
	return &card{Embed: reply("🥚\u2002A wild egg!", strings.Join(rows, commands.RowGap)), Buttons: []discordgo.TopLevelComponent{}}, nil
}

// Characters

type Trait struct {
	Key, Name, bonus string
	texts            []string
}

const (
	lazyFood  = .75 // of the normal hunger
	braveWalk = 5   // coins more
	cheekyWin = 2   // coins more for playing
	shyJoy    = 8   // more from a cuddle
)

var traits = []Trait{
	{"lazy", "Lazy", "gets hungry more slowly", []string{"{pet} would do a trick, but it's lying so comfortably.", "{pet} blinked once. That was the sport for today.", "{pet} is practicing sleeping. For later."}},
	{"brave", "Brave", "brings more coins from walks", []string{"{pet} barked at a shadow and won.", "{pet} looks ready for an adventure.", "{pet} guards the bowl. Nobody asked for it."}},
	{"cheeky", "Cheeky", "earns more when you play, and gets into trouble", []string{"{pet} hid your left shoe. The hunt is on.", "{pet} looks way too innocent.", "{pet} just knocked something over and watches you."}},
	{"shy", "Shy", "loves cuddles more than others", []string{"{pet} peeks out from behind the bowl.", "{pet} comes a little closer. Only for you.", "{pet} pretends not to look at you."}},
}

func traitByKey(key string) *Trait {
	for i := range traits {
		if traits[i].Key == key {
			return &traits[i]
		}
	}
	return nil
}

// Moments are small and rare: something every few days, only when somebody looks at the own pet.

type moment struct {
	text      string
	coins     int
	food, joy float64
	find      bool
	stunt     string // only in this picture
	potion    string // stays for a while
}

var moments = []moment{
	{text: "{pet} found something shiny under the cushion and is very proud.", coins: 15, joy: 10},
	{text: "{pet} has the hiccups! Hic. Every time it jumps a little.", coins: 5, joy: 10, stunt: "jump"},
	{text: "{pet} stole a snack from the server pet. Nobody saw it. Except you.", food: 40, joy: 10},
	{text: "{pet} saw itself in a mirror and now believes it has siblings.", coins: 5, joy: 20, stunt: "clone"},
	{text: "{pet} fell into a bucket of paint. It says it was on purpose.", joy: 15, potion: "rainbow"},
	{text: "A butterfly landed on the nose of {pet}. It didn't move for ten minutes.", coins: 5, joy: 100},
	{text: "{pet} dug a hole behind the house and found something.", joy: 10, find: true},
	{text: "{pet} thinks nobody is watching and practices flying.", coins: 10, joy: 10, stunt: "fly"},
}

const (
	momentChance = 3 // one of so many looks, once the pause is over
	momentTime   = time.Hour
)

// momentPause is 2 to 5 days, and half of that for cheeky ones.
func momentPause(r *rand.Rand, trait string) time.Duration {
	d := 48*time.Hour + time.Duration(r.Int63n(int64(72*time.Hour)))
	if trait == "cheeky" {
		d /= 2
	}
	return d
}

// maybeMoment returns the pet and the news, "" if nothing happened.
func maybeMoment(guildID int64, p *Pet, conf *Config, now time.Time) (*Pet, string, error) {
	r, local := rand.New(rand.NewSource(rand.Int63())), now.In(conf.location())
	if p.awake(local.Hour()) != nil || p.Announced == Egg || p.homeNews != "" || r.Intn(momentChance) != 0 {
		return p, "", nil
	}
	key := fmt.Sprintf("pets_moment:%d:%d", guildID, p.OwnerID)
	if left, err := lockFor(key, momentPause(r, p.Trait)); err != nil || left > 0 {
		return p, "", err
	}
	m := moments[r.Intn(len(moments))]
	text := "✨ **A special moment!**\n" + strings.ReplaceAll(m.text, "{pet}", "**"+p.Name+"**")
	after, err := withPet(guildID, p.OwnerID, conf, now, func(tx *sql.Tx, p *Pet) error {
		p.Food, p.Joy = min(p.Food+m.food, 100), min(p.Joy+m.joy, 100)
		p.stunt = m.stunt
		if m.potion != "" && !now.Before(p.PotionUntil) {
			p.Potion, p.PotionUntil = m.potion, now.Add(momentTime)
		}
		if m.find {
			f := pickFind(r, seasonAt(local), p.Stage() == Legend)
			text += "\n**Got:** " + f.Emoji + " " + f.Name
			if err := addThing(tx, guildID, p.OwnerID, findKey+f.Key, 1); err != nil {
				return err
			}
		}
		if m.coins > 0 {
			text += "\n**Got:** " + coins(m.coins)
			return earn(tx, guildID, p.OwnerID, m.coins)
		}
		return nil
	})
	if err != nil {
		unlock(key)
		return p, "", err
	}
	return after, join(text, did(guildID, p.OwnerID, local, "moment")), nil
}
