package app

import (
	"context"
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"
	"time"

	"douyin/internal/dy"
	"douyin/internal/tvbox"
)

func canRenameLocalVideo(v dy.Video) bool {
	return isLocalVideo(v) && !isOpenListLocal(v)
}

func canRenameOpenListVideo(v dy.Video) bool {
	return isOpenListLocal(v)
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

func validateLocalFileName(oldBase, newName string) (string, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" || newName == "." || newName == ".." || strings.ContainsAny(newName, `/\`) {
		return "", fmt.Errorf("文件名不合法")
	}
	if newName == oldBase {
		return "", nil
	}
	return newName, nil
}

// renameAnyLocalVideo renames either a local disk file or an OpenList file.
func (a *app) renameAnyLocalVideo(v dy.Video, newName string) (dy.Video, error) {
	if isOpenListLocal(v) {
		return a.renameOpenListVideo(v, newName)
	}
	return a.renameLocalDiskVideo(v, newName)
}

func (a *app) renameLocalDiskVideo(v dy.Video, newName string) (dy.Video, error) {
	if !canRenameLocalVideo(v) {
		return v, fmt.Errorf("只能重命名本地文件")
	}
	oldPath := localVideoPath(v)
	name, err := validateLocalFileName(filepath.Base(oldPath), newName)
	if err != nil || name == "" {
		return v, err
	}
	newPath := filepath.Join(filepath.Dir(oldPath), name)
	if _, err := os.Stat(newPath); err == nil {
		return v, fmt.Errorf("同名文件已存在")
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return v, err
	}
	a.lv.files.renamePath(oldPath, newPath)
	newV := v
	newV.ID = localIDPrefix + newPath
	newV.Desc = strings.TrimSuffix(name, filepath.Ext(name))
	newV.PlayURL = a.lv.files.playURL(newPath)
	a.migrateRenamedVideo(v.ID, newV, oldPath, newPath)
	return newV, nil
}

type localOpenListRenamer interface {
	RenameRemote(ctx context.Context, lib tvbox.RemoteLibrary, filePath, newName string) error
}

func (a *app) renameOpenListVideo(v dy.Video, newName string) (dy.Video, error) {
	libID, remotePath, ok := parseOpenListVideoID(v.ID)
	if !ok {
		return v, fmt.Errorf("只能重命名本地文件")
	}
	cfg, ok := a.localOpenListByID(libID)
	if !ok {
		return v, fmt.Errorf("找不到 OpenList 连接")
	}
	svc, ok := a.localOpenListSvc().(localOpenListRenamer)
	if !ok {
		return v, fmt.Errorf("当前 OpenList 不支持重命名")
	}
	name, err := validateLocalFileName(pathpkg.Base(remotePath), newName)
	if err != nil || name == "" {
		return v, err
	}
	newRemote := pathpkg.Join(pathpkg.Dir(remotePath), name)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := svc.RenameRemote(ctx, cfg.remoteLibrary(), remotePath, name); err != nil {
		return v, err
	}
	newV := v
	newV.ID = makeOpenListVideoID(libID, newRemote)
	newV.Desc = strings.TrimSuffix(name, pathpkg.Ext(name))
	newV.PlayURL = ""
	newV.StreamHeaders = nil
	a.migrateRenamedVideo(v.ID, newV, localVideoPath(v), localVideoPath(newV))
	return newV, nil
}

func (a *app) migrateRenamedVideo(oldID string, newV dy.Video, oldPath, newPath string) {
	if oldPath != newPath {
		if st, ok := a.lv.store.Videos[oldPath]; ok {
			delete(a.lv.store.Videos, oldPath)
			a.lv.store.Videos[newPath] = st
		}
		if st, ok := a.lvBili.Videos[oldPath]; ok {
			delete(a.lvBili.Videos, oldPath)
			a.lvBili.Videos[newPath] = st
		}
		a.lv.save()
		a.saveLocalBiliStore()
	}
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
		if !isOpenListLocal(newV) {
			oldThumb, newThumb := localThumbURL(oldPath), localThumbURL(newPath)
			for i := range a.lv.following.creators {
				for j := range a.lv.following.creators[i].Collections {
					if a.lv.following.creators[i].Collections[j].Cover == oldThumb {
						a.lv.following.creators[i].Collections[j].Cover = newThumb
					}
				}
			}
		}
		changedFollowing = true
	}
	if changedFollowing {
		a.saveLocalFollowing(a.lv.following)
	}
	if cache := localVideoInfoCacheFile(oldPath); cache != "" {
		_ = os.Remove(cache)
	}
	if u := a.localState(); u.videoInfos != nil {
		delete(u.videoInfos, oldPath)
	}
	a.replaceLocalVideoSlots(oldID, newV)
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

// commitLocalCaptionRename applies the inline caption editor. If a local disk
// file is held by the current player it releases it once and retries.
func (a *app) commitLocalCaptionRename(s *slot) {
	if s == nil {
		return
	}
	u := a.localState()
	newV, err := a.renameAnyLocalVideo(s.v, u.renameDraft)
	if err != nil && canRenameLocalVideo(s.v) && s.opened() {
		old := s.v
		a.release(s)
		newV, err = a.renameAnyLocalVideo(old, u.renameDraft)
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
