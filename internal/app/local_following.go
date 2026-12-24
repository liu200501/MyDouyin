package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

const localFollowingCacheVersion = 1

type localFollowingVideoDisk struct {
	ID      string    `json:"id"`
	Desc    string    `json:"desc,omitempty"`
	Size    int64     `json:"size,omitempty"`
	Created time.Time `json:"created,omitempty"`
	Cover   string    `json:"cover,omitempty"`
	Poster  string    `json:"poster,omitempty"`
}

type localFollowingCollectionDisk struct {
	Name  string `json:"name"`
	Path  string `json:"path,omitempty"`
	Count int    `json:"count,omitempty"`
	Cover string `json:"cover,omitempty"`
}

type localFollowingCreatorDisk struct {
	ID          string                         `json:"id"`
	Name        string                         `json:"name"`
	Avatar      string                         `json:"avatar,omitempty"`
	Path        string                         `json:"path,omitempty"`
	LibID       string                         `json:"libId,omitempty"`
	Updated     time.Time                      `json:"updated,omitempty"`
	Order       int                            `json:"order,omitempty"`
	WorkCount   int                            `json:"workCount"`
	PlayCount   int                            `json:"playCount,omitempty"`
	Collections []localFollowingCollectionDisk `json:"collections,omitempty"`
}

type localFollowingWorkDisk struct {
	Video       localFollowingVideoDisk `json:"video"`
	CreatorID   string                  `json:"creatorId"`
	CreatorName string                  `json:"creatorName"`
	Collection  string                  `json:"collection,omitempty"`
	Mod         time.Time               `json:"mod,omitempty"`
	Order       int                     `json:"order,omitempty"`
}

type localFollowingDisk struct {
	Version   int                         `json:"version"`
	SavedAt   time.Time                   `json:"savedAt"`
	SourceKey string                      `json:"sourceKey"`
	Folders   []localFollowingVideoDisk   `json:"folders,omitempty"`
	Creators  []localFollowingCreatorDisk `json:"creators,omitempty"`
	Works     []localFollowingWorkDisk    `json:"works,omitempty"`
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

func localFollowingVideoToDisk(v dy.Video) localFollowingVideoDisk {
	return localFollowingVideoDisk{
		ID: v.ID, Desc: v.Desc, Size: v.Size, Created: v.Created,
		Cover: v.Cover, Poster: v.Poster,
	}
}

func (a *app) localFollowingVideoFromDisk(d localFollowingVideoDisk) dy.Video {
	v := dy.Video{
		ID: d.ID, Desc: d.Desc, Size: d.Size, Created: d.Created,
		Cover: d.Cover, Poster: d.Poster,
	}
	if isLocalVideo(v) && !isOpenListLocal(v) {
		v.PlayURL = a.lv.files.playURL(localVideoPath(v))
	}
	return v
}

// localFollowingSourceKey changes whenever the configured folders or
// OpenList connections change, so an old cached scan is never shown for a
// different set of sources.
func (a *app) localFollowingSourceKey() string {
	type sourceConfig struct {
		Folders   []string
		OpenLists []localOpenList
	}
	raw, err := json.Marshal(sourceConfig{Folders: a.lv.store.Folders, OpenLists: a.lv.openLists})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16])
}

func (a *app) saveLocalFollowing(f localFollowing) {
	l := &a.lv
	if l.followFile == "" {
		return
	}
	disk := localFollowingDisk{
		Version: localFollowingCacheVersion, SavedAt: time.Now(),
		SourceKey: a.localFollowingSourceKey(),
	}
	for _, v := range f.folders {
		disk.Folders = append(disk.Folders, localFollowingVideoToDisk(v))
	}
	for _, c := range f.creators {
		d := localFollowingCreatorDisk{
			ID: c.ID, Name: c.Name, Avatar: c.Avatar, Path: c.Path, LibID: c.LibID,
			Updated: c.Updated, Order: c.Order, WorkCount: c.WorkCount, PlayCount: c.PlayCount,
		}
		for _, col := range c.Collections {
			d.Collections = append(d.Collections, localFollowingCollectionDisk{
				Name: col.Name, Path: col.Path, Count: col.Count, Cover: col.Cover,
			})
		}
		disk.Creators = append(disk.Creators, d)
	}
	for _, w := range f.works {
		disk.Works = append(disk.Works, localFollowingWorkDisk{
			Video: localFollowingVideoToDisk(w.Video), CreatorID: w.CreatorID,
			CreatorName: w.CreatorName, Collection: w.Collection, Mod: w.Mod, Order: w.Order,
		})
	}
	raw, err := json.Marshal(disk)
	if err == nil {
		err = writeFileAtomic(filepath.Dir(l.followFile), l.followFile, raw)
	}
	if err != nil {
		log.Printf("local following: save: %v", err)
	}
}

