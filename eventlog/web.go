package eventlog

import (
	_ "embed"
	"net/http"

	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/common/pubsub"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/web"
	"goji.io"
	"goji.io/pat"
)

//go:embed assets/eventlog.html
var pageHTML string

func (p *Plugin) InitWeb() {
	web.AddHTMLTemplate("eventlog/assets/eventlog.html", pageHTML)
	web.AddSidebarItem(web.SidebarCategoryModeration, &web.SidebarItem{
		Name: "Event Log",
		URL:  "eventlog",
		Icon: "fas fa-clipboard-list",
	})

	mux := goji.SubMux()
	web.CPMux.Handle(pat.New("/eventlog/*"), mux)
	web.CPMux.Handle(pat.New("/eventlog"), mux)
	mux.Use(web.RequireBotMemberMW)
	mux.Use(web.RequirePermMW(discordgo.PermissionManageGuild))

	mux.Handle(pat.Get(""), web.RenderHandler(handleGet, "cp_eventlog"))
	mux.Handle(pat.Get("/"), web.RenderHandler(handleGet, "cp_eventlog"))
	mux.Handle(pat.Post(""), web.FormParserMW(web.RenderHandler(handlePost, "cp_eventlog"), Config{}))
	mux.Handle(pat.Post("/"), web.FormParserMW(web.RenderHandler(handlePost, "cp_eventlog"), Config{}))
}

func handleGet(w http.ResponseWriter, r *http.Request) any {
	g, tmpl := web.GetBaseCPContextData(r.Context())
	conf, err := GetConfig(g.ID)
	if web.CheckErr(tmpl, err, "Failed loading settings", web.CtxLogger(r.Context()).Error) {
		return tmpl
	}
	tmpl["EventLogConfig"] = conf
	return tmpl
}

func handlePost(w http.ResponseWriter, r *http.Request) any {
	ctx := r.Context()
	g, tmpl := web.GetBaseCPContextData(ctx)
	tmpl["VisibleURL"] = "/manage/" + discordgo.StrID(g.ID) + "/eventlog/"

	conf := ctx.Value(common.ContextKeyParsedForm).(*Config)
	tmpl["EventLogConfig"] = conf
	if ok := ctx.Value(common.ContextKeyFormOk).(bool); !ok {
		return tmpl
	}
	if web.CheckErr(tmpl, conf.Save(g.ID), "Failed saving settings", web.CtxLogger(ctx).Error) {
		return tmpl
	}
	_ = pubsub.Publish(pubsubConfigUpdated, g.ID, nil)
	return tmpl.AddAlerts(web.SucessAlert("Saved event log settings"))
}
