package app

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"douyin/internal/dy"
	"douyin/internal/tvbox"
)

func (a *app) localOpenListLibraries() []tvbox.RemoteLibrary {
	if a.settingsFile == "" {
		return nil
	}
	return append([]tvbox.RemoteLibrary(nil), tvbox.NewStore(a.tvDir()).LoadState().Libraries...)
}

func (a *app) localOpenListLibrary(id string) (tvbox.RemoteLibrary, bool) {
	var libs []tvbox.RemoteLibrary
	if a.tv != nil {
		libs = a.tv.store.LoadState().Libraries
	} else {
		libs = a.localOpenListLibraries()
	}
	for _, lib := range libs {
		if lib.ID == id {
			return lib, true
		}
	}
	return tvbox.RemoteLibrary{}, false
}

func openListRemoteURL(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		return ref
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(ref, "/")
}

func openListEntryVideo(lib tvbox.RemoteLibrary, e tvbox.RemoteEntry) dy.Video {
	name := e.Name
	if ext := path.Ext(name); ext != "" {
		name = strings.TrimSuffix(name, ext)
	}
	cover := openListRemoteURL(lib.BaseURL, e.CoverURL)
	return dy.Video{
		ID: makeOpenListVideoID(lib.ID, e.Path), Desc: name,
		Size: e.Size, Created: e.Modified,
		Cover: cover, Poster: cover,
	}
}

var _ = context.Background
var _ = fmt.Sprintf
var _ = time.Second

func (a *app) localRemotePager(libID, remotePath string, filter localFilter) dy.Pager[dy.Video] {
	tv := a.ensureTV()
	cine, hasCine := tv.svc.(tvbox.CineService)
	lib, ok := a.localOpenListLibrary(libID)
	stats := cloneLocalStats(a.lv.store.Videos)
	served := false
	return func() ([]dy.Video, error) {
		if served {
			return nil, nil
		}
		served = true
		if !ok {
			return nil, fmt.Errorf("tvbox: OpenList library %q not found", libID)
		}
		if !hasCine {
			return nil, fmt.Errorf("tvbox: OpenList service unavailable")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		entries, err := cine.BrowseRemote(ctx, lib, remotePath)
		if err != nil {
			return nil, err
		}
		out := make([]dy.Video, 0, len(entries))
		for _, e := range entries {
			if e.IsDir {
				if filter.category == "" && filter.shelf == localAll {
					out = append(out, openListDirVideo(lib.ID, e.Path, e.Name))
				}
				continue
			}
			v := openListEntryVideo(lib, e)
			if !filter.keeps(stats[localVideoPath(v)]) {
				continue
			}
			out = append(out, v)
		}
		return out, nil
	}
}

func (a *app) resolveOpenListVideo(id string) (dy.Video, error) {
	libID, filePath, ok := parseOpenListVideoID(id)
	if !ok {
		return dy.Video{}, fmt.Errorf("unsupported OpenList video id")
	}
	tv := a.tv
	if tv == nil {
		return dy.Video{}, fmt.Errorf("OpenList service not ready")
	}
	var lib tvbox.RemoteLibrary
	found := false
	for _, l := range tv.store.LoadState().Libraries {
		if l.ID == libID {
			lib, found = l, true
			break
		}
	}
	if !found {
		return dy.Video{}, fmt.Errorf("OpenList library not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cine, ok := tv.svc.(tvbox.CineService)
	if !ok {
		return dy.Video{}, fmt.Errorf("OpenList service unavailable")
	}
	res, err := cine.PlayRemote(ctx, lib, filePath)
	if err != nil {
		return dy.Video{}, err
	}
	if res == nil || strings.TrimSpace(res.URL) == "" {
		return dy.Video{}, fmt.Errorf("OpenList returned no stream address")
	}
	name := path.Base(filePath)
	if ext := path.Ext(name); ext != "" {
		name = strings.TrimSuffix(name, ext)
	}
	return dy.Video{ID: id, Desc: name, PlayURL: res.URL, StreamHeaders: res.Headers}, nil
}
