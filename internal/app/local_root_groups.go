package app

import (
	"fmt"
	pathpkg "path"
	"path/filepath"
	"strings"

	"douyin/internal/dy"
	"github.com/egoist/mygo/ui"
)

// localRootGroup is one configured root directory (a local folder or an
// OpenList library's root path), with the creators and folder entries under it.
type localRootGroup struct {
	Key      string
	Short    string // last folder name only, shown in the directory and header
	Sub      string // full path, for tooltips
	Creators []localCreator
	Folders  []dy.Video
}

func isInsideLocalRoot(root, p string) bool {
	if root == "" || p == "" {
		return false
	}
	root, p = filepath.Clean(root), filepath.Clean(p)
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}

func localRootShort(remote bool, p string) string {
	p = strings.TrimRight(strings.TrimSpace(p), "/\\")
	if p == "" {
		return ""
	}
	if remote {
		return pathpkg.Base(strings.TrimRight(p, "/"))
	}
	return filepath.Base(p)
}

// localRootGroups groups 本地's home by configured root directory, in config
// order. Only one group is shown at a time, selected by a.lv.activeRoot.
func (a *app) localRootGroups() []localRootGroup {
	l := &a.lv
	var groups []localRootGroup
	idx := map[string]int{}
	add := func(key, short, sub string) int {
		if i, ok := idx[key]; ok {
			return i
		}
		idx[key] = len(groups)
		groups = append(groups, localRootGroup{Key: key, Short: short, Sub: sub})
		return len(groups) - 1
	}
	localRootOf := func(p string) string {
		best := ""
		for _, f := range l.store.Folders {
			if isInsideLocalRoot(f, p) && len(f) > len(best) {
				best = f
			}
		}
		return best
	}
	rootKey := func(libID, p string) string {
		if libID != "" {
			return "ol:" + libID
		}
		if f := localRootOf(p); f != "" {
			return "local:" + f
		}
		return ""
	}
	for _, f := range l.store.Folders {
		add("local:"+f, localRootShort(false, f), f)
	}
	for _, o := range l.openLists {
		short := localRootShort(true, o.RootPath)
		if short == "" {
			short = o.displayName()
		}
		add("ol:"+o.ID, short, o.RootPath)
	}
	for _, cr := range a.localDisplayCreators() {
		if i, ok := idx[rootKey(cr.LibID, cr.Path)]; ok {
			groups[i].Creators = append(groups[i].Creators, cr)
		}
	}
	for _, f := range l.following.folders {
		key := ""
		switch {
		case isLocalFolderID(f.ID):
			key = rootKey("", strings.TrimPrefix(f.ID, localFolderPrefix))
		case isOpenListLibID(f.ID):
			key = "ol:" + strings.TrimPrefix(f.ID, openListLibPrefix)
		case isOpenListDirID(f.ID):
			libID, _, _ := strings.Cut(strings.TrimPrefix(f.ID, openListDirPrefix), ":")
			key = "ol:" + libID
		}
		if i, ok := idx[key]; ok {
			groups[i].Folders = append(groups[i].Folders, f)
		}
	}
	return groups
}

// selectedRootGroup returns the single active root group, defaulting to the
// first configured one.
func (a *app) selectedRootGroup(groups []localRootGroup) (localRootGroup, bool) {
	if len(groups) == 0 {
		return localRootGroup{}, false
	}
	for _, g := range groups {
		if a.lv.activeRoot == g.Key {
			return g, true
		}
	}
	return groups[0], true
}

func (a *app) selectRootGroup(key string) {
	if a.lv.activeRoot != key {
		a.lv.activeRoot = key
	}
}

// localRootDirRow is the single-select directory entry for one root. It shows
// only the last folder name, highlighted for the active group.
func (a *app) localRootDirRow(c *ui.Context, g localRootGroup, active bool) {
	head := ui.ButtonBase(c.Key("local-root-head:" + g.Key)).Row().Height(44).Gap(8).
		Padding(0, 10).AlignItems(ui.Center).FocusRing(false).
		Label(tl("选择根目录：" + g.Short)).Tooltip(tl(g.Sub))
	if active {
		head.Background(pal.accent.Alpha(0.16))
	} else if head.Hovered() {
		head.Background(pal.hover)
	}
	head.Children(func() {
		ui.Text(c, tl(g.Short)).FontSize(14.5).FontWeight(700).
			TextColor(onOff(active, pal.accent, pal.strong)).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		ui.Text(c, fmt.Sprintf("%d", len(g.Creators)+len(g.Folders))).FontSize(12).TextColor(pal.faint)
	})
	if head.Clicked() {
		a.showLocalRootInCurrentTab(g.Key)
	}
}

func (a *app) localRootGroupBody(c *ui.Context, p *page, g localRootGroup, groups map[string][]int) {
	ui.Column(c.Key("local-root-body:" + g.Key)).Gap(10).Children(func() {
		for _, cr := range g.Creators {
			a.localFollowingCreatorRow(c, p, cr, groups[cr.ID])
		}
		for _, f := range g.Folders {
			a.localFollowingFolderRow(c, f)
		}
	})
}

