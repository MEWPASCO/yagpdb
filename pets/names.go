package pets

import (
	"database/sql"
	"fmt"
	"maps"
	"math/rand"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

// Every name is there only once on a server, otherwise nobody knows who is who.

const secretName = "retro" // everybody may find that one

var babyNames = []string{"Pebble", "Biscuit", "Button", "Noodle", "Peanut", "Pickle", "Sprout", "Muffin", "Bean", "Waffle",
	"Mochi", "Pudding", "Pepper", "Nugget", "Cookie", "Maple", "Olive", "Pumpkin", "Toffee", "Cocoa",
	"Dumpling", "Taco", "Churro", "Pretzel", "Truffle", "Nacho", "Marble", "Comet", "Pixel", "Turbo",
	"Gizmo", "Ziggy", "Bubbles", "Sparky", "Fluffy", "Wiggles", "Snickers", "Clover", "Willow", "Hazel",
	"Poppy", "Juniper", "Basil", "Mango", "Kiwi", "Coconut", "Apricot", "Domino", "Bandit", "Rocket",
	"Nova", "Storm", "Shadow", "Misty", "Echo", "Blossom", "Acorn", "Thistle", "Ginger", "Chili"}

// freeName is one nobody uses yet.
func freeName(r *rand.Rand, used map[string]bool) string {
	for round := 1; ; round++ {
		for _, i := range r.Perm(len(babyNames)) {
			name := babyNames[i]
			if round > 1 {
				name = fmt.Sprintf("%s %d", name, round)
			}
			if !used[strings.ToLower(name)] {
				return name
			}
		}
	}
}

// usedNames are the names of all pets of the members, in small letters. The ones of except don't count.
func usedNames(db queryer, guildID, except int64) (map[string]bool, error) {
	rows, err := db.Query(`SELECT name FROM pets WHERE guild_id = $1 AND owner_id != 0 AND owner_id != $2
		UNION SELECT name FROM pets_stable WHERE guild_id = $1 AND owner_id != $2`, guildID, except)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	used := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		used[strings.ToLower(name)] = true
	}
	return used, rows.Err()
}

// checkName refuses a name that is taken and has some ideas.
func checkName(name string, used map[string]bool, r *rand.Rand) error {
	small := strings.ToLower(name)
	if small == secretName || !used[small] {
		return nil
	}
	used = maps.Clone(used)
	var ideas []string
	for range 3 {
		idea := freeName(r, used)
		used[strings.ToLower(idea)] = true
		ideas = append(ideas, "**"+idea+"**")
	}
	return refusal("There is a **" + name + "** here already, and nobody would know who is who. How about " + ideas[0] + ", " + ideas[1] + " or " + ideas[2] + "?")
}

func nameIsFree(guildID, ownerID int64, name string) error {
	used, err := usedNames(common.PQ, guildID, ownerID)
	if err != nil {
		return err
	}
	return checkName(name, used, rand.New(rand.NewSource(rand.Int63())))
}

// The window that asks for the name

const (
	nameInput  = "name"
	nameLength = 24
)

func adoptButton() discordgo.Button {
	b := button("Get my egg", "🥚", buttonPrefix+"adopt:0") // for everybody who clicks
	b.Style = discordgo.SuccessButton
	return b
}

func nameWindow() *discordgo.InteractionResponse {
	return &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{
			Title:    "Your new pet",
			CustomID: buttonPrefix + "adopt:0",
			Components: []discordgo.TopLevelComponent{discordgo.Label{
				Label:       "What name do you want to give it?",
				Description: "Your own idea! Leave it empty and I'll pick one.",
				Component:   discordgo.TextInput{CustomID: nameInput, Style: discordgo.TextInputShort, MaxLength: nameLength},
			}},
		},
	}
}

// canAdopt says why somebody can't get an egg right now, nil if it's fine.
func canAdopt(tx *sql.Tx, guildID, userID int64, today int) error {
	home, all, err := household(tx, guildID, userID)
	if err != nil {
		return err
	}
	if home != nil {
		return refusal("You have **" + home.Name + "** already, see it with `mypet`. More pets come from wild eggs in the pet channel, and from two parents: `nest`")
	}
	if len(all) > 0 {
		return refusal("**" + all[0].Name + "** is waiting for you in the stable: `mypet stable " + all[0].Name + "`")
	}
	things, err := getThings(tx, guildID, userID)
	if err != nil {
		return err
	}
	if left := things[adoptKey] + adoptRest - today; things[adoptKey] > 0 && left > 0 { // or somebody lets pets go until they like one
		return refusal("You adopted a pet not long ago. The next egg is there in " + duration(float64(left)*24) + ".")
	}
	return nil
}

func mayAdopt(guildID, userID int64, now time.Time) error {
	conf, err := personalConfig(guildID)
	if err != nil {
		return err
	}
	return common.SqlTX(func(tx *sql.Tx) error { return canAdopt(tx, guildID, userID, dayNumber(now.In(conf.location()))) })
}

// adoptNamed gets the egg. An empty name means the bot picks one.
func adoptNamed(guildID, userID int64, text string, now time.Time) (*card, error) {
	conf, err := personalConfig(guildID)
	if err != nil {
		return nil, err
	}
	r := rand.New(rand.NewSource(rand.Int63()))
	name := ""
	if text = strings.TrimSpace(text); text != "" {
		ok := false
		if name, ok = cleanName(text); !ok {
			return nil, refusal("**That name doesn't work.**\nUp to 24 letters and numbers please, spaces are fine too.")
		}
	}
	mine, err := getThings(common.PQ, guildID, userID)
	if err != nil {
		return nil, err
	}
	p := surpriseEgg(r, userID, name, mine, now)
	if err := adopt(p, guildID, dayNumber(now.In(conf.location())), r); err != nil {
		return nil, err
	}
	news := "🎉 " + mention(userID) + " adopted **" + p.Name + "**! What will hatch? Nobody knows."
	return show(guildID, p, conf, now, join(news, retro(guildID, userID, p.Name, now)))
}

func adopt(p *Pet, guildID int64, today int, r *rand.Rand) error {
	return common.SqlTX(func(tx *sql.Tx) error {
		if err := canAdopt(tx, guildID, p.OwnerID, today); err != nil {
			return err
		}
		used, err := usedNames(tx, guildID, 0)
		if err != nil {
			return err
		}
		if p.Name == "" {
			p.Name = freeName(r, used)
		} else if err := checkName(p.Name, used, r); err != nil {
			return err
		}
		if err := set(tx, guildID, p.OwnerID, adoptKey, today); err != nil {
			return err
		}
		added, err := p.insert(tx, guildID)
		if err == nil && !added {
			err = refusal("That was a bit too fast. Try it again.")
		}
		return err
	})
}
