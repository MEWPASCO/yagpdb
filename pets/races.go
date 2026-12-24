package pets

import (
	"bytes"
	"database/sql"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/commands"
	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/mediocregopher/radix/v3"
)

// Races: somebody opens one, others join with a button, and then there is a moving picture.
// Joining is free and everybody gets something.

const (
	raceWait   = 90 * time.Second // to join
	racePause  = time.Hour        // per member
	raceMax    = 6
	raceMin    = 4 // strangers fill up the lanes
	raceFrames = 40
)

var raceCoins = []int{15, 8, 4, 2, 2, 2}

type runner struct {
	name  string
	owner int64 // 0 for strangers
	look  look
	at    [raceFrames + 1]float64 // 0 to 1, over 1 is behind the line
	time  float64                 // when it crossed the line, in frames
	place int                     // 1 is the winner
}

var strangers = []string{"Sir Fluffington", "Captain Sock", "Professor Zoom", "Lady Turbo", "Kevin", "Mister Nap", "Doctor Beans"}

func stranger(r *rand.Rand, name string) *runner {
	k := kinds[r.Intn(7)] // the ones everybody knows
	var plain []string
	for _, c := range furColors {
		if !c.Special {
			plain = append(plain, c.Key)
		}
	}
	return &runner{name: name, look: look{Kind: k.Key, Color: plain[r.Intn(len(plain))], Stage: Kid, Mood: Fine, Hour: 13}}
}

// run lets them race and sorts them, the winner first. Pets in a good mood are a tiny bit faster.
func run(r *rand.Rand, all []*runner) []*runner {
	for _, x := range all {
		steps, sum := [raceFrames]float64{}, 0.0
		speed := 1.0
		for i := range steps {
			if i%6 == 0 {
				speed = .35 + r.Float64()*1.3
			}
			steps[i] = speed
			sum += speed
		}
		end := float64(raceFrames) * (.72 + r.Float64()*.2)
		if x.look.Mood == Happy {
			end -= float64(raceFrames) * .02
		}
		// stretch it so that it crosses the line at the end it has
		done := 0.0
		for i := range int(end) {
			done += steps[i]
		}
		for i := range steps {
			x.at[i+1] = x.at[i] + steps[i]/done
		}
		x.time = end
	}
	out := append([]*runner{}, all...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].time < out[j].time })
	for i, x := range out {
		x.place = i + 1
	}
	return out
}

var digits = []string{".#. ##. .#. .#. ###", "##. ..# .#. #.. ###", "##. ..# .#. ..# ##.", "#.# #.# ### ..# ..#", "### #.. ##. ..# ##.", ".## #.. ### #.# ###"}

const (
	raceWidth = 130
	laneSize  = 21
	raceTop   = 33
	raceStart = 14
	raceLine  = 104
)

func paintRace(all []*runner, frame int) *canvas {
	h := raceTop + len(all)*laneSize + 4
	c := newCanvas(raceWidth, h, 4)
	c.bands(0, 0, c.w, 20, rgb(0x6FB6EA), rgb(0x92CEF2), rgb(0xB8E2F8))
	for x := range c.w { // the crowd
		c.rect(x, 12, 1, 8, rgb(0x5B4A7A))
	}
	for i := range 2 * c.w / 5 {
		x, y := i%(c.w/5)*5+i/(c.w/5)*2, 11+i/(c.w/5)*4
		jump := (i*7 + frame/2) % 5 / 4
		c.rect(x, y-jump, 3, 3, rgb([]uint32{0xF2C9A0, 0xC98F63, 0xFFE0C4, 0x8A5C40}[i%4]))
		c.rect(x, y-jump+3, 3, 2, rgb([]uint32{0xF0587C, 0x4E86C6, 0xFFCB3D, 0x57B87C, 0xB06CF0}[i*3%5]))
	}
	c.rect(0, 20, c.w, 2, rgb(0xF4F0E8))
	c.rect(0, 22, c.w, h-22, rgb(0x7CC858))
	c.rect(0, 25, c.w, h-27, rgb(0xD98E5A))
	for i := range len(all) + 1 {
		c.rect(0, 25+i*laneSize, c.w, 1, rgb(0xF6E3CC))
	}
	for y := 25; y < h-2; y++ {
		for x := range 6 {
			c.set(raceLine+x, y, rgb([]uint32{0xFFFFFF, 0x2A2636}[(x/2+y/2)%2]))
		}
	}
	for i, x := range all {
		if x.at[frame] >= 1 && x.place >= 1 && x.place <= len(digits) { // the place, on the lane
			v := rgb([]uint32{0xFFE066, 0xE8ECF8, 0x8A4A1E, 0xF6E3CC, 0xF6E3CC, 0xF6E3CC}[x.place-1])
			for y, row := range strings.Fields(digits[x.place-1]) {
				for xx, b := range row {
					if b == '#' {
						c.rect(6+xx*2, raceTop+i*laneSize-2+y*2, 2, 2, v)
					}
				}
			}
		}
		at := min(x.at[frame], 1.12)
		px := raceStart + int(at*float64(raceLine-raceStart))
		py := raceTop + i*laneSize + 10
		hop := 0
		if frame > 0 && at < 1.12 {
			hop = []int{0, 2, 3, 2}[(frame+i)%4]
		}
		l := x.look
		if at >= 1 {
			l.Mood = Happy
		}
		c.shadow(px-6, py, 11)
		pet := newCanvas(48, 40, 1) // without its own shadow, that one stays on the ground
		pet.pet(22, 38, l)
		for y := range 38 {
			for xx := range 48 {
				if v := pet.img.NRGBAAt(xx, y); v.A == 255 {
					c.set(px-22+xx, py-38+y-hop, v)
				}
			}
		}
	}
	return c
}

