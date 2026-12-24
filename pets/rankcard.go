package pets

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"net/http"
	"net/url"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/common/templates"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

// The rank card of the custom command, with the pet of the member sitting on the XP bar:
// {{ if not (petRankCard $url $user.ID) }}{{ sendMessage nil $url }}{{ end }}

const rankCardHost = "rankcard-iota.vercel.app" // nothing else is loaded, so it can't be used to look into the network

func init() {
	templates.RegisterSetupFunc(func(ctx *templates.Context) {
		ctx.ContextFuncs["petRankCard"] = func(link string, user any) (bool, error) {
			if ctx.IncreaseCheckCallCounter("pet_rank_card", 1) {
				return false, templates.ErrTooManyCalls
			}
			if ctx.CurrentFrame == nil || ctx.CurrentFrame.CS == nil {
				return false, nil
			}
			data, err := rankCard(ctx.GS.ID, templates.TargetUserID(user), link, time.Now())
			if err != nil || data == nil {
				if err != nil {
					logger.WithError(err).WithField("guild", ctx.GS.ID).Warn("pets: rank card without a pet")
				}
				return false, nil // the card alone is fine too
			}
			_, err = common.BotSession.ChannelMessageSendComplex(ctx.CurrentFrame.CS.ID, &discordgo.MessageSend{
				Files: []*discordgo.File{{Name: "rank.png", ContentType: "image/png", Reader: bytes.NewReader(data)}},
			})
			return err == nil, nil
		}
	})
}

var rankClient = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func checkRankLink(link string) error {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host != rankCardHost {
		return errors.New("not a link to the rank card")
	}
	return nil
}

// rankCard is nil if the member has no pet.
func rankCard(guildID, userID int64, link string, now time.Time) ([]byte, error) {
	if err := checkRankLink(link); err != nil {
		return nil, err
	}
	conf, err := GetConfig(guildID)
	if err != nil || !conf.Personal || userID == 0 {
		return nil, err
	}
	p, err := withPet(guildID, userID, conf, now, nil)
	if errors.Is(err, errNoPet) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	mine, err := getThings(common.PQ, guildID, userID)
	if err != nil {
		return nil, err
	}

	resp, err := rankClient.Get(link)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rank card: status %d", resp.StatusCode)
	}
	picture, err := png.Decode(http.MaxBytesReader(nil, resp.Body, 5<<20))
	if err != nil {
		return nil, err
	}
	local := now.In(conf.location())
	mood := p.mood(local.Hour())
	return onCard(picture, p.look(mood, local, mine))
}

func onCard(card image.Image, l look) ([]byte, error) {
	const size, x, bar = 5, 545, 205 // the pet sits on the XP bar, between the name and the numbers
	out := image.NewNRGBA(card.Bounds())
	draw.Draw(out, out.Bounds(), card, card.Bounds().Min, draw.Src)
	pet := newCanvas(32, 26, size)
	pet.pet(13, 26, l)
	for py := range pet.h {
		for px := range pet.w {
			if v := pet.img.NRGBAAt(px, py); v.A > 0 {
				at := image.Pt(x+px*size, bar-(pet.h-py)*size)
				draw.Draw(out, image.Rectangle{at, at.Add(image.Pt(size, size))}, image.NewUniform(v), image.Point{}, draw.Src)
			}
		}
	}
	var buf bytes.Buffer
	err := png.Encode(&buf, out)
	return buf.Bytes(), err
}
