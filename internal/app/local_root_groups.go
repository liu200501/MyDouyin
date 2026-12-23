package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"douyin/internal/dy"
	"github.com/egoist/mygo/ui"
)

// localRootGroup is one configured root directory (a local folder or an
// OpenList library's root path), with the creators and folder entries under it.
type localRootGroup struct {
	Key      string
	Title    string
	Sub      string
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

// localRootGroups groups 本地's home by configured root directory, in config
// order, so each root can be folded independently.
func (a *app) localRootGroups() []localRootGroup {
	l := &a.lv
	var groups []localRootGroup
	idx := map[string]int{}
	add := func(key, title, sub string) int {
		if i, ok := idx[key]; ok {
			return i
		}
		idx[key] = len(groups)
		groups = append(groups, localRootGroup{Key: key, Title: title, Sub: sub})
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
		add("local:"+f, filepath.Base(f), f)
	}
	for _, o := range l.openLists {
		title := o.displayName()
		if sub := strings.TrimSpace(o.RootPath); sub != "" {
			title += " · " + sub
		}
		add("ol:"+o.ID, title, o.BaseURL)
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

// localRootDirRow is the foldable directory entry for one root. It renders in
// the lower half of the side tab bar in browser mode, and above the rows in
// classic single-surface mode.
func (a *app) localRootDirRow(c *ui.Context, g localRootGroup) {
	l := &a.lv
	collapsed := l.collapsed[g.Key]
	head := ui.ButtonBase(c.Key("local-root-head:" + g.Key)).Row().Height(44).Gap(8).
		AlignItems(ui.Center).FocusRing(false).Label(tl("折叠或展开 " + g.Title))
	head.Children(func() {
		ui.Icon(c, onOff(collapsed, iconNext, iconChevronDown)).Size(14, 14).TextColor(pal.muted)
		ui.Text(c, tl("根目录 · " + g.Title)).FontSize(14.5).FontWeight(700).TextColor(pal.strong).SingleLine()
		ui.Text(c, fmt.Sprintf("%d", len(g.Creators)+len(g.Folders))).FontSize(12).TextColor(pal.faint)
		ui.Box(c).Grow(1)
		if g.Sub != "" {
			ui.Text(c, tl(g.Sub)).FontSize(11.5).TextColor(pal.faint).Shrink(1).MinWidth(0).SingleLine()
		}
	})
	if head.Clicked() {
		if l.collapsed == nil {
			l.collapsed = map[string]bool{}
		}
		l.collapsed[g.Key] = !collapsed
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

// localRootSideDir is the compact directory row in the side tab bar.
func (a *app) localRootSideDir(c *ui.Context, g localRootGroup) {
	l := &a.lv
	collapsed := l.collapsed[g.Key]
	row := ui.ButtonBase(c.Key("browser-root-dir:" + g.Key)).Row().Height(34).
		Padding(0, 8).Gap(6).Radius(8).AlignItems(ui.Center).FocusRing(false).
		Label(tl("折叠或展开 " + g.Title)).Tooltip(tl("根目录 · " + g.Title))
	if row.Hovered() {
		row.Background(pal.hover)
	}
	row.Children(func() {
		ui.Icon(c, onOff(collapsed, iconNext, iconChevronDown)).Size(12, 12).TextColor(pal.muted).Shrink(0)
		ui.Text(c, tl("根目录 · " + g.Title)).FontSize(12).FontWeight(600).
			TextColor(pal.strong).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		ui.Text(c, fmt.Sprintf("%d", len(g.Creators)+len(g.Folders))).FontSize(11).TextColor(pal.faint).Shrink(0)
	})
	if row.Clicked() {
		if l.collapsed == nil {
			l.collapsed = map[string]bool{}
		}
		l.collapsed[g.Key] = !collapsed
	}
}

func (a *app) browserLocalRootsVisible() bool {
	t := a.browserActiveTab()
	if t == nil || a.cur() == nil || a.cur().local == nil || a.cur().local.kind != localPageRoot {
		return false
	}
	return t.mode == modeDouyin || t.mode == modeBili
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
			for _, g := range a.localRootGroups() {
				a.localRootSideDir(c, g)
			}
		})
	})
}
	if collapsed {
		return
	}
	ui.Column(c.Key("local-root-body:" + g.Key)).Gap(10).Children(func() {
		for _, cr := range g.Creators {
			a.localFollowingCreatorRow(c, p, cr, groups[cr.ID])
		}
		for _, f := range g.Folders {
			a.localFollowingFolderRow(c, f)
		}
	})
}
