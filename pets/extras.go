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

// Surprises: now and then something shows up in the channel of the pets, and the first one gets it.

type surprise struct {
	title, text, button, emoji string
	done                       string
	coins                      int
	find, potion               bool
}

var surprises = []surprise{
	{"🌠\u2002A shooting star!", "Quick, make a wish!", "Catch it", "🌠", "caught the star. Still warm!", 20, false, false},
	{"🎈\u2002A lost balloon", "Something is tied to it, and it's flying away!", "Grab it", "🎈", "jumped and got it.", 5, false, true},
	{"📦\u2002A box. It's moving.", "Nobody knows who left it here.", "Open it", "📦", "was brave enough to look inside.", 5, true, false},
	{"🐭\u2002A mouse made of gold!", "It has way too many coins with it.", "Chase it", "🐭", "was faster. The mouse left everything behind.", 30, false, false},
	{"🧙\u2002A wizard fell asleep", "There is a bottle next to the hat. It glows.", "Borrow it", "🧪", "borrowed the bottle. The wizard is still snoring.", 0, false, true},
	{"🍪\u2002One last cookie", "It's looking at you.", "Mine!", "🍪", "ate the cookie. There was a coin inside. Several, actually.", 12, false, false},
}

const (
	surpriseChance = 40            // one of so many active minutes
	surprisePause  = 6 * time.Hour // at least
	surpriseTime   = 3 * time.Hour // then it's gone
)

func maybeSurprise(guildID int64, conf *Config) error {
	if !conf.Surprises || conf.Channel == 0 || rand.Intn(surpriseChance) != 0 {
		return nil
	}
	if ok, err := common.TryLockRedisKey("pets_surprise:"+discordgo.StrID(guildID), int(surprisePause/time.Second)); err != nil || !ok {
		return err
	}
	n, id := rand.Intn(len(surprises)), rand.Int63()
	s := surprises[n]
	if err := common.RedisPool.Do(radix.FlatCmd(nil, "SET", catchKey(id), n, "EX", int(surpriseTime/time.Second))); err != nil {
		return err
	}
	c := &card{Embed: reply(s.title, s.text+commands.RowGap+"-# The first one gets it!"), Buttons: []discordgo.TopLevelComponent{
		discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{button(s.button, s.emoji, buttonPrefix+"catch:"+discordgo.StrID(id))}},
	}}
	_, err := common.BotSession.ChannelMessageSendComplex(conf.Channel, c.message())
	return err
}

func catchKey(id int64) string { return "pets_catch:" + discordgo.StrID(id) }

func catch(guildID, id, userID int64, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	var n, first int
	if err := common.RedisPool.Do(radix.Cmd(&n, "GET", catchKey(id))); err != nil {
		return nil, err
	}
	if err := common.RedisPool.Do(radix.Cmd(&first, "DEL", catchKey(id))); err != nil {
		return nil, err
	}
	if first == 0 || n >= len(surprises) {
		return nil, refusal("Too late, it's gone!")
	}
	s, local := surprises[n], now.In(conf.location())
	r := rand.New(rand.NewSource(rand.Int63()))
	var got []string
	if s.coins > 0 {
		if err := earn(common.PQ, guildID, userID, s.coins); err != nil {
			return nil, err
		}
		got = append(got, coins(s.coins))
	}
	if s.find {
		f := pickFind(r, seasonAt(local), false)
		if err := addThing(common.PQ, guildID, userID, findKey+f.Key, 1); err != nil {
			return nil, err
		}
		got = append(got, f.Emoji+" "+f.Name)
	}
	if s.potion {
		p := potions[r.Intn(len(potions))]
		if err := addThing(common.PQ, guildID, userID, potionKey+p.Key, 1); err != nil {
			return nil, err
		}
		got = append(got, "a **"+p.Name+"**")
	}
	rows := []string{mention(userID) + " " + s.done, "**Got:** " + strings.Join(got, " and ")}
	if news := did(guildID, userID, local, "catch"); news != "" {
		rows = append(rows, news)
	}
	return &card{Embed: reply(s.title, strings.Join(rows, commands.RowGap)), Buttons: []discordgo.TopLevelComponent{}}, nil
}

// The stable: a member can have several pets, one of them is at home. For the others the time
// stands still, so nobody gets hungry there.

const stableSize = 4

const stableColumns = "guild_id, " + petColumns

