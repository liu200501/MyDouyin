package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"douyin/internal/dy"
)

func canRenameLocalVideo(v dy.Video) bool {
	return isLocalVideo(v) && !isOpenListLocal(v)
}

func (f *localFileServer) renamePath(oldPath, newPath string) {
	f.mu.Lock()
	for token, p := range f.paths {
		if p == oldPath {
			f.paths[token] = newPath
		}
	}
	f.mu.Unlock()
}

// renameLocalVideo renames a local video file on disk and migrates its
// persisted stats, following index and loaded page slots to the new path.
func (a *app) renameLocalVideo(v dy.Video, newName string) (dy.Video, error) {
	if !canRenameLocalVideo(v) {
		return v, fmt.Errorf("只能重命名本地文件")
	}
	oldPath := localVideoPath(v)
	newName = strings.TrimSpace(newName)
	if newName == "" || newName == "." || newName == ".." || strings.ContainsAny(newName, `/\`) {
		return v, fmt.Errorf("文件名不合法")
	}
	oldBase := filepath.Base(oldPath)
	if newName == oldBase {
		return v, nil
	}
	newPath := filepath.Join(filepath.Dir(oldPath), newName)
	if _, err := os.Stat(newPath); err == nil {
		return v, fmt.Errorf("同名文件已存在")
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return v, err
	}
	a.lv.files.renamePath(oldPath, newPath)
	if st, ok := a.lv.store.Videos[oldPath]; ok {
		delete(a.lv.store.Videos, oldPath)
		a.lv.store.Videos[newPath] = st
	}
	if st, ok := a.lvBili.Videos[oldPath]; ok {
		delete(a.lvBili.Videos, oldPath)
		a.lvBili.Videos[newPath] = st
	}
	oldID := v.ID
	newV := v
	newV.ID = localIDPrefix + newPath
	newV.Desc = strings.TrimSuffix(newName, filepath.Ext(newName))
	newV.PlayURL = a.lv.files.playURL(newPath)
	changedFollowing := false
	if w, ok := a.lv.following.workIndex[oldID]; ok {
		delete(a.lv.following.workIndex, oldID)
		w.Video = newV
		a.lv.following.workIndex[newV.ID] = w
		for i := range a.lv.following.works {
			if a.lv.following.works[i].Video.ID == oldID {
				a.lv.following.works[i] = w
				break
			}
		}
		oldThumb, newThumb := localThumbURL(oldPath), localThumbURL(newPath)
		for i := range a.lv.following.creators {
			for j := range a.lv.following.creators[i].Collections {
				if a.lv.following.creators[i].Collections[j].Cover == oldThumb {
					a.lv.following.creators[i].Collections[j].Cover = newThumb
				}
			}
		}
		changedFollowing = true
	}
	a.lv.save()
	a.saveLocalBiliStore()
	if changedFollowing {
		a.saveLocalFollowing(a.lv.following)
	}
	a.replaceLocalVideoSlots(oldID, newV)
	return newV, nil
}

func (a *app) replaceLocalVideoSlots(oldID string, newV dy.Video) {
	seen := map[*page]bool{}
	visit := func(p *page) {
		if p == nil || seen[p] {
			return
		}
		seen[p] = true
		for _, s := range p.list {
			if s != nil && s.v.ID == oldID {
				s.v = newV
			}
		}
	}
	for _, p := range a.pages {
		visit(p)
	}
	for _, ps := range a.stacks {
		for _, p := range ps {
			visit(p)
		}
	}
	visit(a.lv.page)
	for _, t := range a.browser.tabs {
		if t == nil {
			continue
		}
		if t.short != nil {
			for _, p := range t.short.pages {
				visit(p)
			}
			for _, ps := range t.short.stacks {
				for _, p := range ps {
					visit(p)
				}
			}
		}
		if t.bili != nil {
			for _, pg := range t.bili.stack {
				if pg != nil && pg.video.BVID == oldID {
					pg.video = a.biliLocalVideo(newV)
					pg.title = newV.Desc
				}
			}
		}
	}
	if a.bili != nil {
		for _, pg := range a.bili.stack {
			if pg != nil && pg.video.BVID == oldID {
				pg.video = a.biliLocalVideo(newV)
				pg.title = newV.Desc
			}
		}
	}
}

// commitLocalCaptionRename applies the inline caption editor. If the file is
// held by the current player it releases it once and retries the rename.
func (a *app) commitLocalCaptionRename(s *slot) {
	if s == nil {
		return
	}
	u := a.localState()
	newV, err := a.renameLocalVideo(s.v, u.renameDraft)
	if err != nil && s.opened() {
		old := s.v
		a.release(s)
		newV, err = a.renameLocalVideo(old, u.renameDraft)
		if err == nil {
			s.v = newV
			a.prepare(s)
		}
	}
	if err != nil {
		a.toast = "重命名失败：" + err.Error()
		return
	}
	s.v = newV
	u.renameKey, u.renameDraft = "", ""
	if a.localSurface != localSurfaceNone {
		a.localBiliInvalidateLists()
	}
	a.toast = "已重命名"
	a.redraw()
}
