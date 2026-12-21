package dashlayout

import (
	_ "embed"
	"net/http"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/common"
	"github.com/botlabs-gg/yagpdb/v2/lib/discordgo"
	"github.com/botlabs-gg/yagpdb/v2/web"
	"goji.io"
	"goji.io/pat"
)

//go:embed assets/dashlayout.html
var pageHTML string

const pageURL = "dashlayout"

// sidebar groups in the order the dashboard shows them
var groups = []struct{ Cat, Name string }{
	{web.SidebarCategoryBelowHome, "Top"},
	{web.SidebarCategoryTopLevel, "Top"},
	{web.SidebarCategoryCore, "Core"},
	{web.SidebarCategoryCustomCommands, "Custom Commands"},
	{web.SidebarCategoryModeration, "Moderation"},
	{web.SidebarCategoryFeeds, "Notifications & Feeds"},
	{web.SidebarCategoryRoles, "Roles"},
	{web.SidebarCategoryTools, "Tools & Utilities"},
	{web.SidebarCategoryFun, "Fun"},
}

func (p *Plugin) InitWeb() {
	web.AddHTMLTemplate("dashlayout/assets/dashlayout.html", pageHTML)
	web.AddSidebarItem(web.SidebarCategoryCore, &web.SidebarItem{
		Name: "Dashboard Layout",
		URL:  pageURL,
		Icon: "fas fa-eye-slash",
	})

	// Runs on every dashboard page of a server, after the base template data is set up.
	web.CPMux.Use(layoutMW)

	mux := goji.SubMux()
	web.CPMux.Handle(pat.New("/"+pageURL+"/*"), mux)
	web.CPMux.Handle(pat.New("/"+pageURL), mux)
	// No bot permission check: this page only changes the dashboard, and access is already
	// limited to server admins by CPMux. (RequirePermMW checks the *bot's* permissions and
	// needs RequireBotMemberMW first, without it it always warns.)

	mux.Handle(pat.Get(""), web.RenderHandler(handleGet, "cp_dashlayout"))
	mux.Handle(pat.Get("/"), web.RenderHandler(handleGet, "cp_dashlayout"))
	mux.Handle(pat.Post(""), web.FormParserMW(web.RenderHandler(handlePost, "cp_dashlayout"), Config{}))
	mux.Handle(pat.Post("/"), web.FormParserMW(web.RenderHandler(handlePost, "cp_dashlayout"), Config{}))
}

func layoutMW(inner http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g, tmpl := web.GetBaseCPContextData(r.Context())
		if g != nil && tmpl != nil {
			if conf, err := GetConfig(g.ID); err == nil {
				apply(tmpl, conf)
			}
		}
		inner.ServeHTTP(w, r)
	})
}

// allItems is the full, unfiltered sidebar; it is kept so the settings page can list everything.
const keyAllItems = "DashLayoutAllItems"

func apply(tmpl web.TemplateData, conf *Config) {
	all, ok := tmpl[keyAllItems].(map[string][]*web.SidebarItem)
	if !ok {
		all, ok = tmpl["SidebarItems"].(map[string][]*web.SidebarItem)
		if !ok {
			return
		}
		tmpl[keyAllItems] = all
	}

	filtered := make(map[string][]*web.SidebarItem, len(all))
	for cat, items := range all {
		var out []*web.SidebarItem
		for _, it := range items {
			if it.URL == pageURL {
				out = append(out, it) // never hide this page, or there's no way back
				continue
			}
			if conf.hides(cat+"/"+it.URL) || (conf.HideQuickSetup && it.URL == "setup") {
				continue
			}
			if conf.HideNewBadges && it.IsNew() {
				cp := *it
				cp.New = false
				cp.NewUntil = time.Time{}
				it = &cp
			}
			out = append(out, it)
		}
		filtered[cat] = out
	}
	tmpl["SidebarItems"] = filtered
	tmpl["ClassicLook"] = conf.ClassicLook

	if conf.HideQuickSetup {
		tmpl["QuickSetupPending"] = false
	}
}

type pageRow struct {
	Key, Name, Icon string
	Hidden          bool
}

type pageGroup struct {
	Name  string
	Pages []pageRow
}

func pageGroups(tmpl web.TemplateData, conf *Config) []pageGroup {
	all, _ := tmpl[keyAllItems].(map[string][]*web.SidebarItem)
	var out []pageGroup
	for _, g := range groups {
		var rows []pageRow
		for _, it := range all[g.Cat] {
			if it.URL == pageURL || it.External {
				continue
			}
			key := g.Cat + "/" + it.URL
			rows = append(rows, pageRow{Key: key, Name: it.Name, Icon: it.Icon, Hidden: conf.hides(key)})
		}
		if len(rows) == 0 {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Name == g.Name {
			out[n-1].Pages = append(out[n-1].Pages, rows...)
		} else {
			out = append(out, pageGroup{Name: g.Name, Pages: rows})
		}
	}
	return out
}

func handleGet(w http.ResponseWriter, r *http.Request) any {
	g, tmpl := web.GetBaseCPContextData(r.Context())
	conf, err := GetConfig(g.ID)
	if web.CheckErr(tmpl, err, "Failed loading settings", web.CtxLogger(r.Context()).Error) {
		return tmpl
	}
	tmpl["LayoutConfig"] = conf
	tmpl["LayoutGroups"] = pageGroups(tmpl, conf)
	return tmpl
}

func handlePost(w http.ResponseWriter, r *http.Request) any {
	ctx := r.Context()
	g, tmpl := web.GetBaseCPContextData(ctx)
	tmpl["VisibleURL"] = "/manage/" + discordgo.StrID(g.ID) + "/" + pageURL + "/"

	conf := ctx.Value(common.ContextKeyParsedForm).(*Config)
	if ok := ctx.Value(common.ContextKeyFormOk).(bool); ok {
		if web.CheckErr(tmpl, conf.Save(g.ID), "Failed saving settings", web.CtxLogger(ctx).Error) {
			return tmpl
		}
		apply(tmpl, conf) // so the sidebar on this response already matches
		tmpl.AddAlerts(web.SucessAlert("Saved. Reload the page (F5) if you don't see the change yet."))
	}
	tmpl["LayoutConfig"] = conf
	tmpl["LayoutGroups"] = pageGroups(tmpl, conf)
	return tmpl
}
