package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"path"
	"path/filepath"
	"strings"
	"time"

	"douyin/internal/dy"
	"douyin/internal/tvbox"
)

// localOpenList is one OpenList server configured for 抖音's 本地 page only.
// It never reads or writes MyTV's tvbox-state.json.
type localOpenList struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	BaseURL  string `json:"baseUrl"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Token    string `json:"token,omitempty"`
	RootPath string `json:"rootPath,omitempty"`
}

func (o localOpenList) remoteLibrary() tvbox.RemoteLibrary {
	return tvbox.RemoteLibrary{
		ID: o.ID, Name: o.displayName(), Kind: tvbox.RemoteOpenList,
		BaseURL: o.BaseURL, Username: o.Username, Password: o.Password,
		Token: o.Token, RootPath: o.RootPath,
	}
}

func (o localOpenList) displayName() string {
	if name := strings.TrimSpace(o.Name); name != "" {
		return name
	}
	u := strings.TrimSpace(o.BaseURL)
	u = strings.TrimPrefix(strings.TrimPrefix(u, "http://"), "https://")
	u = strings.TrimRight(u, "/")
	if u == "" {
		return "OpenList"
	}
	return u
}

// localOpenListService is the part of tvbox.Client that 本地 needs. Tests
// inject a fake through localVideos.olSvc.
type localOpenListService interface {
	BrowseRemote(ctx context.Context, lib tvbox.RemoteLibrary, dirPath string) ([]tvbox.RemoteEntry, error)
	PlayRemote(ctx context.Context, lib tvbox.RemoteLibrary, filePath string) (*tvbox.RemotePlayResult, error)
}

type localOLDialog struct {
	open    bool
	editID  string
	name    string
	url     string
	user    string
	pass    string
	token   string
	root    string
	msg     string
	testing bool
}

func newLocalOpenListID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("ol-%d", time.Now().UnixNano())
	}
	return "ol-" + hex.EncodeToString(b[:])
}

func (l *localVideos) saveOpenLists() {
	if l.openFile == "" {
		return
	}
	raw, err := json.Marshal(l.openLists)
	if err == nil {
		err = writeFileAtomic(filepath.Dir(l.openFile), l.openFile, raw)
	}
	if err != nil {
		log.Printf("local openlist: save: %v", err)
	}
}

func (a *app) localOpenLists() []localOpenList {
	return append([]localOpenList(nil), a.lv.openLists...)
}

func (a *app) localOpenListByID(id string) (localOpenList, bool) {
	for _, o := range a.lv.openLists {
		if o.ID == id {
			return o, true
		}
	}
	return localOpenList{}, false
}

func (a *app) localOpenListSvc() localOpenListService {
	if a.lv.olSvc != nil {
		return a.lv.olSvc
	}
	a.lv.olSvc = tvbox.New(tvbox.Config{ProxyURL: strings.TrimSpace(a.proxyURL)})
	return a.lv.olSvc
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

func (a *app) localRemotePager(libID, remotePath string, filter localFilter) dy.Pager[dy.Video] {
	cfg, ok := a.localOpenListByID(libID)
	svc := a.localOpenListSvc()
	lib := cfg.remoteLibrary()
	stats := cloneLocalStats(a.lv.store.Videos)
	served := false
	return func() ([]dy.Video, error) {
		if served {
			return nil, nil
		}
		served = true
		if !ok {
			return nil, fmt.Errorf("local OpenList %q not found", libID)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		entries, err := svc.BrowseRemote(ctx, lib, remotePath)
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
		return dy.Video{}, fmt.Errorf("unsupported local OpenList video id")
	}
	cfg, ok := a.localOpenListByID(libID)
	if !ok {
		return dy.Video{}, fmt.Errorf("local OpenList connection not found")
	}
	svc := a.localOpenListSvc()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := svc.PlayRemote(ctx, cfg.remoteLibrary(), filePath)
	if err != nil {
		return dy.Video{}, err
	}
	if res == nil || strings.TrimSpace(res.URL) == "" {
		return dy.Video{}, fmt.Errorf("local OpenList returned no stream address")
	}
	name := path.Base(filePath)
	if ext := path.Ext(name); ext != "" {
		name = strings.TrimSuffix(name, ext)
	}
	return dy.Video{ID: id, Desc: name, PlayURL: res.URL, StreamHeaders: res.Headers}, nil
}
