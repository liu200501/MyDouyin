package app

import (
	"context"
	"log"
	"os"
	pathpkg "path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"douyin/internal/dy"
	"douyin/internal/tvbox"
)

type localSort uint8

const (
	localSortCombined localSort = iota
	localSortLatest
)

type localCollection struct {
	Name  string
	Path  string
	Count int
	Cover string
}

type localCreator struct {
	ID          string
	Name        string
	Avatar      string
	Path        string
	LibID       string
	Updated     time.Time
	Order       int
	WorkCount   int
	PlayCount   int
	Collections []localCollection
}

type localWork struct {
	Video       dy.Video
	CreatorID   string
	CreatorName string
	Collection  string
	Mod         time.Time
	Order       int
}

type localFollowing struct {
	gen       int
	loading   bool
	loaded    bool
	err       string
	creators  []localCreator
	works     []localWork
	folders   []dy.Video
	workIndex map[string]localWork
}

func localCreatorName(dir string) string {
	name := strings.TrimSpace(filepath.Base(dir))
	name = strings.TrimPrefix(name, "@")
	if name == "" {
		return "博主"
	}
	return name
}

func localRemoteCreatorName(remotePath string) string {
	name := strings.TrimSpace(pathpkg.Base(strings.TrimRight(remotePath, "/")))
	name = strings.TrimPrefix(name, "@")
	if name == "" {
		return "博主"
	}
	return name
}

func (a *app) localWorkAvatar(v dy.Video) string {
	if isOpenListLocal(v) {
		return v.Cover
	}
	return localThumbURL(localVideoPath(v))
}

func localFollowingHas(kind localSort) bool { return kind == localSortLatest }

func (a *app) localWalkCreatorDir(dir, creatorID, creatorName, collection string,
	stats map[string]localStat, files *localFileServer, out *[]localWork, updated *time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	sortLocalEntries(entries)
	for _, ent := range entries {
		name := ent.Name()
		isDir := ent.IsDir()
		if localSkipName(name, isDir) {
			continue
		}
		p := filepath.Join(dir, name)
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if isDir {
			a.localWalkCreatorDir(p, creatorID, creatorName, collection, stats, files, out, updated)
			continue
		}
		if !localVideoExts[strings.ToLower(filepath.Ext(name))] || !info.Mode().IsRegular() {
			continue
		}
		v := localFile{path: p, mod: info.ModTime(), size: info.Size()}.video(stats[p], files.playURL(p))
		*out = append(*out, localWork{Video: v, CreatorID: creatorID, CreatorName: creatorName, Collection: collection, Mod: info.ModTime()})
		if info.ModTime().After(*updated) {
			*updated = info.ModTime()
		}
	}
}

func (a *app) scanLocalCreator(dir string, stats map[string]localStat, files *localFileServer) (localCreator, []localWork) {
	creator := localCreator{ID: localCreatorKey("", dir), Name: localCreatorName(dir), Path: dir}
	var works []localWork
	entries, err := os.ReadDir(dir)
	if err != nil {
		return creator, nil
	}
	sortLocalEntries(entries)
	for _, ent := range entries {
		name := ent.Name()
		isDir := ent.IsDir()
		if localSkipName(name, isDir) {
			continue
		}
		p := filepath.Join(dir, name)
		if isDir {
			start := len(works)
			a.localWalkCreatorDir(p, creator.ID, creator.Name, name, stats, files, &works, &creator.Updated)
			if len(works) > start {
				creator.Collections = append(creator.Collections, localCollection{
					Name: name, Path: p, Count: len(works) - start, Cover: a.localWorkAvatar(works[start].Video),
				})
			}
			continue
		}
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() || !localVideoExts[strings.ToLower(filepath.Ext(name))] {
			continue
		}
		v := localFile{path: p, mod: info.ModTime(), size: info.Size()}.video(stats[p], files.playURL(p))
		works = append(works, localWork{Video: v, CreatorID: creator.ID, CreatorName: creator.Name, Mod: info.ModTime()})
		if info.ModTime().After(creator.Updated) {
			creator.Updated = info.ModTime()
		}
	}
	creator.WorkCount = len(works)
	if len(works) > 0 {
		creator.Avatar = a.localWorkAvatar(works[0].Video)
	}
	return creator, works
}

