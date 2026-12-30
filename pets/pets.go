// Package pets gives the server a pet that lives from chatting, and every member one of their own.
// AVARIA addition, not part of upstream YAGPDB.
package pets

import (
	"database/sql"
	"errors"
	"fmt"
	"math/rand"
	"regexp"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/mediocregopher/radix/v3"
)

type Plugin struct{}

func (p *Plugin) PluginInfo() *common.PluginInfo {
	return &common.PluginInfo{
		Name:     "Pets",
		SysName:  "pets",
		Category: common.PluginCategoryMisc,
	}
}

var logger = common.GetPluginLogger(&Plugin{})

func RegisterPlugin() {
	common.RegisterPlugin(&Plugin{})
	common.InitSchemas("pets", dbSchemas...)
}

// owner_id 0 is the pet of the server. Its name and looks come from the settings.
var dbSchemas = []string{`
CREATE TABLE IF NOT EXISTS pets (
	guild_id BIGINT NOT NULL,
	owner_id BIGINT NOT NULL,
	name TEXT NOT NULL,
	kind TEXT NOT NULL,
	color TEXT NOT NULL,
	item TEXT NOT NULL DEFAULT '',
	food DOUBLE PRECISION NOT NULL,
	joy DOUBLE PRECISION NOT NULL,
	growth DOUBLE PRECISION NOT NULL,
	announced SMALLINT NOT NULL DEFAULT 0,
	hungry_told_at TIMESTAMPTZ NOT NULL DEFAULT 'epoch',
	born_at TIMESTAMPTZ NOT NULL,
	updated_at TIMESTAMPTZ NOT NULL,
	PRIMARY KEY (guild_id, owner_id)
);
`, `
CREATE TABLE IF NOT EXISTS pets_friends (
	guild_id BIGINT NOT NULL,
	owner_id BIGINT NOT NULL,
	user_id BIGINT NOT NULL,
	visits INT NOT NULL,
	PRIMARY KEY (guild_id, owner_id, user_id)
);
`, `
CREATE TABLE IF NOT EXISTS pets_configs (
	guild_id BIGINT PRIMARY KEY,
	enabled BOOLEAN NOT NULL,
	personal BOOLEAN NOT NULL,
	name TEXT NOT NULL,
	kind TEXT NOT NULL,
	color TEXT NOT NULL,
	item TEXT NOT NULL,
	channel_id BIGINT NOT NULL,
	tell_hungry BOOLEAN NOT NULL,
	messages INT NOT NULL,
	timezone TEXT NOT NULL,
	pictures TEXT NOT NULL
);
`, `
ALTER TABLE pets ADD COLUMN IF NOT EXISTS place TEXT NOT NULL DEFAULT 'garden';
`, `
ALTER TABLE pets ADD COLUMN IF NOT EXISTS walking BOOLEAN NOT NULL DEFAULT false;
`, `
ALTER TABLE pets ADD COLUMN IF NOT EXISTS walk_until TIMESTAMPTZ NOT NULL DEFAULT 'epoch';
`, `
ALTER TABLE pets_configs ADD COLUMN IF NOT EXISTS place TEXT NOT NULL DEFAULT 'garden';
`, `
CREATE TABLE IF NOT EXISTS pets_things (
	guild_id BIGINT NOT NULL,
	owner_id BIGINT NOT NULL,
	key TEXT NOT NULL,
	amount INT NOT NULL,
	PRIMARY KEY (guild_id, owner_id, key)
);
`, `
ALTER TABLE pets ADD COLUMN IF NOT EXISTS potion TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE pets ADD COLUMN IF NOT EXISTS potion_until TIMESTAMPTZ NOT NULL DEFAULT 'epoch';
`, `
ALTER TABLE pets_configs ADD COLUMN IF NOT EXISTS surprises BOOLEAN NOT NULL DEFAULT true;
`, `
CREATE TABLE IF NOT EXISTS pets_stable (
	id BIGSERIAL PRIMARY KEY,
	guild_id BIGINT NOT NULL,
	owner_id BIGINT NOT NULL,
	name TEXT NOT NULL,
	kind TEXT NOT NULL,
	color TEXT NOT NULL,
	item TEXT NOT NULL,
	food DOUBLE PRECISION NOT NULL,
	joy DOUBLE PRECISION NOT NULL,
	growth DOUBLE PRECISION NOT NULL,
	announced SMALLINT NOT NULL,
	hungry_told_at TIMESTAMPTZ NOT NULL,
	born_at TIMESTAMPTZ NOT NULL,
	updated_at TIMESTAMPTZ NOT NULL,
	place TEXT NOT NULL,
	walking BOOLEAN NOT NULL,
	walk_until TIMESTAMPTZ NOT NULL,
	potion TEXT NOT NULL,
	potion_until TIMESTAMPTZ NOT NULL
);
`, `
CREATE INDEX IF NOT EXISTS pets_stable_owner_idx ON pets_stable (guild_id, owner_id);
`, `
-- pets that hatched before there were goals
INSERT INTO pets_things (guild_id, owner_id, key, amount)
	SELECT guild_id, owner_id, 'had:' || kind, 1 FROM pets WHERE owner_id != 0 AND announced > 0
	ON CONFLICT DO NOTHING;
`, `
INSERT INTO pets_things (guild_id, owner_id, key, amount)
	SELECT guild_id, owner_id, 'stat:stage', announced FROM pets WHERE owner_id != 0 AND announced > 0
	ON CONFLICT DO NOTHING;
`, `
ALTER TABLE pets ADD COLUMN IF NOT EXISTS pattern TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE pets_stable ADD COLUMN IF NOT EXISTS pattern TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE pets ADD COLUMN IF NOT EXISTS shiny BOOLEAN NOT NULL DEFAULT false;
`, `
ALTER TABLE pets_stable ADD COLUMN IF NOT EXISTS shiny BOOLEAN NOT NULL DEFAULT false;
`, `
ALTER TABLE pets ADD COLUMN IF NOT EXISTS family TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE pets_stable ADD COLUMN IF NOT EXISTS family TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE pets ADD COLUMN IF NOT EXISTS birth_color TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE pets_stable ADD COLUMN IF NOT EXISTS birth_color TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE pets ADD COLUMN IF NOT EXISTS trait TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE pets_stable ADD COLUMN IF NOT EXISTS trait TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE pets ADD COLUMN IF NOT EXISTS walk_minutes INT NOT NULL DEFAULT 0;
`, `
ALTER TABLE pets_stable ADD COLUMN IF NOT EXISTS walk_minutes INT NOT NULL DEFAULT 0;
`, `
-- on how many days the pets of two members met, a is the smaller id
CREATE TABLE IF NOT EXISTS pets_pairs (
	guild_id BIGINT NOT NULL,
	a BIGINT NOT NULL,
	b BIGINT NOT NULL,
	days INT NOT NULL,
	last_day INT NOT NULL,
	PRIMARY KEY (guild_id, a, b)
);
`}

