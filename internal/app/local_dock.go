package app

import (
	"github.com/egoist/mygo/ui"
)

// localDyDock is MyDyLocal's own 6-entry sidebar. It reads only the local
// tab's private pages (a.mine from t.short) and a.lv; online dock, account
// and recommendation state are never touched.
func (a *app) localDyDock(c *ui.Context, h float32) {
	items := []struct {
		key, label string
		icon       *ui.SVG
		active     bool
		onClick    func()
	}{
		{"local", "本地", iconFolder, a.localRootActive(), func() { a.root(a.lv.page) }},
		{"feed", "推荐", iconSpark, a.localTitleActive("推荐"), func() { a.root(a.localFeedPage()) }},
		{"follow", "关注", iconFollow, a.localTitleActive("关注"), func() { a.root(a.localFollowPage()) }},
		{"likes", "我的喜欢", iconHeart, a.localMineActive("喜欢"), func() { a.openLocalMine("喜欢") }},
		{"saves", "我的收藏", iconStar, a.localMineActive("收藏"), func() { a.openLocalMine("收藏") }},
		{"recommends", "我的推荐", iconSpark, a.localMineActive("推荐"), func() { a.openLocalMine("推荐") }},
	}
	dock, look := a.dockFrame(c, "local-dy-dock", h, len(items)+1, 1)
	dock.Children(func() {
		for i, it := range items {
			if dockRow(c, "local-dy-dock:"+it.key, it.icon, it.label, it.active, pal.strong, look, "") {
				it.onClick()
			}
			if i == 2 {
				ui.Box(c.Key("local-dy-dock-div")).Height(1).Margin(2, 10).Background(pal.hairline)
			}
		}
	})
}

func (a *app) localMineActive(name string) bool {
	p := a.mine[name]
	return p != nil && a.pages[0] == p
}

func (a *app) localRootActive() bool {
	return len(a.pages) > 0 && a.pages[0] == a.lv.page
}

func (a *app) localTitleActive(title string) bool {
	p := a.cur()
	if p == nil {
		return false
	}
	if title == "关注" {
		return p.local != nil && p.local.kind == localPageFollow
	}
	return p.title == title && p.local == nil && p.localMine == ""
}

// localBiliDock is MyBiLocal's own sidebar, mirroring mybili's 动态 / 历史记录 /
// 收藏夹 pages with local data only.
func (a *app) localBiliDock(c *ui.Context, winH float32) {
	u := a.localState()
	items := []struct {
		id, label string
		icon      *ui.SVG
		onClick   func()
	}{
		{"local", "本地", iconFolder, func() { a.localBiliGo("home", false) }},
		{"home", "首页", iconCompass, func() { a.localBiliGo("home", true) }},
		{"dynamic", "动态", iconFollow, func() { a.localBiliGo("dynamic", false) }},
		{"hist", "历史记录", iconHistory, func() { a.localBiliGo("history", false) }},
		{"saves", "收藏夹", iconStar, func() { a.localBiliGo("favorites", false) }},
		{"likes", "我的喜欢", iconHeart, func() { a.localBiliGo("likes", false) }},
	}
	dock, look := a.dockFrame(c, "local-bili-dock", winH, len(items)+1, 1)
	dock.Children(func() {
		for i, it := range items {
			if dockRow(c, "local-bili-dock:"+it.id, it.icon, it.label, u.biliTab == it.id, pal.accent, look, "") {
				it.onClick()
			}
			if i == 1 {
				ui.Box(c.Key("local-bili-dock-div")).Height(1).Margin(2, 10).Background(pal.hairline)
			}
		}
	})
}

// localBiliGo leaves any local creator/player page and opens a MyBiLocal tab
// page, clearing the player so switching from playback never leaves a black
// screen behind.
func (a *app) localBiliGo(tab string, resetHome bool) {
	u := a.localState()
	u.biliTab = tab
	if resetHome {
		u.biliHomeOrder = nil
		u.biliHomeRoot = ""
		delete(u.biliGridCount, "local-home")
		delete(u.biliGridLoading, "local-home")
		delete(u.biliLists, "local-home")
	}
	if b := a.ensureBili(); b != nil {
		b.stopPreview()
		a.biliStopPlayer()
		b.player = nil
		b.stack = nil
	}
	a.redraw()
}
