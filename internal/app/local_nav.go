package app

import (
	pathpkg "path"
	"path/filepath"
	"strings"

	"douyin/internal/dy"
	"github.com/egoist/mygo/ui"
)

func (a *app) openLocalFolderPath(dir string) {
	if strings.HasPrefix(filepath.Base(filepath.Clean(dir)), "@") {
		a.openLocalCreator(localCreatorKey("", dir))
		return
	}
	q := &page{title: filepath.Base(dir), grid: true, covers: portraitCovers,
		local: &localPageState{kind: localPageFolder, path: dir}}
	q.restart = func() dy.Pager[dy.Video] { return a.localFolderPager(dir, a.lv.filter) }
	q.next = q.restart()
	a.open(q)
}

func (a *app) openRemoteLocalFolder(libID, remotePath string) {
	if remotePath != "" && remotePath != "/" && strings.HasPrefix(pathpkg.Base(strings.TrimRight(remotePath, "/")), "@") {
		a.openLocalCreator(localCreatorKey(libID, remotePath))
		return
	}
	title := "OpenList"
	if remotePath != "" && remotePath != "/" {
		title = pathpkg.Base(strings.TrimRight(remotePath, "/"))
	}
	q := &page{title: title, grid: true, covers: portraitCovers,
		local: &localPageState{kind: localPageRemote, libID: libID, remotePath: remotePath}}
	q.restart = func() dy.Pager[dy.Video] { return a.localRemotePager(libID, remotePath, a.lv.filter) }
	q.next = q.restart()
	a.open(q)
}

func (a *app) openLocalCreator(creatorID string) {
	a.closeLocalWorksPanel()
	title := "博主"
	if c, ok := a.localCreatorByID(creatorID); ok {
		title = "@" + c.Name
	}
	q := &page{title: title, grid: true, covers: portraitCovers,
		local: &localPageState{kind: localPageCreator, creatorID: creatorID}}
	q.restart = func() dy.Pager[dy.Video] { return a.localCreatorPager(creatorID, "") }
	q.next = q.restart()
	a.open(q)
}

// openLocalInNewTab opens a local creator page in a new browser tab when in
// browser tab mode, marking it as a 本地 tab so the root directory stays visible.
func (a *app) openLocalInNewTab(m appMode, open func()) {
	if !a.browser.on {
		open()
		return
	}
	// Defer to the next frame: a click runs while the current view is still
	// building rows that index p.list, and switching tabs refreshes that list.
	a.post(func() {
		surf, uiState := a.localSurface, a.localUI
		t := a.openModeBrowserTab(m, false)
		t.localOrigin, t.localHome = true, false
		if surf != localSurfaceNone && uiState != nil {
			t.localSurface = surf
			t.localUI = newLocalUIState()
			t.localUI.recommender = uiState.recommender
			if surf == localSurfaceDy {
				t.short = newLocalDySession(a)
			} else {
				t.bili = newLocalBiliSession(a)
			}
			a.localSurface, a.localUI = surf, t.localUI
		}
		a.browserInstallTabPointers(t)
		a.browserRunInTab(t, open)
	})
}

// localRootTab marks the active browser tab as a 本地 tab.
func (a *app) localRootTab() {
	if !a.browser.on || !a.isLocalTabActive() {
		return
	}
	if t := a.browserActiveTab(); t != nil {
		t.localOrigin, t.localHome = true, true
	}
}

// localPageCopy makes an independent copy of 本地's home page, with its own
// slots, so playing a video in a new tab never changes the original 本地 tab.
func (a *app) localPageCopy() *page {
	src := a.lv.page
	q := &page{title: src.title, grid: src.grid, covers: src.covers,
		local: &localPageState{kind: localPageRoot}, restart: src.restart}
	q.list = make([]*slot, len(src.list))
	for i, s := range src.list {
		cp := *s
		q.list[i] = &cp
	}
	return q
}

// localPageCopyOf makes an independent copy of p (and its slots) for playing
// a video in a new browser tab.
func localPageCopyOf(src *page) *page {
	if src == nil {
		return nil
	}
	q := *src
	q.gridList = ui.ListState{}
	q.list = make([]*slot, len(src.list))
	for i, s := range src.list {
		cp := *s
		q.list[i] = &cp
	}
	if src.local != nil {
		ls := *src.local
		q.local = &ls
	}
	return &q
}

// localPlayVideo plays a local video from p: in browser tab mode it opens in a
// new tab, leaving the list page where it was.
func (a *app) localPlayVideo(p *page, i int) {
	if p == nil || i < 0 || i >= len(p.list) {
		return
	}
	if !a.browser.on {
		a.playLocalOrExternal(p, i)
		return
	}
	id := p.list[i].v.ID
	a.openLocalInNewTab(modeDyLocal, func() {
		q := localPageCopyOf(p)
		a.root(q)
		idx := 0
		for j, s := range q.list {
			if s.v.ID == id {
				idx = j
				break
			}
		}
		a.playLocalOrExternal(q, idx)
	})
}

// openLocalCreatorWorks opens the compact TA的作品 view an avatar press shows.
func (a *app) openLocalCreatorWorks(creatorID string) {
	a.closeLocalWorksPanel()
	q := &page{title: "TA的作品", grid: true, covers: portraitCovers,
		local: &localPageState{kind: localPageCreatorWorks, creatorID: creatorID}}
	q.restart = func() dy.Pager[dy.Video] { return a.localCreatorPager(creatorID, "") }
	q.next = q.restart()
	a.open(q)
}

func (a *app) openLocalCollection(creatorID, collection string) {
	title := collection
	if title == "" {
		title = "合集"
	}
	q := &page{title: title, grid: true, covers: portraitCovers,
		local: &localPageState{kind: localPageCollection, creatorID: creatorID, collection: collection}}
	q.restart = func() dy.Pager[dy.Video] { return a.localCreatorPager(creatorID, collection) }
	q.next = q.restart()
	a.open(q)
}

func (a *app) openLocalEntry(id string) {
	switch {
	case strings.HasPrefix(id, localFolderPrefix):
		a.openLocalFolderPath(strings.TrimPrefix(id, localFolderPrefix))
	case strings.HasPrefix(id, openListLibPrefix):
		libID := strings.TrimPrefix(id, openListLibPrefix)
		if cfg, ok := a.localOpenListByID(libID); ok {
			a.openRemoteLocalFolder(cfg.ID, "")
		}
	case strings.HasPrefix(id, openListDirPrefix):
		rest := strings.TrimPrefix(id, openListDirPrefix)
		if libID, remotePath, ok := strings.Cut(rest, ":"); ok {
			a.openRemoteLocalFolder(libID, remotePath)
		}
	}
}