// raceGif is the whole race. It plays once and stops at the end.
func raceGif(all []*runner) ([]byte, error) {
	index, pal := map[color.NRGBA]uint8{}, color.Palette{}
	out := &gif.GIF{LoopCount: -1}
	for f := range raceFrames + 1 {
		c := paintRace(all, f)
		img := image.NewPaletted(image.Rect(0, 0, c.w*c.size, c.h*c.size), nil)
		for y := range c.h {
			for x := range c.w {
				v := c.img.NRGBAAt(x, y)
				n, ok := index[v]
				if !ok {
					if len(pal) < 256 {
						n = uint8(len(pal))
						pal = append(pal, v)
					} else {
						n = uint8(pal.Index(v))
					}
					index[v] = n
				}
				for j := range c.size {
					row := img.Pix[(y*c.size+j)*img.Stride+x*c.size:]
					for i := range c.size {
						row[i] = n
					}
				}
			}
		}
		out.Image = append(out.Image, img)
		out.Delay = append(out.Delay, 10)
	}
	out.Delay[0] = 80
	out.Delay[raceFrames] = 500
	for _, img := range out.Image {
		img.Palette = pal
	}
	out.Config = image.Config{ColorModel: pal, Width: out.Image[0].Rect.Dx(), Height: out.Image[0].Rect.Dy()}
	var buf bytes.Buffer
	err := gif.EncodeAll(&buf, out)
	return buf.Bytes(), err
}

// The post

func raceKey(channelID int64) string { return "pets_race:" + discordgo.StrID(channelID) }

func joinCard(channelID int64, joined []string, ends time.Time) *card {
	names := make([]string, len(joined))
	for i, id := range joined {
		names[i] = "<@" + id + ">"
	}
	b := button("Join", "🏁", buttonPrefix+"race:"+discordgo.StrID(channelID))
	b.Disabled = len(joined) >= raceMax
	return &card{
		Embed: reply("🏁\u2002A race!", strings.Join([]string{
			"Whose pet is the fastest? Joining is free, and everybody gets some coins.",
			fmt.Sprintf("**Starts:** <t:%d:R>", ends.Unix()),
			fmt.Sprintf("**Runners (%d of %d):** %s", len(joined), raceMax, strings.Join(names, ", ")),
		}, commands.RowGap)),
		Buttons: []discordgo.TopLevelComponent{discordgo.ActionsRow{Components: []discordgo.InteractiveComponent{b}}},
	}
}

func raceState(channelID int64) (joined []string, ends time.Time, err error) {
	key := raceKey(channelID)
	if err = common.RedisPool.Do(radix.Cmd(&joined, "LRANGE", key, "0", "-1")); err != nil || len(joined) == 0 {
		return nil, ends, err
	}
	at, err := strconv.ParseInt(joined[0], 10, 64) // the first one is the time
	return joined[1:], time.Unix(at, 0), err
}

// openRace posts the race and lets it run later.
func openRace(guildID, channelID, userID int64, now time.Time) error {
	key, ends := raceKey(channelID), now.Add(raceWait)
	_, conf, err := game(guildID, userID, now, "race", racePause, func(*sql.Tx, *Pet, time.Time) error {
		joined, _, err := raceState(channelID)
		if err != nil {
			return err
		}
		if len(joined) > 0 {
			return refusal("There is a race here already. Press **Join**!")
		}
		if err := common.RedisPool.Do(radix.FlatCmd(nil, "RPUSH", key, ends.Unix(), userID)); err != nil {
			return err
		}
		return common.RedisPool.Do(radix.Cmd(nil, "EXPIRE", key, "300"))
	})
	if err != nil {
		return err
	}
	m, err := common.BotSession.ChannelMessageSendComplex(channelID, joinCard(channelID, []string{discordgo.StrID(userID)}, ends).message())
	if err != nil {
		unlock(key)
		unlock(fmt.Sprintf("pets_game:race:%d:%d", guildID, userID))
		return err
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logger.Errorf("pets: panic in a race: %v", r)
			}
		}()
		time.Sleep(time.Until(ends))
		if err := finishRace(guildID, channelID, m.ID, conf); err != nil {
			logger.WithError(err).WithField("guild", guildID).Error("pets: a race failed")
		}
	}()
	return nil
}