func (a *app) localWalkRemoteCollection(svc localOpenListService, lib tvbox.RemoteLibrary, dir, collection, creatorID, creatorName string,
	out *[]localWork, updated *time.Time, depth int) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	entries, err := svc.BrowseRemote(ctx, lib, dir)
	cancel()
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir {
			if depth < 2 {
				a.localWalkRemoteCollection(svc, lib, e.Path, collection, creatorID, creatorName, out, updated, depth+1)
			}
			continue
		}
		v := openListEntryVideo(lib, e)
		*out = append(*out, localWork{Video: v, CreatorID: creatorID, CreatorName: creatorName, Collection: collection, Mod: e.Modified})
		if e.Modified.After(*updated) {
			*updated = e.Modified
		}
	}
}

func (a *app) scanRemoteCreator(cfg localOpenList, svc localOpenListService, creatorPath string) (localCreator, []localWork) {
	lib := cfg.remoteLibrary()
	lib.ID = cfg.ID
	creator := localCreator{ID: localCreatorKey(cfg.ID, creatorPath), Name: localRemoteCreatorName(creatorPath),
		Path: creatorPath, LibID: cfg.ID}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	entries, err := svc.BrowseRemote(ctx, lib, creatorPath)
	cancel()
	if err != nil {
		return creator, nil
	}
	var works []localWork
	for _, e := range entries {
		if e.IsDir {
			start := len(works)
			a.localWalkRemoteCollection(svc, lib, e.Path, e.Name, creator.ID, creator.Name, &works, &creator.Updated, 0)
			if len(works) > start {
				creator.Collections = append(creator.Collections, localCollection{
					Name: e.Name, Path: e.Path, Count: len(works) - start,
					Cover: a.localWorkAvatar(works[start].Video),
				})
			}
			continue
		}
		v := openListEntryVideo(lib, e)
		works = append(works, localWork{Video: v, CreatorID: creator.ID, CreatorName: creator.Name, Mod: e.Modified})
		if e.Modified.After(creator.Updated) {
			creator.Updated = e.Modified
		}
	}
	creator.WorkCount = len(works)
	if len(works) > 0 {
		creator.Avatar = a.localWorkAvatar(works[0].Video)
	}
	return creator, works
}

func (a *app) buildLocalFollowing() localFollowing {
	l := &a.lv
	stats := cloneLocalStats(l.store.Videos)
	files := &l.files
	svc := a.localOpenListSvc()
	folders := slices.Clone(l.store.Folders)
	openLists := a.localOpenLists()
	out := localFollowing{loaded: true, workIndex: map[string]localWork{}}
	seenCreator := map[string]bool{}
	seenWork := map[string]bool{}
	seenFolder := map[string]bool{}
	addFolder := func(v dy.Video) {
		if !seenFolder[v.ID] {
			seenFolder[v.ID] = true
			out.folders = append(out.folders, v)
		}
	}
	addCreator := func(c localCreator, ws []localWork) {
		if seenCreator[c.ID] {
			return
		}
		seenCreator[c.ID] = true
		c.Order = len(out.creators)
		out.creators = append(out.creators, c)
		for _, w := range ws {
			if seenWork[w.Video.ID] {
				continue
			}
			seenWork[w.Video.ID] = true
			w.Order = len(out.works)
			out.works = append(out.works, w)
			out.workIndex[w.Video.ID] = w
			if st, ok := stats[localVideoPath(w.Video)]; ok {
				for i := range out.creators {
					if out.creators[i].ID == c.ID {
						out.creators[i].PlayCount += st.Plays
						break
					}
				}
			}
		}
	}
	for _, root := range folders {
		base := filepath.Base(filepath.Clean(root))
		if strings.HasPrefix(base, "@") {
			c, ws := a.scanLocalCreator(root, stats, files)
			addCreator(c, ws)
			continue
		}
		addFolder(localFolderVideo(root))
		entries, err := os.ReadDir(root)
		if err != nil {
			log.Printf("local: read %s: %v", root, err)
			continue
		}
		sortLocalEntries(entries)
		for _, ent := range entries {
			if !ent.IsDir() || localSkipName(ent.Name(), true) || !strings.HasPrefix(ent.Name(), "@") {
				continue
			}
			c, ws := a.scanLocalCreator(filepath.Join(root, ent.Name()), stats, files)
			addCreator(c, ws)
		}
	}
	for _, cfg := range openLists {
		lib := cfg.remoteLibrary()
		lib.ID = cfg.ID
		rootBase := pathpkg.Base(strings.TrimRight(cfg.RootPath, "/"))
		if strings.HasPrefix(rootBase, "@") {
			c, ws := a.scanRemoteCreator(cfg, svc, cfg.RootPath)
			addCreator(c, ws)
			continue
		}
		addFolder(openListLibVideo(cfg.ID, cfg.displayName()))
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		entries, err := svc.BrowseRemote(ctx, lib, "")
		cancel()
		if err != nil {
			log.Printf("local openlist: browse %s: %v", cfg.displayName(), err)
			continue
		}
		for _, e := range entries {
			if !e.IsDir || !strings.HasPrefix(e.Name, "@") {
				continue
			}
			c, ws := a.scanRemoteCreator(cfg, svc, e.Path)
			addCreator(c, ws)
		}
	}
	return out
}

