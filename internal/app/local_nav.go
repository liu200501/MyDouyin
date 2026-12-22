package app

import (
	"douyin/internal/dy"
	"path"
	"path/filepath"
	"strings"
)

func (a *app) openLocalFolderPath(dir string) {
	q := &page{title: filepath.Base(dir), grid: true, covers: portraitCovers,
		local: &localPageState{kind: localPageFolder, path: dir}}
	q.restart = func() dy.Pager[dy.Video] { return a.localFolderPager(dir, a.lv.filter) }
	q.next = q.restart()
	a.open(q)
}

func (a *app) openRemoteLocalFolder(libID, remotePath string) {
	title := "OpenList"
	if remotePath != "" && remotePath != "/" {
		title = path.Base(strings.TrimRight(remotePath, "/"))
	}
	q := &page{title: title, grid: true, covers: portraitCovers,
		local: &localPageState{kind: localPageRemote, libID: libID, remotePath: remotePath}}
	q.restart = func() dy.Pager[dy.Video] { return a.localRemotePager(libID, remotePath, a.lv.filter) }
	q.next = q.restart()
	a.open(q)
}

func (a *app) openLocalEntry(id string) {
	switch {
	case strings.HasPrefix(id, localFolderPrefix):
		a.openLocalFolderPath(strings.TrimPrefix(id, localFolderPrefix))
	case strings.HasPrefix(id, openListLibPrefix):
		libID := strings.TrimPrefix(id, openListLibPrefix)
		if lib, ok := a.localOpenListLibrary(libID); ok {
			a.openRemoteLocalFolder(lib.ID, "")
		}
	case strings.HasPrefix(id, openListDirPrefix):
		rest := strings.TrimPrefix(id, openListDirPrefix)
		if libID, remotePath, ok := strings.Cut(rest, ":"); ok {
			a.openRemoteLocalFolder(libID, remotePath)
		}
	}
}