// localRootSideDir is the compact single-select row in the side tab bar.
func (a *app) localRootSideDir(c *ui.Context, g localRootGroup, active bool) {
	row := ui.ButtonBase(c.Key("browser-root-dir:" + g.Key)).Row().Height(34).
		Padding(0, 8).Gap(6).Radius(8).AlignItems(ui.Center).FocusRing(false).
		Label(tl("选择根目录：" + g.Short)).Tooltip(tl(g.Sub))
	switch {
	case active:
		row.Background(pal.accent.Alpha(0.18))
	case row.Hovered():
		row.Background(pal.hover)
	}
	row.Children(func() {
		ui.Text(c, tl(g.Short)).FontSize(12.5).FontWeight(onOff(active, 700, 500)).
			TextColor(onOff(active, pal.accent, pal.strong)).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		ui.Text(c, fmt.Sprintf("%d", len(g.Creators)+len(g.Folders))).FontSize(11).TextColor(pal.faint).Shrink(0)
	})
	if row.Clicked() {
		a.showLocalRootInCurrentTab(g.Key)
	}
}

// showLocalRootInCurrentTab selects a root group and, if the tab is showing a
// local creator/UP page, returns that same tab to its platform's local home.
func (a *app) showLocalRootInCurrentTab(key string) {
	a.selectRootGroup(key)
	if a.mode == modeBiLocal {
		if a.browser.on {
			for _, t := range a.browser.tabs {
				if t != nil && t.localHome && t.localSurface == localSurfaceBili {
					if t.id != a.browser.activeID {
						a.activateBrowserTab(t.id)
					} else {
						a.localBiliGo("home", false)
					}
					return
				}
			}
		}
		a.localBiliGo("home", false)
		return
	}
	if !a.browser.on {
		if a.isLocalTabActive() && a.cur() != a.lv.page && a.lv.page != nil {
			a.root(a.lv.page)
		} else {
			a.redraw()
		}
		return
	}
	// Reuse the existing 本地 home tab instead of rebuilding it in the new tab.
	for _, t := range a.browser.tabs {
		if t != nil && t.localHome && t.localSurface == a.localSurface {
			if t.id == a.browser.activeID {
				if a.cur() != a.lv.page && a.lv.page != nil {
					a.root(a.lv.page)
				} else {
					a.redraw()
				}
			} else {
				a.activateBrowserTab(t.id)
			}
			return
		}
	}
	a.localRootTab()
	if a.isLocalTabActive() && a.cur() != a.lv.page && a.lv.page != nil {
		a.root(a.lv.page)
	} else {
		a.redraw()
	}
}

func (a *app) browserLocalRootsVisible() bool {
	if !a.browser.on || a.browserLayout() != browserTabsSide {
		return false
	}
	t := a.browserActiveTab()
	return t != nil && t.localOrigin
}

// browserLocalRootDirs renders the root directory in the lower half of the
// side tab bar, separated from the tabs above it.
func (a *app) browserLocalRootDirs(c *ui.Context) {
	if !a.browserLocalRootsVisible() {
		return
	}
	ui.Box(c.Key("browser-side-roots-div")).Height(1).Background(pal.hairline).Margin(6, 6, 2, 6)
	ui.Scroll(c.Key("browser-side-roots")).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Gap(3).Children(func() {
			if a.mode == modeDyLocal {
				for _, jump := range []struct {
					key, label string
					icon       *ui.SVG
				}{
					{"喜欢", "喜欢", iconHeart},
					{"收藏", "收藏", iconStar},
					{"推荐", "推荐", iconSpark},
				} {
					jump := jump
					active := a.mineTab == jump.key && a.mine[jump.key] != nil && a.pages[0] == a.mine[jump.key]
					row := ui.ButtonBase(c.Key("browser-local-mine:" + jump.key)).Row().Height(34).
						Padding(0, 8).Gap(6).Radius(8).AlignItems(ui.Center).FocusRing(false).
						Label(tl(jump.label)).Tooltip(tl(jump.label))
					row.Background(onOff(active, pal.accent.Alpha(0.18), onOff(row.Hovered(), pal.hover, ui.Transparent)))
					row.Children(func() {
						ui.Icon(c, jump.icon).Size(14, 14).TextColor(onOff(active, pal.accent, pal.muted)).Shrink(0)
						ui.Text(c, tl(jump.label)).FontSize(12.5).FontWeight(onOff(active, 700, 500)).
							TextColor(onOff(active, pal.accent, pal.strong)).SingleLine().Grow(1).Shrink(1).MinWidth(0)
					})
					if row.Clicked() {
						a.openLocalMine(jump.key)
					}
				}
				ui.Box(c.Key("browser-local-mine-div")).Height(1).Background(pal.hairline).Margin(2, 4, 2, 4)
			}
			groups := a.localRootGroups()
			sel, _ := a.selectedRootGroup(groups)
			for _, g := range groups {
				a.localRootSideDir(c, g, sel.Key == g.Key)
			}
		})
	})
}