// rest moves the pet at home into the stable. False if there is none.
func rest(tx *sql.Tx, guildID, userID int64) (bool, error) {
	p := &Pet{}
	err := tx.QueryRow("SELECT "+petColumns+" FROM pets WHERE guild_id = $1 AND owner_id = $2 FOR UPDATE", guildID, userID).Scan(p.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if p.Walking {
		if time.Now().Before(p.WalkUntil) {
			return false, p.away()
		}
		return false, refusal(p.Name + " just came home from a walk. Say hello first: `mypet`")
	}
	if _, err := tx.Exec("INSERT INTO pets_stable ("+stableColumns+") SELECT "+stableColumns+" FROM pets WHERE guild_id = $1 AND owner_id = $2", guildID, userID); err != nil {
		return false, err
	}
	_, err = tx.Exec("DELETE FROM pets WHERE guild_id = $1 AND owner_id = $2", guildID, userID)
	return true, err
}

func resting(db queryer, guildID, userID int64) ([]*Pet, []int64, error) {
	rows, err := db.Query("SELECT id, "+petColumns+" FROM pets_stable WHERE guild_id = $1 AND owner_id = $2 ORDER BY id", guildID, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []*Pet
	var ids []int64
	for rows.Next() {
		p, id := &Pet{}, int64(0)
		if err := rows.Scan(append([]any{&id}, p.fields()...)...); err != nil {
			return nil, nil, err
		}
		out, ids = append(out, p), append(ids, id)
	}
	return out, ids, rows.Err()
}

// stillGrowing is a pet that has to grow up before the next one can be adopted, nil if there is
// none. The ones from a nest don't count, nobody claimed them.
func stillGrowing(all []*Pet) *Pet {
	for _, p := range all {
		if p.Family == "" && p.Stage() < Adult {
			return p
		}
	}
	return nil
}

// adopt brings a new egg home. Only one at a time: the others have to be adults, and the one that
// was at home moves to the stable.
func adopt(p *Pet, guildID int64, today int) (moved bool, err error) {
	err = common.SqlTX(func(tx *sql.Tx) error {
		all, _, err := resting(tx, guildID, p.OwnerID)
		if err != nil {
			return err
		}
		home := &Pet{}
		err = tx.QueryRow("SELECT "+petColumns+" FROM pets WHERE guild_id = $1 AND owner_id = $2 FOR UPDATE", guildID, p.OwnerID).Scan(home.fields()...)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		mine := all
		if err == nil {
			mine = append([]*Pet{home}, all...)
		}
		if small := stillGrowing(mine); small != nil {
			return refusal(fmt.Sprintf("One at a time! **%s** needs you first. You can adopt another pet once it's an adult.", small.Name))
		}
		things, err := getThings(tx, guildID, p.OwnerID)
		if err != nil {
			return err
		}
		if left := things[adoptKey] + adoptRest - today; things[adoptKey] > 0 && left > 0 { // or somebody lets pets go until they like one
			return refusal("You adopted a pet not long ago. The next egg is there in " + duration(float64(left)*24) + ".")
		}
		if err := set(tx, guildID, p.OwnerID, adoptKey, today); err != nil {
			return err
		}
		if moved, err = rest(tx, guildID, p.OwnerID); err != nil {
			return err
		}
		if moved && len(all) >= stableSize {
			return refusal(fmt.Sprintf("Your stable is full, there is room for %d pets and the one at home. You could let one go with `mypet release`.", stableSize))
		}
		added, err := p.insert(tx, guildID)
		if err == nil && !added {
			err = refusal("That was a bit too fast. Try it again.")
		}
		return err
	})
	return moved, err
}

// swap brings a pet home by its name.
func swap(guildID, userID int64, name string, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	err = common.SqlTX(func(tx *sql.Tx) error {
		all, ids, err := resting(tx, guildID, userID)
		if err != nil {
			return err
		}
		for i, p := range all {
			if !strings.EqualFold(p.Name, strings.TrimSpace(name)) {
				continue
			}
			res, err := tx.Exec("DELETE FROM pets_stable WHERE id = $1", ids[i])
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n == 0 { // two clicks at once
				return errors.Join(err, refusal("That was a bit too fast. Try it again."))
			}
			if _, err := rest(tx, guildID, userID); err != nil {
				return err
			}
			p.nap(now)
			added, err := p.insert(tx, guildID)
			if err == nil && !added {
				err = refusal("That was a bit too fast. Try it again.")
			}
			return err
		}
		return refusal("There is no **" + strings.NewReplacer("*", "", "`", "", "@", "").Replace(name) + "** in your stable. See who is there: `mypet stable`")
	})
	if err != nil {
		return nil, err
	}
	p, err := withPet(guildID, userID, conf, now, nil)
	if err != nil {
		return nil, err
	}
	return showOwn(guildID, p, conf, now, "🏡 **"+p.Name+"** is back home and very excited!")
}

func stableCard(guildID, userID int64, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	all, _, err := resting(common.PQ, guildID, userID)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, refusal("Your stable is empty. Eggs from two parents wait here, see `nest`. And once your pet is an adult you can adopt another one, then the first one moves in here.")
	}
	mine, err := getThings(common.PQ, guildID, userID)
	if err != nil {
		return nil, err
	}
	local := now.In(conf.location())
	var looks []look
	var lines []string
	for _, p := range all {
		p.nap(now)
		l := p.look(Asleep, local, mine)
		l.Effect = ""
		looks = append(looks, l)
		emoji := "🥚"
		if k := kindByKey(p.Kind); k != nil && p.Stage() != Egg {
			emoji = k.Emoji
		}
		lines = append(lines, fmt.Sprintf("%s\u2002**%s:** %s", emoji, p.Name, p.napText(now)))
	}
	picture, err := paintAll(looks, local.Hour(), seasonAt(local)).png()
	if err != nil {
		return nil, err
	}
	return &card{
		Embed: &discordgo.MessageEmbed{
			Title: "🏡\u2002Your stable",
			Description: strings.Join([]string{
				strings.Join(lines, "\n"),
				"They sleep, and the time stands still for them. Only eggs keep going.",
				"**Bring one home:** `mypet stable " + all[0].Name + "`",
				fmt.Sprintf("-# %d of %d places taken", len(all), stableSize),
			}, commands.RowGap),
			Image: &discordgo.MessageEmbedImage{URL: "attachment://" + pictureName},
		},
		Picture: picture,
	}, nil
}
