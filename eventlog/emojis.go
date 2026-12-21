package eventlog

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
)

// The small grey icons in front of each row are the bot's own application emojis
// (Discord Developer Portal -> the app -> Emojis). Bots can use those in every server
// without Nitro or a server emoji slot. They are uploaded once on startup; the test bot
// and the live bot are different apps, so each uploads its own copy.

//go:embed assets/lineicons/*.png
var lineIconFS embed.FS

// bump when the line icons are redrawn, so the new ones get uploaded under new names
const emojiPrefix = "el1_"

var (
	emojiMu  sync.RWMutex
	emojiMap = map[string]string{} // icon name -> "<:el1_user:123>"
)

// lineIconFor picks the row icon for a label.
func lineIconFor(label string) string {
	switch strings.ToLower(label) {
	case "member", "author", "for", "invited by":
		return "user"
	case "members", "members removed":
		return "users"
	case "channel":
		return "hashtag"
	case "sent", "joined", "timed out until", "timeout", "expires after", "duration", "slowmode":
		return "clock"
	case "account created":
		return "calendar"
	case "content", "before", "after", "topic", "appeal":
		return "comment"
	case "messages":
		return "comments"
	case "attachments":
		return "clip"
	case "saved copy", "icon", "banner", "avatar":
		return "image"
	case "from":
		return "signin"
	case "to":
		return "arrow"
	case "invite", "code", "max uses":
		return "envelope"
	case "roles", "roles added", "roles removed", "role", "colour", "shown separately", "mentionable":
		return "tag"
	case "reason", "ban reason", "status":
		return "info"
	case "permissions", "permission overwrites":
		return "shield"
	case "allowed":
		return "check"
	case "denied":
		return "times"
	case "category":
		return "folder"
	case "type":
		return "layers"
	case "bitrate", "user limit":
		return "volume"
	case "name", "nickname":
		return "pen"
	case "by", "moderator", "reported by", "banned by":
		return "user"
	}
	return "dot"
}

func lineEmoji(label string) string {
	emojiMu.RLock()
	defer emojiMu.RUnlock()
	return emojiMap[lineIconFor(label)]
}

type appEmoji struct {
	ID   int64  `json:"id,string"`
	Name string `json:"name"`
}

// syncEmojis uploads any missing line icons and fills emojiMap. Rows simply have no icon
// until this has run (or if it fails).
func syncEmojis() {
	for common.BotApplication == nil {
		time.Sleep(5 * time.Second)
	}
	base := discordgo.EndpointAPI + "applications/" + discordgo.StrID(common.BotApplication.ID) + "/emojis"

	var list struct {
		Items []appEmoji `json:"items"`
	}
	body, err := common.BotSession.Request("GET", base, nil, nil)
	if err == nil {
		err = json.Unmarshal(body, &list)
	}
	if err != nil {
		logger.WithError(err).Warn("eventlog: could not list the bot's emojis, rows get no icons")
		return
	}
	have := map[string]appEmoji{}
	for _, e := range list.Items {
		have[e.Name] = e
	}

	files, _ := lineIconFS.ReadDir("assets/lineicons")
	found := map[string]string{}
	for _, f := range files {
		icon := strings.TrimSuffix(f.Name(), path.Ext(f.Name()))
		name := emojiPrefix + icon
		e, ok := have[name]
		if !ok {
			data, err := lineIconFS.ReadFile("assets/lineicons/" + f.Name())
			if err != nil {
				continue
			}
			payload := map[string]string{"name": name, "image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)}
			resp, err := common.BotSession.Request("POST", base, payload, nil)
			if err == nil {
				err = json.Unmarshal(resp, &e)
			}
			if err != nil {
				logger.WithError(err).WithField("emoji", name).Warn("eventlog: failed uploading emoji")
				continue
			}
			logger.WithField("emoji", name).Info("eventlog: uploaded emoji")
		}
		found[icon] = fmt.Sprintf("<:%s:%d>", name, e.ID)
	}

	emojiMu.Lock()
	emojiMap = found
	emojiMu.Unlock()
}