const defaultTimezone = "Europe/Berlin"

type Config struct {
	Enabled    bool   `schema:"enabled"`  // the server pet
	Personal   bool   `schema:"personal"` // the pets of the members
	Name       string `schema:"name" valid:",1,24"`
	Kind       string `schema:"kind" valid:",1,20"`
	Color      string `schema:"color" valid:",1,20"`
	Item       string `schema:"item" valid:",0,20"`
	Channel    int64  `schema:"channel" valid:"channel,true"`
	TellHungry bool   `schema:"tell_hungry"`
	Messages   int    `schema:"messages" valid:"1,100000"` // a day, to keep it full
	Timezone   string `schema:"timezone" valid:",1,64"`
	Pictures   string `schema:"pictures" valid:",0,3000"` // own pictures, one link per stage
	Place      string `schema:"place" valid:",1,20"`
	Surprises  bool   `schema:"surprises"` // things to catch in the channel
}

func defaultConfig() *Config {
	return &Config{Name: "Avi", Kind: "wolf", Color: "purple", TellHungry: true, Messages: 100, Timezone: defaultTimezone, Place: "garden", Surprises: true}
}

const configColumns = "enabled, personal, name, kind, color, item, channel_id, tell_hungry, messages, timezone, pictures, place, surprises"

func (c *Config) fields() []any {
	return []any{&c.Enabled, &c.Personal, &c.Name, &c.Kind, &c.Color, &c.Item, &c.Channel, &c.TellHungry, &c.Messages, &c.Timezone, &c.Pictures, &c.Place, &c.Surprises}
}