func joinRace(guildID, channelID, userID int64, now time.Time) (*card, error) {
	joined, ends, err := raceState(channelID)
	if err != nil {
		return nil, err
	}
	switch {
	case len(joined) == 0:
		return nil, refusal("This race is over. Start a new one with `mypet race`!")
	case len(joined) >= raceMax:
		return nil, refusal("All lanes are taken. Cheer loudly!")
	}
	for _, id := range joined {
		if id == discordgo.StrID(userID) {
			return nil, refusal("You're in already. Fingers crossed!")
		}
	}
	_, _, err = game(guildID, userID, now, "race", racePause, func(*sql.Tx, *Pet, time.Time) error {
		var n int
		// only if the race didn't start in the meantime
		if err := common.RedisPool.Do(radix.FlatCmd(&n, "RPUSHX", raceKey(channelID), userID)); err != nil {
			return err
		}
		if n == 0 {
			return refusal("They just started! Next time.")
		}
		if n > raceMax+1 { // two clicks at once for the last lane, the first entry is the time
			if err := common.RedisPool.Do(radix.FlatCmd(nil, "LREM", raceKey(channelID), -1, userID)); err != nil {
				return err
			}
			return refusal("All lanes are taken. Cheer loudly!")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if joined, ends, err = raceState(channelID); err != nil {
		return nil, err
	}
	return joinCard(channelID, joined, ends), nil
}

func finishRace(guildID, channelID, messageID int64, conf *Config) error {
	key := raceKey(channelID)
	var ids []string
	if err := common.RedisPool.Do(radix.Cmd(nil, "RENAME", key, key+":run")); err != nil { // nobody can join anymore
		return err
	}
	if err := common.RedisPool.Do(radix.Cmd(&ids, "LRANGE", key+":run", "1", strconv.Itoa(raceMax))); err != nil {
		return err
	}
	unlock(key + ":run")
	time.Sleep(2 * time.Second) // the last one who joined still changes the message

	now := time.Now()
	local := now.In(conf.location())
	r := rand.New(rand.NewSource(rand.Int63()))
	var all []*runner
	for _, id := range ids {
		owner, _ := strconv.ParseInt(id, 10, 64)
		p, err := withPet(guildID, owner, conf, now, nil)
		if err != nil {
			continue // released in the meantime
		}
		mine, err := getThings(common.PQ, guildID, owner)
		if err != nil {
			return err
		}
		l := p.look(p.mood(12), local, mine)
		l.Effect = ""
		all = append(all, &runner{name: p.Name, owner: owner, look: l})
	}
	for _, i := range r.Perm(len(strangers)) {
		if len(all) >= raceMin {
			break
		}
		all = append(all, stranger(r, strangers[i]))
	}
	order := run(r, all)
	picture, err := raceGif(all)
	if err != nil {
		return err
	}

	var rows, news []string
	for i, x := range order {
		line := fmt.Sprintf("%s\u2002**%s**", []string{"🥇", "🥈", "🥉", "4.", "5.", "6."}[i], x.name)
		if x.owner != 0 {
			line += fmt.Sprintf(" (%s)\u2002+%d %s", mention(x.owner), raceCoins[i], coinEmoji)
			if err := earn(common.PQ, guildID, x.owner, raceCoins[i]); err != nil {
				return err
			}
			stats := []string{"race"}
			if i == 0 {
				stats = append(stats, "win")
			}
			if n := did(guildID, x.owner, local, stats...); n != "" {
				news = append(news, mention(x.owner)+"\n"+n)
			}
		}
		rows = append(rows, line)
	}
	text := []string{"||" + strings.Join(rows, "\n") + "||"}
	if len(news) > 0 {
		text = append(text, "||"+strings.Join(news, "\n\n")+"||")
	}
	text = append(text, "-# Watch the race first, the result is hidden. The next one: `mypet race`")
	c := &card{
		Embed:   &discordgo.MessageEmbed{Title: "🏁\u2002And they're off!", Description: strings.Join(text, commands.RowGap), Image: &discordgo.MessageEmbedImage{URL: "attachment://race.gif"}},
		Picture: picture, Buttons: []discordgo.TopLevelComponent{}, file: "race.gif",
	}
	return c.edit(channelID, messageID)
}
