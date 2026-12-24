package pets

import (
	_ "embed"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/common/templates"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/web"
	"goji.io"
	"goji.io/pat"
)

//go:embed assets/pets.html
var pageHTML string

func (p *Plugin) InitWeb() {
	web.AddHTMLTemplate("pets/assets/pets.html", pageHTML)
	web.AddSidebarItem(web.SidebarCategoryFun, &web.SidebarItem{
		Name: "Pets",
		URL:  "pets",
		Icon: "fas fa-paw",
	})

	mux := goji.SubMux()
	web.CPMux.Handle(pat.New("/pets/*"), mux)
	web.CPMux.Handle(pat.New("/pets"), mux)
	mux.Use(web.RequireBotMemberMW)

	get := web.RenderHandler(handleGet, "cp_pets")
	post := web.FormParserMW(web.RenderHandler(handlePost, "cp_pets"), Config{})
	mux.Handle(pat.Get("/preview.png"), http.HandlerFunc(handlePreview))
	mux.Handle(pat.Get(""), get)
	mux.Handle(pat.Get("/"), get)
	mux.Handle(pat.Post(""), post)
	mux.Handle(pat.Post("/"), post)
}

func fill(tmpl web.TemplateData, guildID int64, conf *Config) web.TemplateData {
	tmpl["VisibleURL"] = "/manage/" + discordgo.StrID(guildID) + "/pets/"
	tmpl["Pets"] = conf
	tmpl["PetKinds"], tmpl["PetColors"], tmpl["PetItems"], tmpl["PetStages"], tmpl["PetPlaces"] = kinds, furColors, items, stageNames, places
	count := 0
	if err := common.PQ.QueryRow("SELECT count(*) FROM pets WHERE guild_id = $1 AND owner_id != 0", guildID).Scan(&count); err == nil {
		tmpl["PetCount"] = count
	}
	return tmpl
}

func handleGet(w http.ResponseWriter, r *http.Request) any {
	g, tmpl := web.GetBaseCPContextData(r.Context())
	conf, err := GetConfig(g.ID)
	fill(tmpl, g.ID, conf)
	web.CheckErr(tmpl, err, "Failed loading settings", web.CtxLogger(r.Context()).Error)
	return tmpl
}

// check tidies the settings and returns what is wrong with them, "" if nothing.
func (c *Config) check() string {
	name, ok := cleanName(c.Name)
	if !ok {
		return "The name can have up to 24 letters, numbers and spaces"
	}
	c.Name = name
	if kindByKey(c.Kind) == nil || colorByKey(c.Color) == nil || (c.Item != "" && itemByKey(c.Item) == nil) || placeByKey(c.Place) == nil {
		return "Pick an animal, a color, a place and something to wear from the lists"
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return "I don't know that time zone. It has to look like Europe/Berlin."
	}
	links := strings.Fields(c.Pictures)
	if len(links) > len(stageNames) {
		return "There are only 6 stages, so up to 6 pictures"
	}
	for _, l := range links {
		if u, err := url.Parse(l); err != nil || u.Scheme != "https" || u.Host == "" {
			return "Every picture has to be a link that starts with https://"
		}
	}
	c.Pictures = strings.Join(links, "\n")
	return ""
}

func handlePost(w http.ResponseWriter, r *http.Request) any {
	ctx := r.Context()
	g, tmpl := web.GetBaseCPContextData(ctx)
	conf := ctx.Value(common.ContextKeyParsedForm).(*Config)
	fill(tmpl, g.ID, conf)
	if ok := ctx.Value(common.ContextKeyFormOk).(bool); !ok {
		return tmpl
	}
	if problem := conf.check(); problem != "" {
		return tmpl.AddAlerts(web.ErrorAlert(problem))
	}
	if conf.Channel != 0 {
		if msg, _ := templates.TestChannelError(g, conf.Channel); msg != "" {
			return tmpl.AddAlerts(web.ErrorAlert(msg))
		}
	}
	if web.CheckErr(tmpl, conf.Save(g.ID), "Failed saving settings", web.CtxLogger(ctx).Error) {
		return tmpl
	}
	return tmpl.AddAlerts(web.SucessAlert("Saved pet settings"))
}

// handlePreview paints the pet for the settings page.
func handlePreview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	stage, err := strconv.Atoi(q.Get("stage"))
	l := look{Kind: q.Get("kind"), Color: q.Get("color"), Item: q.Get("item"), Place: q.Get("place"), Season: seasonAt(time.Now()), Stage: Stage(stage), Mood: Happy, Hour: 13, Food: 80, Hatching: 0.5}
	if err != nil || l.Stage < Egg || l.Stage > Legend || kindByKey(l.Kind) == nil || colorByKey(l.Color) == nil {
		http.Error(w, "unknown pet", http.StatusBadRequest)
		return
	}
	if it := itemByKey(l.Item); it == nil || it.Stage > l.Stage {
		l.Item = ""
	}
	data, err := paint(l).png()
	if err != nil {
		http.Error(w, "failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Write(data)
}