func GetConfig(guildID int64) (*Config, error) {
	c := defaultConfig()
	err := common.PQ.QueryRow("SELECT "+configColumns+" FROM pets_configs WHERE guild_id = $1", guildID).Scan(c.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultConfig(), nil
	}
	return c, err
}

func (c *Config) Save(guildID int64) error {
	_, err := common.PQ.Exec(`INSERT INTO pets_configs (guild_id, `+configColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (guild_id) DO UPDATE SET enabled = $2, personal = $3, name = $4, kind = $5, color = $6, item = $7,
			channel_id = $8, tell_hungry = $9, messages = $10, timezone = $11, pictures = $12, place = $13, surprises = $14`,
		append([]any{guildID}, c.fields()...)...)
	return err
}

func (c *Config) location() *time.Location {
	for _, name := range []string{c.Timezone, defaultTimezone} {
		if loc, err := time.LoadLocation(name); err == nil && name != "" {
			return loc
		}
	}
	return time.UTC
}

// on says if this pet may be used at the moment.
func (c *Config) on(ownerID int64) bool {
	if ownerID == 0 {
		return c.Enabled
	}
	return c.Personal
}

type Stage int

const (
	Egg Stage = iota
	Baby
	Kid
	Teen
	Adult
	Legend
)

var stageNames = []string{"Egg", "Baby", "Kid", "Teen", "Adult", "Legend"}

func (s Stage) String() string { return stageNames[s] }

type Mood int

const (
	Fine Mood = iota
	Happy
	Hungry
	Sad
	Asleep
)

// An egg hatches here. Those of members start lower, so they take 8 to 24 hours, and three days
// with two parents.
const (
	eggHours  = 12.0
	nestHours = 72.0
)

const (
	low = 25.0 // under this it is unwell and doesn't grow

	serverFoodPerHour = 100.0 / 36
	ownFoodPerHour    = 100.0 / 120 // full for five days, and an empty bowl only makes it sad
	joyPerHour        = 100.0 / 120

	// The server pet is looked after every minute. A longer gap means the bot or the pet was off,
	// and nobody could have fed it then.
	serverMaxGap = time.Hour
)

type Pet struct {
	OwnerID      int64 // 0 = everybody
	Name         string
	Kind         string
	Color        string
	Item         string
	Food, Joy    float64 // 0 to 100
	Growth       float64 // hours it was doing well
	Announced    Stage   // the last stage somebody was told about
	HungryToldAt time.Time
	BornAt       time.Time
	UpdatedAt    time.Time
	Place        string
	Walking      bool
	WalkUntil    time.Time // of the last walk

	Potion      string
	PotionUntil time.Time

	Pattern    string // "" for most of them
	Shiny      bool
	Family     string // parents and grandparents, see family()
	BirthColor string // what it hatched with
	Trait      string // its character

	WalkMinutes int // how long the last walk is

	homeNews          string // what just happened on its own, not saved
	stunt, stuntPlace string // the trick it shows right now, not saved
	trick             string // and its name
}

func newPet(ownerID int64, name, kind, color string, now time.Time) *Pet {
	return &Pet{OwnerID: ownerID, Name: name, Kind: kind, Color: color, Food: 80, Joy: 80, HungryToldAt: time.Unix(0, 0), BornAt: now, UpdatedAt: now, Place: "garden", WalkUntil: time.Unix(0, 0), PotionUntil: time.Unix(0, 0)}
}

// stageHours returns how many good hours a stage starts at.
func (p *Pet) stageHours(s Stage) float64 {
	return [...]float64{0, eggHours, 3 * 24, 10 * 24, 30 * 24, 100 * 24}[s]
}

func (p *Pet) Stage() Stage {
	for s := Legend; s > Egg; s-- {
		if p.Growth >= p.stageHours(s) {
			return s
		}
	}
	return Egg
}

func (p *Pet) hatching() float64 {
	left, done := eggHours-p.Growth, p.UpdatedAt.Sub(p.BornAt).Hours()
	if left <= 0 {
		return 1
	}
	return max(done, 0) / (max(done, 0) + left)
}

// advance lets the time pass since the last look at the pet.
func (p *Pet) advance(now time.Time) {
	gap := now.Sub(p.UpdatedAt)
	if gap <= 0 {
		return
	}
	p.UpdatedAt = now
	foodPerHour := ownFoodPerHour
	if p.OwnerID == 0 {
		gap = min(gap, serverMaxGap)
		foodPerHour = serverFoodPerHour
	} else if p.Trait == "lazy" {
		foodPerHour *= lazyFood
	}
	hours := gap.Hours()

	if left := p.stageHours(Baby) - p.Growth; left > 0 { // an egg needs nothing
		if hours < left {
			p.Growth += hours
			return
		}
		p.Growth = p.stageHours(Baby)
		hours -= left
	}
	p.Growth += max(min(hours, (p.Food-low)/foodPerHour, (p.Joy-low)/joyPerHour), 0)
	p.Food = max(p.Food-hours*foodPerHour, 0)
	p.Joy = max(p.Joy-hours*joyPerHour, 0)
}

func isNight(hour int) bool { return hour >= 23 || hour < 7 }

func (p *Pet) mood(hour int) Mood {
	switch {
	case isNight(hour):
		return Asleep
	case p.Food < low:
		return Hungry
	case p.Joy < low:
		return Sad
	case p.Food >= 60 && p.Joy >= 60:
		return Happy
	}
	return Fine
}

// look is how it looks right now, with the time of the server.
func (p *Pet) look(mood Mood, now time.Time, mine things) look {
	l := look{Kind: p.Kind, Color: p.Color, Stage: p.Stage(), Mood: mood, Hour: now.Hour(), Food: p.Food, Hatching: p.hatching(),
		Season: seasonAt(now), Away: p.Walking, Pattern: p.Pattern, Shiny: p.Shiny, Furniture: mine.furniture()}
	if it := itemByKey(p.Item); it != nil && p.owns(it, itemKey, mine) {
		l.Item = it.Key
	}
	if it := placeByKey(p.Place); it != nil && (p.OwnerID == 0 || p.owns(it, placeKey, mine)) {
		l.Place = it.Key
	}
	if now.Before(p.PotionUntil) && l.Stage != Egg {
		l.Effect = p.Potion
	}
	if p.stunt != "" {
		l.Effect = p.stunt
	}
	if p.stuntPlace != "" {
		l.Place = p.stuntPlace
	}
	return l
}

func kindByKey(key string) *Kind {
	for i, k := range kinds {
		if strings.EqualFold(k.Key, key) {
			return &kinds[i]
		}
	}
	return nil
}

func colorByKey(key string) *Color {
	if rest, ok := strings.CutPrefix(key, mixPrefix); ok {
		return mixedColor(rest)
	}
	if strings.EqualFold(key, "gray") {
		key = "grey"
	}
	for i, c := range furColors {
		if strings.EqualFold(c.Key, key) || strings.EqualFold(c.Name, key) {
			return &furColors[i]
		}
	}
	return nil
}

// No dots, slashes or @, so a name can't be a link or a ping.
var goodName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{M}\p{N} '\-]{0,23}$`)

func cleanName(s string) (string, bool) {
	s = strings.Join(strings.Fields(s), " ")
	return s, goodName.MatchString(s)
}

// Database

const petColumns = "owner_id, name, kind, color, item, food, joy, growth, announced, hungry_told_at, born_at, updated_at, place, walking, walk_until, potion, potion_until, pattern, shiny, family, birth_color, trait, walk_minutes"

func (p *Pet) fields() []any {
	return []any{&p.OwnerID, &p.Name, &p.Kind, &p.Color, &p.Item, &p.Food, &p.Joy, &p.Growth, &p.Announced, &p.HungryToldAt, &p.BornAt, &p.UpdatedAt, &p.Place, &p.Walking, &p.WalkUntil, &p.Potion, &p.PotionUntil, &p.Pattern, &p.Shiny, &p.Family, &p.BirthColor, &p.Trait, &p.WalkMinutes}
}

type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// insert returns false if there was a pet already.
func (p *Pet) insert(db execer, guildID int64) (bool, error) {
	return p.insertInto(db, "pets", guildID)
}

func (p *Pet) insertInto(db execer, table string, guildID int64) (bool, error) {
	res, err := db.Exec("INSERT INTO "+table+" (guild_id, "+petColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24) ON CONFLICT DO NOTHING",
		append([]any{guildID}, p.fields()...)...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

var errNoPet = errors.New("no pet")

// withPet loads a pet, lets the time pass, runs f and saves it. Clicks at the same time wait for
// each other. errNoPet if there is none; an error from f changes nothing.
func withPet(guildID, ownerID int64, conf *Config, now time.Time, f func(tx *sql.Tx, p *Pet) error) (*Pet, error) {
	p := &Pet{}
	err := common.SqlTX(func(tx *sql.Tx) error {
		if ownerID == 0 {
			if _, err := newPet(0, conf.Name, conf.Kind, conf.Color, now).insert(tx, guildID); err != nil {
				return err
			}
		}
		err := tx.QueryRow("SELECT "+petColumns+" FROM pets WHERE guild_id = $1 AND owner_id = $2 FOR UPDATE", guildID, ownerID).Scan(p.fields()...)
		if errors.Is(err, sql.ErrNoRows) {
			return errNoPet
		}
		if err != nil {
			return err
		}
		if ownerID == 0 {
			p.Name, p.Kind, p.Color, p.Item = conf.Name, conf.Kind, conf.Color, conf.Item
			p.Place = conf.Place
		}
		if ownerID != 0 && p.Trait == "" {
			p.Trait = traits[rand.Intn(len(traits))].Key
		}
		p.advance(now)
		if ownerID != 0 {
			if err := p.surprises(tx, guildID, now, conf); err != nil {
				return err
			}
		}
		if f != nil {
			if err := f(tx, p); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`UPDATE pets SET name = $3, kind = $4, color = $5, item = $6, food = $7, joy = $8, growth = $9,
			announced = $10, hungry_told_at = $11, born_at = $12, updated_at = $13,
			place = $14, walking = $15, walk_until = $16, potion = $17, potion_until = $18, pattern = $19, shiny = $20, family = $21, birth_color = $22, trait = $23, walk_minutes = $24 WHERE guild_id = $1 AND owner_id = $2`,
			append([]any{guildID}, p.fields()...)...)
		return err
	})
	if err != nil {
		return nil, err
	}
	if p.homeNews != "" {
		saveNews(guildID, ownerID, p.homeNews)
	}
	return p, nil
}

// The news about a pet wait until somebody looks at it. It can also come home or hatch while its
// owner is in the shop or on a visit, and nobody would hear about it.

func newsKey(guildID, ownerID int64) string { return fmt.Sprintf("pets_news:%d:%d", guildID, ownerID) }

func saveNews(guildID, ownerID int64, text string) {
	key := newsKey(guildID, ownerID)
	err := common.RedisPool.Do(radix.Cmd(nil, "RPUSH", key, text))
	if err == nil {
		err = common.RedisPool.Do(radix.Cmd(nil, "EXPIRE", key, "2592000")) // 30 days
	}
	if err != nil {
		logger.WithError(err).WithField("guild", guildID).Error("pets: couldn't keep the news")
	}
}

func takeNews(guildID, ownerID int64) string {
	text := readNews(guildID, ownerID)
	if text != "" {
		unlock(newsKey(guildID, ownerID))
	}
	return text
}

func readNews(guildID, ownerID int64) string {
	var all []string
	if err := common.RedisPool.Do(radix.Cmd(&all, "LRANGE", newsKey(guildID, ownerID), "0", "-1")); err != nil {
		logger.WithError(err).WithField("guild", guildID).Error("pets: couldn't load the news")
	}
	return strings.Join(all[max(len(all)-5, 0):], "\n\n")
}

// surprises is what happens to the pet of a member while nobody looks.
func (p *Pet) surprises(tx *sql.Tx, guildID int64, now time.Time, conf *Config) error {
	s := seasonAt(now.In(conf.location()))
	if p.Walking && !now.Before(p.WalkUntil) {
		return p.comeHome(tx, guildID, s)
	}
	if p.Stage() == Egg || p.Announced != Egg {
		return nil
	}
	if _, err := once(tx, guildID, p.OwnerID, hadKey+p.Kind); err != nil {
		return err
	}
	isNew := false
	for _, key := range p.dexKeys() {
		first, err := once(tx, guildID, p.OwnerID, key)
		if err != nil {
			return err
		}
		isNew = isNew || first
	}
	if isNew {
		p.homeNews = "📚 New in your collection! `nest collection`"
	}
	if c := colorByKey(p.Color); c != nil && c.Special && c.Goal == "" && !strings.HasPrefix(c.Key, mixPrefix) { // a rare one is found that way too
		if _, err := once(tx, guildID, p.OwnerID, colorKey+c.Key); err != nil {
			return err
		}
	}
	if !p.canBeLucky() {
		return nil
	}
	mine, err := getThings(tx, guildID, p.OwnerID)
	if err != nil || mine[luckyEgg] > 0 {
		return err
	}
	if err := addThing(tx, guildID, p.OwnerID, luckyEgg, 1); err != nil {
		return err
	}
	if c := rollEgg(rand.New(rand.NewSource(rand.Int63())), s); c != nil {
		p.Color, p.BirthColor = c.Key, c.Key
		p.homeNews = join(p.homeNews, "✨ What a lucky egg! It has a very rare color: **"+c.Name+"**.")
		return addThing(tx, guildID, p.OwnerID, colorKey+c.Key, 1)
	}
	return nil
}

// canBeLucky: a color from the parents or a rare one from a wild egg stays as it is.
func (p *Pet) canBeLucky() bool {
	c := colorByKey(p.Color)
	return p.Family == "" && (c == nil || !c.Special)
}

func releasePet(guildID, ownerID int64) error {
	return common.SqlTX(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM pets_friends WHERE guild_id = $1 AND owner_id = $2", guildID, ownerID); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM pets WHERE guild_id = $1 AND owner_id = $2", guildID, ownerID)
		return err
	})
}

