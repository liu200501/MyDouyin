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

func (a *app) localRootGroupView(c *ui.Context, p *page, g localRootGroup, groups map[string][]int) {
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
