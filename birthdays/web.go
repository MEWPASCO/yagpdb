package birthdays

import (
	_ "embed"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/common/pubsub"
	"github.com/botlabs-gg/yagpdb/v2/common/templates"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/web"
	"goji.io"
	"goji.io/pat"
)

//go:embed assets/birthdays.html
var pageHTML string

func (p *Plugin) InitWeb() {
	web.AddHTMLTemplate("birthdays/assets/birthdays.html", pageHTML)
	web.AddSidebarItem(web.SidebarCategoryFun, &web.SidebarItem{
		Name: "Birthdays",
		URL:  "birthdays",
		Icon: "fas fa-birthday-cake",
	})

	mux := goji.SubMux()
	web.CPMux.Handle(pat.New("/birthdays/*"), mux)
	web.CPMux.Handle(pat.New("/birthdays"), mux)
	mux.Use(web.RequireBotMemberMW)
	mux.Use(web.RequirePermMW(discordgo.PermissionManageRoles))

	get := web.RenderHandler(handleGet, "cp_birthdays")
	post := web.FormParserMW(web.RenderHandler(handlePost, "cp_birthdays"), Config{})
	mux.Handle(pat.Get(""), get)
	mux.Handle(pat.Get("/"), get)
	mux.Handle(pat.Post(""), post)
	mux.Handle(pat.Post("/"), post)
	mux.Handle(pat.Post("/test"), web.FormParserMW(web.RenderHandler(handleTest, "cp_birthdays"), Config{}))
}

func show(tmpl web.TemplateData, guildID int64, conf *Config) web.TemplateData {
	tmpl["VisibleURL"] = "/manage/" + discordgo.StrID(guildID) + "/birthdays/"
	tmpl["Birthdays"] = conf
	count := 0
	if err := common.PQ.QueryRow("SELECT count(*) FROM birthdays WHERE guild_id = $1 AND day != 0", guildID).Scan(&count); err == nil {
		tmpl["BirthdayCount"] = count
	}
	return tmpl
}

func handleGet(w http.ResponseWriter, r *http.Request) any {
	g, tmpl := web.GetBaseCPContextData(r.Context())
	conf, err := GetConfig(g.ID)
	show(tmpl, g.ID, conf)
	web.CheckErr(tmpl, err, "Failed loading settings", web.CtxLogger(r.Context()).Error)
	return tmpl
}

// check returns what is wrong with the settings, "" if nothing.
func (c *Config) check() string {
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return "I don't know that time zone. It has to look like Europe/Berlin."
	}
	if c.Banner != "" {
		if u, err := url.Parse(c.Banner); err != nil || u.Scheme != "https" || u.Host == "" {
			return "The picture has to be a link that starts with https://"
		}
	}
	return ""
}

func handlePost(w http.ResponseWriter, r *http.Request) any {
	ctx := r.Context()
	g, tmpl := web.GetBaseCPContextData(ctx)
	conf := ctx.Value(common.ContextKeyParsedForm).(*Config)
	show(tmpl, g.ID, conf)
	if ok := ctx.Value(common.ContextKeyFormOk).(bool); !ok {
		return tmpl
	}
	if problem := conf.check(); problem != "" {
		return tmpl.AddAlerts(web.ErrorAlert(problem))
	}
	if conf.Enabled && conf.Channel == 0 {
		return tmpl.AddAlerts(web.ErrorAlert("Pick a channel first"))
	}
	if web.CheckErr(tmpl, conf.Save(g.ID), "Failed saving settings", web.CtxLogger(ctx).Error) {
		return tmpl
	}
	return tmpl.AddAlerts(web.SucessAlert("Saved birthday settings"))
}

func handleTest(w http.ResponseWriter, r *http.Request) any {
	ctx := r.Context()
	g, tmpl := web.GetBaseCPContextData(ctx)
	conf := ctx.Value(common.ContextKeyParsedForm).(*Config)
	show(tmpl, g.ID, conf)
	user, loggedIn := ctx.Value(common.ContextKeyUser).(*discordgo.User)
	if ok := ctx.Value(common.ContextKeyFormOk).(bool); !ok || !loggedIn {
		return tmpl
	}
	if problem := conf.check(); problem != "" {
		return tmpl.AddAlerts(web.ErrorAlert(problem))
	}
	if conf.Channel == 0 {
		return tmpl.AddAlerts(web.ErrorAlert("Pick a channel first"))
	}
	if msg, _ := templates.TestChannelError(g, conf.Channel); msg != "" {
		return tmpl.AddAlerts(web.ErrorAlert(msg))
	}
	if ok, err := templates.ClaimTestSlot(g.ID, "birthdays"); err != nil || !ok {
		return tmpl.AddAlerts(web.ErrorAlert(fmt.Sprintf("You can send a test every %d seconds, try again in a moment", templates.TestCooldownSeconds)))
	}
	err := pubsub.Publish(testEvent, g.ID, &testData{Config: conf, UserID: user.ID})
	if web.CheckErr(tmpl, err, "Failed sending the test, try again", web.CtxLogger(ctx).Error) {
		return tmpl
	}
	return tmpl.AddAlerts(web.SucessAlert(templates.TestSentMessage(g, conf.Channel)))
}