func (a *app) localWorksForDisplay(creatorID, collection string, filter localFilter) []dy.Video {
	l := &a.lv
	stats := cloneLocalStats(l.store.Videos)
	works := make([]localWork, 0, len(l.following.works))
	for _, w := range l.following.works {
		if creatorID != "" && w.CreatorID != creatorID {
			continue
		}
		if collection != "" && w.Collection != collection {
			continue
		}
		if !filter.keeps(stats[localVideoPath(w.Video)]) {
			continue
		}
		works = append(works, w)
	}
	if l.sort == localSortLatest {
		sort.SliceStable(works, func(i, j int) bool {
			if works[i].Mod.Equal(works[j].Mod) {
				return works[i].Order < works[j].Order
			}
			return works[i].Mod.After(works[j].Mod)
		})
	}
	out := make([]dy.Video, len(works))
	for i, w := range works {
		out[i] = w.Video
	}
	return out
}

func (a *app) localFollowingPager() dy.Pager[dy.Video] {
	vs := a.localWorksForDisplay("", "", a.lv.filter)
	served := false
	return func() ([]dy.Video, error) {
		if served {
			return nil, nil
		}
		served = true
		return vs, nil
	}
}

func (a *app) localCreatorPager(creatorID, collection string) dy.Pager[dy.Video] {
	vs := a.localWorksForDisplay(creatorID, collection, localFilter{})
	served := false
	return func() ([]dy.Video, error) {
		if served {
			return nil, nil
		}
		served = true
		return vs, nil
	}
}

func (a *app) refreshLocalFollowingPages() {
	cur := a.cur()
	if cur != nil && cur.local != nil && cur.local.kind != localPageFolder && cur.local.kind != localPageRemote {
		a.refresh(cur)
	}
	if a.lv.page != nil && a.lv.page != cur {
		a.refresh(a.lv.page)
	}
}

func (a *app) loadLocalFollowing() {
	l := &a.lv
	if l.following.loading {
		return
	}
	l.following.loading = true
	l.following.err = ""
	gen := l.following.gen + 1
	l.following.gen = gen
	go func() {
		f := a.buildLocalFollowing()
		a.post(func() {
			if l.following.gen != gen {
				return
			}
			f.loading = false
			l.following = f
			a.refreshLocalFollowingPages()
		})
	}()
}

func (a *app) invalidateLocalFollowing() {
	l := &a.lv
	l.following.gen++
	l.following = localFollowing{}
	a.refreshLocalFollowingPages()
}

func (a *app) setLocalSort(s localSort) {
	if a.lv.sort == s {
		return
	}
	a.lv.sort = s
	a.refreshLocalFollowingPages()
}

func (a *app) localCreatorByID(id string) (localCreator, bool) {
	for _, c := range a.lv.following.creators {
		if c.ID == id {
			return c, true
		}
	}
	return localCreator{}, false
}

func (a *app) localDisplayCreators() []localCreator {
	cs := append([]localCreator(nil), a.lv.following.creators...)
	if a.lv.sort == localSortLatest {
		sort.SliceStable(cs, func(i, j int) bool {
			if cs[i].Updated.Equal(cs[j].Updated) {
				return localNaturalLess(cs[i].Name, cs[j].Name)
			}
			return cs[i].Updated.After(cs[j].Updated)
		})
	}
	return cs
}

func (a *app) localWorkOf(id string) (localWork, bool) {
	w, ok := a.lv.following.workIndex[id]
	return w, ok
}