func addVisit(db execer, guildID, ownerID, userID int64) error {
	_, err := db.Exec(`INSERT INTO pets_friends (guild_id, owner_id, user_id, visits) VALUES ($1, $2, $3, 1)
		ON CONFLICT (guild_id, owner_id, user_id) DO UPDATE SET visits = pets_friends.visits + 1`, guildID, ownerID, userID)
	return err
}

// bestFriend is who looked after the pet the most, 0 if nobody did. The owner doesn't count.
func bestFriend(guildID, ownerID int64) (int64, error) {
	var id int64
	err := common.PQ.QueryRow(`SELECT user_id FROM pets_friends WHERE guild_id = $1 AND owner_id = $2 AND user_id != $2
		ORDER BY visits DESC, user_id LIMIT 1`, guildID, ownerID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// oldestPets returns the pets of the members, the most grown up first.
func oldestPets(guildID int64, limit int) ([]*Pet, error) {
	rows, err := common.PQ.Query("SELECT "+petColumns+" FROM pets WHERE guild_id = $1 AND owner_id != 0 ORDER BY growth DESC, born_at LIMIT $2", guildID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Pet
	for rows.Next() {
		p := &Pet{}
		if err := rows.Scan(p.fields()...); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func mention(userID int64) string { return "<@" + discordgo.StrID(userID) + ">" }
