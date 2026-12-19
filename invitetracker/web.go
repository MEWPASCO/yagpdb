package invitetracker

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

//go:embed assets/invitetracker.html
var pageHTML string

func (p *Plugin) InitWeb() {
	web.AddHTMLTemplate("invitetracker/assets/invitetracker.html", pageHTML)
	web.AddSidebarItem(web.SidebarCategoryTools, &web.SidebarItem{
		Name: "Invite Tracker",
		URL:  "invitetracker",
		Icon: "fas fa-user-plus",
	})

	mux := goji.SubMux()
	web.CPMux.Handle(pat.New("/invitetracker/*"), mux)
	web.CPMux.Handle(pat.New("/invitetracker"), mux)
	mux.Use(web.RequireBotMemberMW)
	mux.Use(web.RequirePermMW(discordgo.PermissionManageGuild))

	mux.Handle(pat.Get(""), web.RenderHandler(handleGet, "cp_invitetracker"))
	mux.Handle(pat.Get("/"), web.RenderHandler(handleGet, "cp_invitetracker"))
	mux.Handle(pat.Post(""), web.FormParserMW(web.RenderHandler(handlePost, "cp_invitetracker"), Config{}))
	mux.Handle(pat.Post("/"), web.FormParserMW(web.RenderHandler(handlePost, "cp_invitetracker"), Config{}))
}

func handleGet(w http.ResponseWriter, r *http.Request) any {
	g, tmpl := web.GetBaseCPContextData(r.Context())
	conf, err := GetConfig(g.ID)
	if web.CheckErr(tmpl, err, "Failed loading settings", web.CtxLogger(r.Context()).Error) {
		return tmpl
	}
	tmpl["InviteConfig"] = conf
	return tmpl
}

func handlePost(w http.ResponseWriter, r *http.Request) any {
	ctx := r.Context()
	g, tmpl := web.GetBaseCPContextData(ctx)
	tmpl["VisibleURL"] = "/manage/" + discordgo.StrID(g.ID) + "/invitetracker/"

	conf := ctx.Value(common.ContextKeyParsedForm).(*Config)
	tmpl["InviteConfig"] = conf
	if ok := ctx.Value(common.ContextKeyFormOk).(bool); !ok {
		return tmpl
	}
	if web.CheckErr(tmpl, conf.Save(g.ID), "Failed saving settings", web.CtxLogger(ctx).Error) {
		return tmpl
	}
	_ = pubsub.Publish(pubsubConfigUpdated, g.ID, nil)
	return tmpl.AddAlerts(web.SucessAlert("Saved invite tracker settings"))
}