func (a *app) loadLocalFollowingCache() bool {
	l := &a.lv
	if l.followFile == "" {
		return false
	}
	raw, err := os.ReadFile(l.followFile)
	if err != nil {
		return false
	}
	var disk localFollowingDisk
	if err := json.Unmarshal(raw, &disk); err != nil {
		log.Printf("local following: read %s: %v", l.followFile, err)
		return false
	}
	if disk.Version != localFollowingCacheVersion || disk.SourceKey != a.localFollowingSourceKey() {
		return false
	}
	f := localFollowing{loaded: true, workIndex: map[string]localWork{}}
	for _, d := range disk.Folders {
		f.folders = append(f.folders, a.localFollowingVideoFromDisk(d))
	}
	for _, d := range disk.Creators {
		c := localCreator{
			ID: d.ID, Name: d.Name, Avatar: d.Avatar, Path: d.Path, LibID: d.LibID,
			Updated: d.Updated, Order: d.Order, WorkCount: d.WorkCount, PlayCount: d.PlayCount,
		}
		for _, col := range d.Collections {
			c.Collections = append(c.Collections, localCollection{
				Name: col.Name, Path: col.Path, Count: col.Count, Cover: col.Cover,
			})
		}
		f.creators = append(f.creators, c)
	}
	plays := map[string]int{}
	for _, d := range disk.Works {
		w := localWork{
			Video: a.localFollowingVideoFromDisk(d.Video), CreatorID: d.CreatorID,
			CreatorName: d.CreatorName, Collection: d.Collection, Mod: d.Mod, Order: d.Order,
		}
		if _, ok := f.workIndex[w.Video.ID]; ok {
			continue
		}
		f.workIndex[w.Video.ID] = w
		f.works = append(f.works, w)
		if st, ok := l.store.Videos[localVideoPath(w.Video)]; ok {
			plays[w.CreatorID] += st.Plays
		}
	}
	for i := range f.creators {
		f.creators[i].PlayCount = plays[f.creators[i].ID]
	}
	f.creators = a.localBiliSyncCreators(f.creators)
	l.following = f
	return true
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

// walkLocalCreators descends through ordinary folders until it finds a
// folder whose name begins with @: that folder is a creator, and the walk
// does not look for more creators inside it (its subfolders are 合集).
func (a *app) walkLocalCreators(dir string, stats map[string]localStat, files *localFileServer,
	visit func(localCreator, []localWork)) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	sortLocalEntries(entries)
	for _, ent := range entries {
		name := ent.Name()
		if !ent.IsDir() || localSkipName(name, true) {
			continue
		}
		p := filepath.Join(dir, name)
		if strings.HasPrefix(name, "@") {
			c, ws := a.scanLocalCreator(p, stats, files)
			visit(c, ws)
			continue
		}
		a.walkLocalCreators(p, stats, files, visit)
	}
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

// walkRemoteCreators is walkLocalCreators for an OpenList library: nested
// non-@ folders are searched too, and an @ folder ends that branch as a
// creator whose direct subfolders are 合集.
func (a *app) walkRemoteCreators(cfg localOpenList, svc localOpenListService, lib tvbox.RemoteLibrary,
	dir string, seen map[string]bool, visit func(localCreator, []localWork)) {
	if seen[dir] {
		return
	}
	seen[dir] = true
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	entries, err := svc.BrowseRemote(ctx, lib, dir)
	cancel()
	if err != nil {
		log.Printf("local openlist: browse %s %q: %v", cfg.displayName(), dir, err)
		return
	}
	for _, e := range entries {
		if !e.IsDir {
			continue
		}
		if strings.HasPrefix(e.Name, "@") {
			c, ws := a.scanRemoteCreator(cfg, svc, e.Path)
			visit(c, ws)
			continue
		}
		a.walkRemoteCreators(cfg, svc, lib, e.Path, seen, visit)
	}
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
		a.walkLocalCreators(root, stats, files, func(c localCreator, ws []localWork) {
			addCreator(c, ws)
		})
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
		seen := map[string]bool{}
		a.walkRemoteCreators(cfg, svc, lib, "", seen, func(c localCreator, ws []localWork) {
			addCreator(c, ws)
		})
	}
	out.creators = a.localBiliSyncCreators(out.creators)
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

func (a *app) startLocalFollowing(force bool) {
	l := &a.lv
	if l.following.loading && !force {
		return
	}
	gen := l.following.gen + 1
	if force {
		l.following = localFollowing{gen: gen, loading: true}
	} else {
		l.following.gen = gen
		l.following.loading = true
		l.following.err = ""
	}
	go func() {
		f := a.buildLocalFollowing()
		a.post(func() {
			if l.following.gen != gen {
				return
			}
			f.gen = gen
			f.loading = false
			l.following = f
			a.saveLocalFollowing(f)
			a.refreshLocalFollowingPages()
		})
	}()
}

func (a *app) loadLocalFollowing() { a.startLocalFollowing(false) }

// refreshLocalFollowing discards the cached scan (including the persisted
// copy) and scans every configured local folder and OpenList connection
// again.
func (a *app) refreshLocalFollowing() {
	a.startLocalFollowing(true)
	a.img.retryFailed()
	a.rebuildModifiedLocalThumbs()
	a.refreshLocalFollowingPages()
}

// rebuildModifiedLocalThumbs invalidates only cache entries whose source file
// changed since the thumbnail/video-info cache was written.
func (a *app) rebuildModifiedLocalThumbs() {
	if a.localImg != nil {
		a.localImg.retryFailed()
	}
	if a.bili != nil && a.bili.svc == nil && a.bili.img != nil {
		a.bili.img.retryFailed()
	}
	for _, w := range a.lv.following.works {
		if !isLocalVideo(w.Video) || isOpenListLocal(w.Video) {
			continue
		}
		path := localVideoPath(w.Video)
		fi, err := os.Stat(path)
		if err != nil {
			continue
		}
		if thumb := localThumbCacheFile(a, path); thumb != "" {
			if ci, err := os.Stat(thumb); err == nil && ci.ModTime().Before(fi.ModTime()) {
				_ = os.Remove(thumb)
			}
		}
		if info := localVideoInfoCacheFile(path); info != "" {
			if ci, err := os.Stat(info); err == nil && ci.ModTime().Before(fi.ModTime()) {
				_ = os.Remove(info)
			}
		}
	}
}

func (a *app) resetLocalFollowing() {
	l := &a.lv
	l.following.gen++
	l.following = localFollowing{}
}

func (a *app) invalidateLocalFollowing() {
	a.resetLocalFollowing()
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
