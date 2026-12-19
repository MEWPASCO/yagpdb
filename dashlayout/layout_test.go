package dashlayout

import (
	"os"
	"testing"
	"time"

	"github.com/botlabs-gg/yagpdb/v2/web"
)

func TestApply(t *testing.T) {
	qs := &web.SidebarItem{Name: "Quick Setup", URL: "setup", New: true}
	cah := &web.SidebarItem{Name: "CAH", URL: "cah", NewUntil: time.Now().Add(time.Hour)}
	rss := &web.SidebarItem{Name: "RSS", URL: "rss"}
	self := &web.SidebarItem{Name: "Dashboard Layout", URL: pageURL}
	all := map[string][]*web.SidebarItem{
		web.SidebarCategoryBelowHome: {qs},
		web.SidebarCategoryFun:       {cah},
		web.SidebarCategoryFeeds:     {rss},
		web.SidebarCategoryCore:      {self},
	}
	tmpl := web.TemplateData{"SidebarItems": all, "QuickSetupPending": true}
	conf := &Config{HideNewBadges: true, HideQuickSetup: true, HiddenPages: []string{"Feeds/rss", "Core/" + pageURL}}
	apply(tmpl, conf)

	got := tmpl["SidebarItems"].(map[string][]*web.SidebarItem)
	if len(got[web.SidebarCategoryBelowHome]) != 0 {
		t.Error("quick setup not hidden")
	}
	if len(got[web.SidebarCategoryFeeds]) != 0 {
		t.Error("rss not hidden")
	}
	if len(got[web.SidebarCategoryCore]) != 1 {
		t.Error("layout page must never be hidden")
	}
	if f := got[web.SidebarCategoryFun]; len(f) != 1 || f[0].IsNew() {
		t.Error("new badge not removed")
	}
	if !cah.IsNew() || !qs.IsNew() {
		t.Error("global sidebar items were changed")
	}
	if tmpl["QuickSetupPending"] != false {
		t.Error("quick setup banner not hidden")
	}

	// a second pass (the settings page after saving) starts from the full list again
	apply(tmpl, &Config{})
	if len(tmpl["SidebarItems"].(map[string][]*web.SidebarItem)[web.SidebarCategoryFeeds]) != 1 {
		t.Error("unhiding didn't bring rss back")
	}
	if len(pageGroups(tmpl, &Config{})) != 3 { // Top, Notifications & Feeds, Fun (layout page itself excluded)
		t.Errorf("unexpected groups: %+v", pageGroups(tmpl, &Config{}))
	}
}

func TestTemplatesParse(t *testing.T) {
	if _, err := web.Templates.New("dashlayout_test").Parse(pageHTML); err != nil {
		t.Fatal(err)
	}
	nav, err := os.ReadFile("../frontend/templates/cp_nav.html")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := web.Templates.New("nav_test").Parse(string(nav)); err != nil {
		t.Fatal(err)
	}
}
