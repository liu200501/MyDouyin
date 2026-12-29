package app

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"io/fs"
	"log"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"douyin/internal/dy"
	"douyin/internal/media"
	"douyin/internal/tiktok"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 本地 (#273) is the videos of folders on this computer, flicked through as
// 抖音's are, and shown as cards. What each file played, 喜欢, 收藏 and the
// 分类 the user put it in is kept in local-videos.json beside the settings,
// by its path; the list puts the least played first, those played as often
// in a new order each time. A video the user does not want goes to the
// system's trash, never deleted for good.

// A local video's dy.Video has its path as ID after localIDPrefix, and its
// file as PlayURL. It has no author: nothing of it goes to Douyin.
const localIDPrefix = "local:"

func isLocalVideo(v dy.Video) bool { return strings.HasPrefix(v.ID, localIDPrefix) }

func localVideoPath(v dy.Video) string { return strings.TrimPrefix(v.ID, localIDPrefix) }

// localSidecars is what a local video's file has beside it, as a download
// saves them: its bullet comments in time order (<name>.xml, else
// <name>.ass), and a subtitle track for each <name>[.lang].srt, its cues at
// the same index.
type localSidecars struct {
	danmaku []dy.Danmaku
	tracks  []dy.SubtitleTrack
	cues    [][]tiktok.SubtitleCue
}

// localSidecars is s's sidecars once read, nil meanwhile: the first ask
// reads them in the background, once for the slot.
func (a *app) localSidecars(s *slot) *localSidecars {
	if s.sidecars != nil || s.sidecarsLoading || !isLocalVideo(s.v) {
		return s.sidecars
	}
	if isOpenListLocal(s.v) {
		s.sidecars = &localSidecars{}
		return s.sidecars
	}
	s.sidecarsLoading = true
	path := localVideoPath(s.v)
	go func() {
		sc := readLocalSidecars(path)
		a.post(func() { s.sidecars, s.sidecarsLoading = sc, false })
	}()
	return nil
}

func readLocalSidecars(path string) *localSidecars {
	sc := &localSidecars{}
	for _, e := range loadLocalDanmakuSidecar(path) {
		sc.danmaku = append(sc.danmaku, dy.Danmaku{At: e.At, Text: e.Text})
	}
	slices.SortStableFunc(sc.danmaku, func(x, y dy.Danmaku) int { return cmp.Compare(x.At, y.At) })
	for _, f := range loadLocalSubtitleSidecars(path) {
		cues := make([]tiktok.SubtitleCue, len(f.Cues))
		for i, c := range f.Cues {
			cues[i] = tiktok.SubtitleCue{Start: c.From, End: c.To, Text: c.Text}
		}
		sc.tracks = append(sc.tracks, dy.SubtitleTrack{Lang: f.Lang, Label: f.Label, URL: localSubtitleScheme + f.Path})
		sc.cues = append(sc.cues, cues)
	}
	return sc
}

// localSubtitleScheme marks a local video's subtitle track as one of its
// sidecars, read with it rather than fetched.
const localSubtitleScheme = "local://"

// cuesOf is the cues of the track at url.
func (sc *localSidecars) cuesOf(url string) []tiktok.SubtitleCue {
	for i, tr := range sc.tracks {
		if tr.URL == url {
			return sc.cues[i]
		}
	}
	return nil
}

// localVideoExts are the files 本地 lists. A file still downloading, as
// .part or .crdownload, has its own extension and is left out.
var localVideoExts = map[string]bool{
	".mp4": true, ".mov": true, ".m4v": true, ".mkv": true,
	".webm": true, ".avi": true, ".flv": true, ".ts": true,
}

// localStat is what is kept of one file. A file with nothing to keep has
// no entry.
type localStat struct {
	Plays         int            `json:"plays,omitempty"`
	Liked         bool           `json:"liked,omitempty"`
	Saved         bool           `json:"saved,omitempty"`
	Folders       []string       `json:"folders,omitempty"`       // 本地收藏夹 ID
	Recommended   bool           `json:"recommended,omitempty"`   // 推荐给朋友
	RecommendedBy string         `json:"recommendedBy,omitempty"` // 推荐人（默认抖音登录账号）
	Coined        int            `json:"coined,omitempty"`        // B站本地投币: 0/1/2
	Danmaku       []localDanmaku `json:"danmaku,omitempty"`       // B站本地弹幕
	Categories    []string       `json:"categories,omitempty"`    // of localStore.Categories, in its order
}

type localDanmaku struct {
	AtMS  int64  `json:"atMs"`
	Text  string `json:"text"`
	Color uint32 `json:"color,omitempty"`
}

func (s localStat) empty() bool {
	return s.Plays == 0 && !s.Liked && !s.Saved && s.Coined == 0 &&
		len(s.Danmaku) == 0 && len(s.Categories) == 0 && len(s.Folders) == 0 &&
		!s.Recommended
}

type localFavFolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// localStore is local-videos.json.
type localStore struct {
	Folders    []string             `json:"folders,omitempty"`
	Categories []string             `json:"categories,omitempty"` // the user's own, in the order they show
	Videos     map[string]localStat `json:"videos,omitempty"`     // by the file's path
	FavFolders []localFavFolder     `json:"favFolders,omitempty"` // 本地收藏夹
	Followed   []string             `json:"followed,omitempty"`   // 关注的本地博主 ID
	RecommenderName   string `json:"recommenderName,omitempty"`   // MyDyLocal 左下角推荐卡片名称
	RecommenderAvatar string `json:"recommenderAvatar,omitempty"` // MyDyLocal 左下角推荐卡片头像
	BiliDataSource    string `json:"biliDataSource,omitempty"`    // MyBiLocal: "bili" / "dy"
}

// localShelf is which of the videos 本地 shows: all, or those liked or saved.
type localShelf uint8

const (
	localAll localShelf = iota
	localLiked
	localSaved
)

var localShelfNames = [...]string{"全部", "喜欢", "收藏"}

// localFilter is what 本地 lists, its cards and the flicking through them:
// a shelf, or with category set, the videos put in it.
type localFilter struct {
	shelf    localShelf
	category string
}

func (f localFilter) keeps(st localStat) bool {
	switch {
	case f.category != "":
		return slices.Contains(st.Categories, f.category)
	case f.shelf == localLiked:
		return st.Liked
	case f.shelf == localSaved:
		return st.Saved
	}
	return true
}

// localVideos is 本地's state.
type localWorksPanel struct {
	open      bool
	creatorID string
	hidden    bool // user closed the panel for the current playback session
	list      ui.ListState
}

type localVideos struct {
	owner      *app // only for private local UI state; never for online state
	file       string // local-videos.json; "" keeps nothing
	openFile   string // local-openlist.json; "" keeps nothing
	followFile string // local-following.json; cached scan of folders and OpenList
	store      localStore
	openLists  []localOpenList
	olSvc      localOpenListService
	ol         localOLDialog
	following  localFollowing
	panel      localWorksPanel
	sort       localSort
	page       *page // 本地 in the dock
	filter     localFilter
	activeRoot string // selected root group key on 本地's home
	favDraft   string // new local favorite folder name
	favOpen    bool   // local favorite folder picker
	favNewOpen bool
	favChoices []localFavChoice
	favKey     string    // video whose folders favChoices holds
	favUntil   time.Time // outside-press dismiss, as collect_folders.go
	counted    *slot // whose play was counted last: another plays before it counts again
	picking    bool  // the folder dialog is open
	files      localFileServer
	saved      func(localStore) // has the other windows take the store
	covers     *images          // the cards' pictures, by localCoverKey

	frame    func(path string, edge int) ([]byte, error) // a picture of a video; nil for media.FileThumbnail
	trash    func(path string) error                     // to the system's trash; nil for mygo.Shell.TrashItem
	confirm  *slot                                       // the video asked to go to the trash, until confirmed
	trashing bool                                        // a file on its way there

	catOpen    bool      // the rail's 分类 menu
	catName    string    // the new category typed there
	catBox     ui.Handle // its field
	moreOpen   bool      // the rail's 更多 menu
	moreUntil  time.Time // outside-press dismiss
	manageOpen bool      // 管理分类
	drafts     []string  // its fields, a category's new name by its place
	newName    string    // its field for a new one
}

// modalOpen reports whether a dialog of 本地 is over the window, which the
// player's keys stay out of.
func (l *localVideos) modalOpen() bool {
	var u *localUIState
	if l.owner != nil {
		u = l.owner.localState()
	} else {
		u = newLocalUIState()
	}
	// 分类 stays open while stepping through videos, so it is not modal.
	return l.confirm != nil || u.manageOpen || l.ol.open || l.panel.open || u.moreOpen || u.favOpen
}

// loadLocalVideos reads local-videos.json and makes 本地's page.
func (a *app) loadLocalVideos() {
	l := &a.lv
	l.owner = a
	a.initLocalBiliStore()
	if a.localImg == nil {
		a.localImg = newImages(a.fetchImage, a.post)
		a.localImg.failed = a.imageFailed
		a.localImg.cacheDir = programTempThumbDir()
		a.localImg.keep, a.localImg.budget = 96, 56<<20
		a.localImg.releasePixels = a.win != nil
	}
	if a.settingsFile != "" {
		l.file = filepath.Join(filepath.Dir(a.settingsFile), "local-videos.json")
		l.openFile = filepath.Join(filepath.Dir(a.settingsFile), "local-openlist.json")
		l.followFile = filepath.Join(filepath.Dir(a.settingsFile), "local-following.json")
		if raw, err := os.ReadFile(l.file); err == nil {
			if err := json.Unmarshal(raw, &l.store); err != nil {
				log.Printf("local: read %s: %v", l.file, err)
				l.store = localStore{}
			}
		}
		if raw, err := os.ReadFile(l.openFile); err == nil {
			if err := json.Unmarshal(raw, &l.openLists); err != nil {
				log.Printf("local openlist: read %s: %v", l.openFile, err)
				l.openLists = nil
			}
		}
	}
	l.following = localFollowing{}
	a.loadLocalFollowingCache()
	l.saved = func(s localStore) {
		for _, w := range a.allWindows() {
			w.lv.store = s
		}
	}
	l.covers = newImages(l.cover, a.post)
	l.covers.slots = make(chan struct{}, 2) // the rest wait for a later frame, where they still show
	l.covers.releasePixels = true
	l.covers.keep, l.covers.budget = 96, 56<<20 // as 推荐's grid
	if a.cacheDir != "" {
		l.covers.cacheDir, l.covers.cacheKeep = filepath.Join(a.cacheDir, "local-covers"), localCoverFiles
	}
	p := &page{title: "本地", grid: true, covers: portraitCovers, local: &localPageState{kind: localPageRoot}}
	p.restart = func() dy.Pager[dy.Video] { return a.localFollowingPager() }
	p.next = p.restart()
	l.page = p
	if l.olSvc == nil {
		l.olSvc = a.localOpenListSvc()
	}
}

func (l *localVideos) save() {
	if l.saved != nil {
		l.saved(l.store)
	}
	if l.file == "" {
		return
	}
	raw, err := json.Marshal(l.store)
	if err == nil {
		err = writeFileAtomic(filepath.Dir(l.file), l.file, raw)
	}
	if err != nil {
		log.Printf("local: save: %v", err)
	}
}

func (l *localVideos) put(path string, st localStat) {
	if st.empty() {
		delete(l.store.Videos, path)
	} else {
		if l.store.Videos == nil {
			l.store.Videos = map[string]localStat{}
		}
		l.store.Videos[path] = st
	}
	l.save()
}

// localPager lists the folders' videos as they are now, once: the folders
// are read and the list ordered off the frame, from what is kept as the
// list starts.
func (a *app) localPager() dy.Pager[dy.Video] {
	l := &a.lv
	folders, stats, filter := slices.Clone(l.store.Folders), cloneLocalStats(l.store.Videos), l.filter
	rng := mrand.New(mrand.NewPCG(mrand.Uint64(), mrand.Uint64()))
	served := false
	return func() ([]dy.Video, error) {
		if served || len(folders) == 0 {
			return nil, nil
		}
		served = true
		files, err := scanLocal(folders)
		if err != nil {
			log.Printf("local: %v", err)
			if len(files) == 0 {
				return nil, err
			}
		}
		files = orderLocal(files, stats, filter, rng)
		vs := make([]dy.Video, len(files))
		for i, f := range files {
			vs[i] = f.video(stats[f.path], l.files.playURL(f.path))
		}
		return vs, nil
	}
}

func cloneLocalStats(m map[string]localStat) map[string]localStat {
	out := make(map[string]localStat, len(m))
	for k, v := range m {
		v.Categories = slices.Clone(v.Categories)
		v.Folders = slices.Clone(v.Folders)
		v.Danmaku = slices.Clone(v.Danmaku)
		out[k] = v
	}
	return out
}

// localFile is a video found in a folder.
type localFile struct {
	path string
	mod  time.Time
	size int64
}

func (f localFile) video(st localStat, playURL string) dy.Video {
	name := filepath.Base(f.path)
	return dy.Video{
		ID: localIDPrefix + f.path, Desc: strings.TrimSuffix(name, filepath.Ext(name)),
		PlayURL: playURL, Size: f.size, Created: f.mod, Liked: st.Liked, Saved: st.Saved,
	}
}

// scanLocal finds the videos in folders and those under them, each once
// where folders nest. Hidden files and folders are left out, and the
// recycle bin and system folders of a drive's root.
func scanLocal(folders []string) ([]localFile, error) {
	seen := map[string]bool{}
	var files []localFile
	var errs []error
	for _, root := range folders {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if p == root {
					return err
				}
				return nil // a folder it cannot read: the rest still lists
			}
			name := d.Name()
			if p != root && (strings.HasPrefix(name, ".") || d.IsDir() && (strings.HasPrefix(name, "$") || name == "System Volume Information")) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() || !localVideoExts[strings.ToLower(filepath.Ext(name))] || seen[p] {
				return nil
			}
			info, err := os.Stat(p) // through a link, to the file
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
			seen[p] = true
			files = append(files, localFile{path: p, mod: info.ModTime(), size: info.Size()})
			return nil
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return files, errors.Join(errs...)
}

// orderLocal is the videos filter keeps, the least played first, those
// played as often shuffled by rng.
func orderLocal(files []localFile, stats map[string]localStat, filter localFilter, rng *mrand.Rand) []localFile {
	kept := make([]localFile, 0, len(files))
	for _, f := range files {
		if filter.keeps(stats[f.path]) {
			kept = append(kept, f)
		}
	}
	rng.Shuffle(len(kept), func(i, j int) { kept[i], kept[j] = kept[j], kept[i] })
	slices.SortStableFunc(kept, func(x, y localFile) int { return cmp.Compare(stats[x.path].Plays, stats[y.path].Plays) })
	return kept
}

// watchLocal counts s played once it played watchedAfter, as 抖音's are
// counted watched, and again once another played or it looped.
func (a *app) watchLocal(s *slot, at time.Duration, looped bool) {
	l := &a.lv
	if looped && l.counted == s {
		l.counted = nil
	}
	if at < watchedAfter || l.counted == s {
		return
	}
	l.counted = s
	path := localVideoPath(s.v)
	st := l.store.Videos[path]
	st.Plays++
	l.put(path, st)
}

// toggleLocal likes s's video, or saves it, or takes that back.
func (a *app) toggleLocal(s *slot, save bool) {
	path := localVideoPath(s.v)
	st := a.lv.store.Videos[path]
	if save {
		turn(&s.v.Saved, &s.v.Collects, !st.Saved)
		st.Saved = s.v.Saved
		if !st.Saved {
			st.Folders = nil
		} else if len(st.Folders) == 0 {
			st.Folders = []string{localDefaultFavFolder}
		}
		if !a.turnToastsOff {
			a.toast = turnedToast(true, st.Saved)
		}
	} else {
		turn(&s.v.Liked, &s.v.Likes, !st.Liked)
		st.Liked = s.v.Liked
		if !a.turnToastsOff {
			a.toast = onOff(st.Liked, "已喜欢", "已取消喜欢")
		}
	}
	a.lv.put(path, st)
	a.refreshLocalMine()
}

// localRailCounts derives stable display counts for a local video's rail,
// keyed on the video ID so the same file always shows the same numbers:
// 喜欢 ≫ 收藏 > 分享 > 评论, all within 1W..100W.
func localRailCounts(id string) (likes, comments, collects, shares int) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(id))
	seed := h.Sum64()
	mix := func(salt uint64, span int) int {
		x := seed ^ (salt * 0x9e3779b97f4a7c15)
		x ^= x >> 30
		x *= 0xbf58476d1ce4e5b9
		x ^= x >> 27
		x *= 0x94d049bb133111eb
		x ^= x >> 31
		return int(x % uint64(span))
	}
	comments = 10000 + mix(1, 20000)                   // 1W..3W
	shares = comments + 10000 + mix(2, 40000)          // 2W..7W
	collects = shares + 10000 + mix(3, 60000)          // 3W..13W
	// Keep headroom for the +1 from a like, so the shown count stays ≤ 100W.
	likes = min(collects*7+200000+mix(4, 300000), 999000) // 41W..99.9W
	return
}

// localKeys are the 抖音 keys that work over a local video: the rest ask
// Douyin about it.
var localKeys = map[keyActionID]bool{actLike: true, actCollect: true, actAutoNext: true, actLocalCategory: true, actLocalTrash: true, actVideoMute: true}

// cleanCategory is name as a category is named, or "" where it cannot
// be one: empty, or another's name.
func (l *localVideos) cleanCategory(name, except string) string {
	name = strings.TrimSpace(name)
	if name == "" || name != except && slices.Contains(l.store.Categories, name) {
		return ""
	}
	return name
}

// addLocalCategory makes a category; false where name cannot be one.
func (a *app) addLocalCategory(name string) bool {
	l := &a.lv
	if name = l.cleanCategory(name, ""); name == "" {
		return false
	}
	l.store.Categories = append(l.store.Categories, name)
	l.save()
	return true
}

// renameLocalCategory names category old name, in every video put in it
// and in what 本地 shows.
func (a *app) renameLocalCategory(old, name string) bool {
	l := &a.lv
	i := slices.Index(l.store.Categories, old)
	if name = l.cleanCategory(name, old); i < 0 || name == "" {
		return false
	}
	l.store.Categories[i] = name
	for path, st := range l.store.Videos {
		if j := slices.Index(st.Categories, old); j >= 0 {
			st.Categories = slices.Clone(st.Categories)
			st.Categories[j] = name
			l.store.Videos[path] = st
		}
	}
	if l.filter.category == old {
		l.filter.category = name // the same videos
	}
	l.save()
	return true
}

// deleteLocalCategory takes category name away, and every video out of it.
func (a *app) deleteLocalCategory(name string) {
	l := &a.lv
	l.store.Categories = slices.DeleteFunc(slices.Clone(l.store.Categories), func(c string) bool { return c == name })
	for path, st := range l.store.Videos {
		if slices.Contains(st.Categories, name) {
			st.Categories = slices.DeleteFunc(slices.Clone(st.Categories), func(c string) bool { return c == name })
			if st.empty() {
				delete(l.store.Videos, path)
			} else {
				l.store.Videos[path] = st
			}
		}
	}
	l.save()
	if l.filter.category == name {
		a.setLocalFilter(localFilter{})
	}
}

// toggleLocalCategory puts s's video in category name, or takes it out.
func (a *app) toggleLocalCategory(s *slot, name string) {
	l := &a.lv
	path := localVideoPath(s.v)
	st := l.store.Videos[path]
	if slices.Contains(st.Categories, name) {
		st.Categories = slices.DeleteFunc(slices.Clone(st.Categories), func(c string) bool { return c == name })
	} else { // in the order the categories show
		st.Categories = slices.DeleteFunc(slices.Clone(l.store.Categories), func(c string) bool {
			return c != name && !slices.Contains(st.Categories, c)
		})
	}
	l.put(path, st)
}

// askTrashLocal asks to move s's file to the trash; asked already, pressed
// again, it moves it.
func (a *app) askTrashLocal(s *slot) {
	l := &a.lv
	if isOpenListLocal(s.v) {
		a.toast = "网盘里的视频不能移到回收站"
		return
	}
	if l.confirm == s {
		a.trashLocal(s)
		return
	}
	if !l.trashing {
		l.confirm = s
	}
}

// trashLocal moves s's file to the system's trash, through mygo, which on
// Windows refuses a file the recycle bin cannot take rather than delete it
// for good. Its player lets go of the file first: Windows does not move a
// file open. Moved, the video leaves the list and the next one plays.
func (a *app) trashLocal(s *slot) {
	l := &a.lv
	l.confirm = nil
	if isOpenListLocal(s.v) {
		a.toast = "网盘里的视频不能移到回收站"
		return
	}
	if l.trashing {
		return
	}
	p, path := l.page, localVideoPath(s.v)
	if cur := a.cur(); cur != nil && cur.local != nil {
		p = cur
	}
	trash := l.trash
	if trash == nil {
		trash = mygo.Shell.TrashItem
	}
	l.trashing = true
	a.release(s)
	go func() {
		err := trash(path)
		for try := 0; err != nil && runtime.GOOS == "windows" && try < 3; try++ { // the decoder may hold it a moment on
			time.Sleep(250 * time.Millisecond)
			err = trash(path)
		}
		a.post(func() {
			l.trashing = false
			if err != nil {
				log.Printf("local: trash %s: %v", path, err)
				a.toast = fmt.Sprintf("没能移入回收站：%s", err)
				if runtime.GOOS == "darwin" {
					a.toast = fmt.Sprintf("没能移入废纸篓：%s", err)
				}
				a.fill()
				return
			}
			if i := slices.Index(p.list, s); i >= 0 {
				p.list = slices.Delete(p.list, i, i+1)
				if i < p.idx || p.idx >= len(p.list) && p.idx > 0 {
					p.idx--
				}
				if len(p.list) == 0 {
					p.playing = false
				}
			}
			if l.counted == s {
				l.counted = nil
			}
			if _, ok := l.store.Videos[path]; ok {
				delete(l.store.Videos, path)
				l.save()
			}
			a.resetLocalFollowing()
			a.toast = onOff(runtime.GOOS == "darwin", "已移入废纸篓", "已移入回收站")
			a.fill()
		})
	}()
}

func (a *app) setLocalFilter(f localFilter) {
	if a.lv.filter == f {
		return
	}
	a.lv.filter = f
	p := a.lv.page
	if cur := a.cur(); cur != nil && cur.local != nil {
		p = cur
	}
	a.refresh(p)
}

// pickLocalFolders asks for folders to add to 本地.
func (a *app) pickLocalFolders() {
	if a.lv.picking {
		return
	}
	a.lv.picking = true
	opts := mygo.OpenDialogOptions{Parent: a.win, Title: tl("选择本地视频文件夹"), ButtonLabel: tl("添加"), Directory: true, Multiple: true}
	go func() {
		paths, _ := mygo.Dialog.Open(opts)
		a.post(func() {
			a.lv.picking = false
			a.addLocalFolders(paths)
		})
	}()
}

func (a *app) addLocalFolders(paths []string) {
	l := &a.lv
	added := false
	for _, p := range paths {
		if abs, err := filepath.Abs(p); err == nil && !slices.Contains(l.store.Folders, abs) {
			l.store.Folders = append(l.store.Folders, abs)
			added = true
		}
	}
	if added {
		l.save()
		a.reloadLocal()
	}
}

func (a *app) removeLocalFolder(dir string) {
	l := &a.lv
	l.store.Folders = slices.DeleteFunc(slices.Clone(l.store.Folders), func(f string) bool { return f == dir })
	l.save()
	a.reloadLocal()
}

// reloadLocal reads the folders again: at once where 本地 shows, else once
// it does.
func (a *app) reloadLocal() {
	a.resetLocalFollowing()
	p := a.lv.page
	if len(a.pages) > 0 && a.cur().local != nil {
		p = a.cur()
	}
	if len(a.pages) > 0 && a.cur() == p {
		a.refresh(p)
	} else {
		a.empty(p)
	}
}

// localHeader is atop 本地's cards: what they show, flicking through them,
// and adding folders.
func (a *app) localHeader(c *ui.Context) {
	l := &a.lv
	p := a.cur()
	if p.local == nil {
		p = l.page
	}
	ui.Row(c.Key("local-head")).Height(40+barGutter).Padding(0, barGutter+16, barGutter, 24).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.ScrollHorizontal(c.Key("local-tabs")).Grow(1).Shrink(1).MinWidth(0).Gap(22).AlignItems(ui.Center).Children(func() {
			for i, name := range localShelfNames {
				f := localFilter{shelf: localShelf(i)}
				if localTab(c, "local-shelf-"+name, name, l.filter == f) {
					a.setLocalFilter(f)
				}
			}
			if len(l.store.Categories) > 0 {
				ui.Box(c).Width(1).Height(16).Background(pal.hairline)
			}
			for _, name := range l.store.Categories {
				f := localFilter{category: name}
				if localTab(c, "local-cat-"+name, name, l.filter == f) {
					a.setLocalFilter(f)
				}
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if p.local.kind == localPageRoot {
				if sel, ok := a.selectedRootGroup(a.localRootGroups()); ok {
					ui.Box(c.Key("local-active-root")).Padding(4, 12).Radius(6).
						Background(pal.accent.Alpha(0.16)).Center().Children(func() {
						ui.Text(c, tl(sel.Short)).FontSize(13).FontWeight(700).
							TextColor(pal.accent).SingleLine()
					})
				}
			}
			if p.local.kind == localPageRoot {
				cur := onOff(l.sort == localSortLatest, "最新发布", "综合排序")
				if trSelect(c.Key("local-following-sort"), &cur, []string{"综合排序", "最新发布"}).
					Width(104).Label(tl("本地排序")).Changed() {
					a.setLocalSort(onOff(cur == "最新发布", localSortLatest, localSortCombined))
				}
			}
			if ui.Button(c.Key("local-refresh"), tl("刷新")).Clicked() {
				a.refreshLocalFollowing()
				if p.local.kind == localPageFolder || p.local.kind == localPageRemote {
					a.refresh(p)
				}
			}
			if ui.Button(c.Key("local-manage"), tl("管理分类")).Clicked() {
				a.localState().manageOpen = true
			}
			if i := localFirstVideo(p.list); i >= 0 && ui.Button(c.Key("local-play"), tl("开始刷播")).Clicked() {
				a.playLocalOrExternal(p, i)
			}
			if p.local.kind != localPageRemote && ui.Button(c.Key("local-add"), tl("添加文件夹")).Disabled(l.picking).Clicked() {
				a.pickLocalFolders()
			}
			if len(l.store.Folders) > 0 && ui.Button(c.Key("local-folders"), tl("文件夹设置")).Clicked() {
				a.openModeSettings(modeDouyin)
			}
			if ui.Button(c.Key("local-openlist"), tl("管理文件夹")).Clicked() {
				a.openLocalOLDialog()
			}
		})
	})
}

func localFirstVideo(list []*slot) int {
	for i, s := range list {
		if s != nil && !isLocalFolderEntry(s.v.ID) && !isOpenListLibID(s.v.ID) && !isOpenListDirID(s.v.ID) {
			return i
		}
	}
	return -1
}

func isLocalFolderEntry(id string) bool { return isLocalFolderID(id) }

// localTab is a tab of localHeader, as 精选's.
func localTab(c *ui.Context, key, label string, on bool) bool {
	b := ui.ButtonBase(c.Key(key)).Column().Gap(5).AlignItems(ui.Center).FocusRing(false).Label(tl(label))
	b.Children(func() {
		color := pal.muted
		switch {
		case on:
			color = pal.strong
		case b.Hovered():
			color = pal.text
		}
		ui.Text(c, tl(label)).FontSize(15).FontWeight(boldWeight(onOff(on, 700, 500))).TextColor(color).SingleLine()
		bar := ui.Box(c).Width(16).Height(3).Radius(2)
		if on {
			bar.Background(pal.accent)
		}
	})
	return b.Clicked()
}

// localGrid is 本地's cards, or how to fill it while it has none.
func (a *app) localGrid(c *ui.Context, p *page) {
	l := &a.lv
	if len(p.list) == 0 {
		text := "这些文件夹里没有视频"
		switch {
		case p.local != nil && (p.local.kind == localPageCreator || p.local.kind == localPageCollection):
			text = "还没有作品"
		case p.local != nil && p.local.kind == localPageRemote:
			text = "这个网盘文件夹里没有视频"
		case p.local != nil && p.local.kind == localPageFolder:
			text = "这个文件夹里没有视频"
		case len(l.store.Folders) == 0:
			text = "把电脑里的视频文件夹加进来，像刷抖音一样刷本地视频"
		case p.fetching || !p.done:
			text = "正在读取文件夹…"
		case p.msg != "":
			text = p.msg
		case l.filter.category != "":
			text = fmt.Sprintf("这个分类里还没有视频，刷视频时按 %s 加进来", a.bound(actLocalCategory).name)
		case l.filter.shelf == localLiked:
			text = "还没有喜欢的本地视频"
		case l.filter.shelf == localSaved:
			text = "还没有收藏的本地视频"
		}
		ui.Column(c.Key("local-empty")).Grow(1).Center().Gap(14).Padding(0, barGutter, 80, 0).Children(func() {
			ui.Icon(c, iconFolder).Size(40, 40).TextColor(pal.faint)
			ui.Text(c, tl(text)).FontSize(14).TextColor(pal.muted)
			if p.local.kind == localPageRoot {
				ui.Text(c, tl("把名字以 @ 开头的文件夹加进来，就会按博主显示在这里")).FontSize(12.5).TextColor(pal.faint)
			}
			if len(l.store.Folders) == 0 && ui.Button(c.Key("local-empty-add"), tl("添加文件夹")).Disabled(l.picking).Clicked() {
				a.pickLocalFolders()
			}
		})
		return
	}
	w, _ := a.roomSize(c)
	inner := w - a.pageLeft() - 24 - barGutter - 16
	cols := max(2, int((inner+16)/(180+16)))
	rows := (len(p.list) + cols - 1) / cols
	videos, folders := 0, 0
	for _, s := range p.list {
		if isLocalFolderEntry(s.v.ID) || isOpenListLibID(s.v.ID) || isOpenListDirID(s.v.ID) {
			folders++
		} else {
			videos++
		}
	}
	footer := fmt.Sprintf("共 %d 个视频", videos)
	if folders > 0 && videos > 0 {
		footer = fmt.Sprintf("共 %d 个文件夹 · %d 个视频", folders, videos)
	} else if folders > 0 {
		footer = fmt.Sprintf("共 %d 个文件夹", folders)
	}
	p.gridList.KeepOffset = true
	a.registerBackToTopList(&p.gridList)
	ui.List(c.Key("local-grid"), &p.gridList, rows+1, func(row int) {
		if row == rows {
			ui.Row(c.Key("local-foot")).Padding(24, 0, 32, 0).Justify(ui.Center).Children(func() {
				ui.Text(c, tl(footer)).FontSize(12.5).TextColor(pal.faint)
			})
			return
		}
		ui.Row(c).Padding(0, barGutter, 26, 24).Gap(16).AlignItems(ui.Start).Children(func() {
			for j := range cols {
				if i := row*cols + j; i < len(p.list) {
					a.localMediaCard(c.Key(fmt.Sprint(i)), p, i, p.list[i]).Grow(1).Basis(0).MinWidth(0)
				} else {
					ui.Box(c).Grow(1).Basis(0).MinWidth(0)
				}
			}
		})
	}).Grow(1).Padding(4, 0, 0, 0)
}

// localCoverFiles is how many cards' pictures stay on disk, some 50 KB each.
const localCoverFiles = 1000

// localCoverKey names the picture of v's file as it is now: a changed file
// has another.
func localCoverKey(v dy.Video) string {
	return fmt.Sprintf("%s|%d|%d", v.ID, v.Size, v.Created.UnixNano())
}

// cover is the picture of the video at path: the one saved beside it under
// its name, as downloads save their covers, else one the system makes of it.
func (l *localVideos) cover(path string) ([]byte, error) {
	for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp"} {
		side := videoSidecarBase(path) + ext
		if info, err := os.Stat(side); err != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
			continue
		}
		if raw, err := os.ReadFile(side); err == nil {
			if _, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil {
				return raw, nil
			}
		}
	}
	if l.frame != nil {
		return l.frame(path, coverEdge)
	}
	return media.FileThumbnail(path, coverEdge)
}

// localCover is the picture of v's card, nil while it has none. Only a card
// on screen asks, and none is made while a video plays in a window beside:
// it would share its decoder.
func (a *app) localCover(v dy.Video) *ui.Bitmap {
	im, key := a.lv.covers, localCoverKey(v)
	if a.awake != nil && (im == nil || im.m[key] == nil) {
		return nil
	}
	return im.getKeyed(key, localVideoPath(v), coverEdge)
}

// localCardTints color a card by its folder, under its cover.
var localCardTints = [...][2]ui.Color{
	{ui.Hex("#3a4a6b"), ui.Hex("#1d2538")},
	{ui.Hex("#5b3a6b"), ui.Hex("#2b1d38")},
	{ui.Hex("#6b4a3a"), ui.Hex("#382419")},
	{ui.Hex("#2f5d55"), ui.Hex("#17302c")},
	{ui.Hex("#6b3a48"), ui.Hex("#381d25")},
	{ui.Hex("#4f5a2f"), ui.Hex("#292f17")},
}

func localTint(dir string) [2]ui.Color {
	h := fnv.New32a()
	h.Write([]byte(dir))
	return localCardTints[h.Sum32()%uint32(len(localCardTints))]
}

// localCard is a video of 本地's grid: its cover, else its folder's color,
// how often it played, and whether it is liked or saved. A click flicks
// through the list from it.
func (a *app) localCard(c *ui.Context, p *page, i int, s *slot) ui.Element {
	path := localVideoPath(s.v)
	dir := filepath.Base(filepath.Dir(path))
	st := a.lv.store.Videos[path]
	b := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Justify(ui.Start).Gap(8).FocusRing(false).Label(tl(s.v.Desc))
	b.Children(func() {
		tint := localTint(filepath.Dir(path))
		ui.Box(c).AspectRatio(portraitCovers.ratio()).Radius(10).Clip().Gradient(tint[0], tint[1], 160).Children(func() {
			if bmp := a.localCover(s.v); bmp != nil {
				ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Transition(coverFadeFor(bmp))
			}
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Children(func() {
				ui.Icon(c, iconPlay).Size(30, 30).TextColor(white).Opacity(onOff[float32](b.Hovered(), 0.95, 0.6))
			})
			ui.Text(c, tl(strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), ".")))).Absolute().Top(8).Left(10).
				FontSize(11).FontWeight(boldWeight(700)).TextColor(ui.RGBA(255, 255, 255, 0.7)).TextShadow(0, 1, 2, ui.RGBA(0, 0, 0, 0.4))
			ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Padding(18, 10, 7, 10).Gap(6).AlignItems(ui.Center).
				Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.55), 180).Children(func() {
				ui.Text(c, tl(fmt.Sprintf("播放 %d 次", st.Plays))).FontSize(12).FontWeight(500).TextColor(white).Grow(1)
				if st.Liked {
					ui.Icon(c, iconHeartFill).Size(13, 13).TextColor(vid.accent)
				}
				if st.Saved {
					ui.Icon(c, iconStar).Size(13, 13).TextColor(starColor)
				}
			})
		})
		ui.Text(c, tl(s.v.Desc)).FontSize(14).TextColor(onOff(b.Hovered(), pal.strong, pal.text)).MaxLines(2)
		if len(st.Categories) > 0 {
			dir += " · " + strings.Join(st.Categories, "、")
		}
		ui.Text(c, tl(dir)).FontSize(12).TextColor(pal.faint).SingleLine()
	})
	if b.Clicked() {
		a.localPlayVideo(p, i)
	}
	return b
}

// localCaption is over a local video in place of 抖音's: its name, its
// folder and how often it played.
func (a *app) localCaption(c *ui.Context, s *slot, stageH, alpha float32, active bool) bool {
	if alpha <= 0.01 && !active {
		return false
	}
	path := localVideoPath(s.v)
	col := ui.Column(c.Key("caption")).Absolute().Left(0).Right(0).Bottom(0).Padding(64, 96, 44+18+6, 18).Gap(6).
		Opacity(alpha).Translate(0, (1-alpha)*8).Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.55), 180)
	if !active {
		col.PassThrough()
	}
	shadow := ui.RGBA(0, 0, 0, 0.4)
	st := a.lv.store.Videos[path]
	hovered := false
	col.Children(func() {
		if recs := a.localVideoRecommenders(localVideoPath(s.v)); len(recs) > 0 {
			a.friendRecommendPill(c, a.cur(), recs, &hovered)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if w, ok := a.localWorkOf(s.v.ID); ok && w.CreatorName != "" {
				nb := ui.ButtonBase(c.Key("local-caption-creator")).Row().Gap(8).AlignItems(ui.Center).
					FocusRing(false).Cursor(ui.CursorPointer).Label(tl("@" + w.CreatorName))
				nb.Children(func() {
					ui.Text(c, tl("@"+w.CreatorName)).FontSize(16).FontWeight(700).TextColor(white).
						TextShadow(0, 1, 2, shadow).SingleLine().Shrink(1).MinWidth(0)
				})
				if nb.Clicked() {
					a.openLocalCreator(w.CreatorID)
				}
			} else {
				ui.Icon(c, iconFolder).Size(15, 15).TextColor(white)
				ui.Text(c, tl(a.localVideoLocation(s.v))).FontSize(16).FontWeight(700).TextColor(white).TextShadow(0, 1, 2, shadow).SingleLine().Shrink(1).MinWidth(0)
			}
			ui.Text(c, tl(fmt.Sprintf("· 播放 %d 次", st.Plays))).FontSize(12.5).TextColor(ui.RGBA(255, 255, 255, 0.6))
		})
		if len(st.Categories) > 0 {
			ui.Row(c).Gap(6).Children(func() {
				for _, name := range st.Categories {
					ui.Row(c.Key("cat:" + name)).Height(22).PaddingX(8).Radius(6).AlignItems(ui.Center).Background(ui.RGBA(255, 255, 255, 0.16)).Children(func() {
						ui.Text(c, tl(name)).FontSize(12).FontWeight(500).TextColor(white).SingleLine()
					})
				}
			})
		}
		if canRenameLocalVideo(s.v) {
			u := a.localState()
			key := localVideoPath(s.v)
			fileBase := filepath.Base(key)
			if u.renameKey == key {
				ui.Row(c.Key("local-caption-rename-row")).Gap(6).AlignItems(ui.Center).Children(func() {
					in := ui.TextInputBase(c.Key("local-caption-rename"), &u.renameDraft).Bind(&u.renameBox).AutoFocus().
						Grow(1).Height(32).PaddingX(8).Radius(6).Background(ui.RGBA(0, 0, 0, 0.55)).
						TextColor(white).Label(tl("文件名")).Placeholder(tl("新的文件名"))
					if in.Submitted() {
						a.commitLocalCaptionRename(s)
					}
					if ui.Button(c.Key("local-caption-rename-save"), tl("保存")).Clicked() {
						a.commitLocalCaptionRename(s)
					}
					if ui.Button(c.Key("local-caption-rename-cancel"), tl("取消")).Clicked() {
						u.renameKey, u.renameDraft = "", ""
					}
				})
			} else {
				nb := ui.ButtonBase(c.Key("local-caption-filename")).Row().Gap(6).AlignItems(ui.Center).
					FocusRing(false).Cursor(ui.CursorPointer).Label(tl(fileBase)).Tooltip(tl("点击重命名文件"))
				nb.Children(func() {
					t := ui.Text(c, tl(fileBase)).FontSize(14).TextColor(ui.RGBA(255, 255, 255, 0.88)).
						TextShadow(0, 1, 2, shadow).SingleLine().Shrink(1).MinWidth(0)
					if nb.Hovered() {
						t.Underline()
					}
				})
				if nb.Clicked() {
					u.renameKey, u.renameDraft = key, fileBase
					u.renameBox = ui.Handle{}
				}
			}
		} else {
			desc := s.v.Desc
			if isLocalVideo(s.v) {
				desc = localVideoFileName(s.v)
			}
			a.captionDesc(c, a.cur(), s, desc, true, stageH, &hovered)
		}
	})
	return hovered || col.Hovered()
}

// localRail is the rail beside a local video, as Douyin's: 喜欢, 评论, 收藏,
// 分享, 听抖音 and 更多, with its own stable counts and persisted like/save.
func (a *app) localRail(c *ui.Context, s *slot, icon, gap, alpha float32, active bool) bool {
	u := a.localState()
	if !s.localStatsSeeded || s.v.Likes == 0 {
		likes, comments, collects, shares := localRailCounts(s.v.ID)
		s.v.Likes = likes + onOff(s.v.Liked, 1, 0)
		s.v.Collects = collects + onOff(s.v.Saved, 1, 0)
		s.v.Comments, s.v.Shares = comments, shares
		s.v.Recommenders = a.localVideoRecommenders(localVideoPath(s.v))
		s.localStatsSeeded = true
	}
	col := ui.Column(c.Key("rail")).Absolute().Right(14).Bottom(64).Gap(gap).AlignItems(ui.Center).Opacity(alpha)
	if !active && alpha <= 0.01 {
		col.PassThrough()
	}
	col.Children(func() {
		avatarSize := icon + 16
		w, hasWork := a.localWorkOf(s.v.ID)
		cr, hasCreator := a.localCreatorByID(w.CreatorID)
		canFollow := hasWork && hasCreator
		author := ui.Box(c.Key("author-wrap")).Size(avatarSize, avatarSize+onOff(canFollow, float32(10), float32(0))).Margin(0, 0, 2, 0)
		author.Children(func() {
			if hasCreator {
				ab := ui.ButtonBase(c.Key("avatar")).Absolute().Top(0).Left(0).FocusRing(false).
					Label(tl("TA的作品")).Radius(999).Border(2, white)
				ab.Children(func() { a.avatar(c, vid, cr.Avatar, cr.Name, avatarSize) })
				if ab.Clicked() {
					a.toggleLocalWorksPanel(cr.ID)
				}
			}
			if !canFollow || a.localIsFollowed(w.CreatorID) {
				return
			}
			const badge = float32(22)
			fb := ui.ButtonBase(c.Key("local-follow:"+w.CreatorID)).Absolute().Bottom(0).Left((avatarSize - badge) / 2).
				Size(badge, badge).Radius(badge / 2).Center().FocusRing(false).Label(tl("关注作者")).
				Background(vid.accent).Border(1.5, white)
			fb.Children(func() { ui.Icon(c, iconPlus).Size(12, 12).TextColor(white) })
			if fb.Clicked() {
				a.localToggleFollow(w.CreatorID)
				a.toast = "已关注"
			}
		})
		action := func(key string, ic *ui.SVG, label, text string, color ui.Color) ui.Element {
			return railAction(c, key, ic, icon, label, text, color)
		}
		if action("like", iconHeartFill, onOff(s.v.Liked, "取消喜欢", "喜欢"), count(s.v.Likes), onOff(s.v.Liked, vid.accent, white)).Clicked() {
			a.like(s)
		}
		if action("comments", iconComment, "评论", count(s.v.Comments), white).Clicked() {
			u.localInfoOpen = !u.localInfoOpen
			if u.localInfoOpen {
				a.lv.panel.open = false
				u.biliInfoKey = ""
			}
		}
		collectBtn := action("collects", iconStar, onOff(s.v.Saved, "取消收藏", "收藏"), count(s.v.Collects), onOff(s.v.Saved, starColor, white))
		if collectBtn.Clicked() {
			a.lv.favChoices = nil
			u.favOpen, u.favNewOpen, u.favDraft = true, false, ""
		}
		if a.isLocalTabActive() {
			a.localFavPicker(c, collectBtn, s)
		}
		if action("share", iconShare, "分享", count(s.v.Shares), white).Clicked() {
			if path := strings.TrimSpace(localVideoPath(s.v)); path != "" {
				copyText(path)
				a.toast = "已复制视频路径"
			}
		}
		action("listen", iconHeadphones, "听抖音", "听抖音", white)
		// Separate anchor IDs keep 更多 and 分类 popovers from sharing a key
		// while one is exiting and the other is entering.
		moreAnchor := ui.Box(c.Key("more-anchor"))
		moreAnchor.Children(func() {
			more := action("more", iconMore, "本地更多", "", white)
			if more.Clicked() {
				u.moreOpen = !u.moreOpen
			}
			a.localMoreMenu(c, moreAnchor, s)
			a.localCategoryMenu(c, more, s)
		})
	})
	return col.Hovered()
}

func (a *app) localMoreMenu(c *ui.Context, anchor ui.Element, s *slot) {
	l := &a.lv
	u := a.localState()
	if !u.moreOpen {
		return
	}
	now := c.Now()
	onAnchor := anchor.Hovered()
	panel := ui.PopoverBase(c.Key("local-more-menu"), anchor, &u.moreOpen, func(panel ui.Element) {
		panel.AttachTo(anchor, ui.AnchorStart, ui.AnchorEnd).Margin(0, 8, 0, 0).
			Width(200).Padding(5).Gap(1).Radius(12).Background(ui.Hex("#2b2b2e")).
			Border(0.5, ui.RGBA(255, 255, 255, 0.14)).Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.35)).
			Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label(tl("更多")).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.96}, Exit: &ui.Motion{Scale: 0.98}})
		if a.isLocalTabActive() && localVideoPath(s.v) != "" {
			recommended := a.localRecommended(localVideoPath(s.v))
			if menuItem(c, onOff(recommended, iconCheck, iconSpark), onOff(recommended, "取消推荐", "推荐给朋友")).Clicked() {
				u.moreOpen = false
				key := localVideoPath(s.v)
				want := !a.localRecommended(key)
				a.localSetRecommended(key, want)
				s.v.Recommended = want
				s.v.Recommenders = a.localVideoRecommenders(key)
				a.toast = onOff(want, "已推荐给朋友", "已取消推荐")
			}
		}
		in := len(l.store.Videos[localVideoPath(s.v)].Categories) > 0
		if menuItem(c, iconTag, onOff(in, "设置分类", "分类")).Clicked() {
			u.moreOpen = false
			u.catOpen = true
		}
		if menuItem(c, iconTrash, onOff(runtime.GOOS == "darwin", "移入废纸篓", "移入回收站")).Clicked() {
			u.moreOpen = false
			a.askTrashLocal(s)
		}
		if menuItem(c, iconGrid, "全部视频").Clicked() {
			u.moreOpen = false
			a.back()
		}
	})
	if !u.moreOpen || onAnchor || panel.Hovered() {
		u.moreUntil = time.Time{}
	} else if u.moreUntil.IsZero() {
		u.moreUntil = now.Add(240 * time.Millisecond)
		c.After(u.moreUntil.Sub(now))
	} else if wait := u.moreUntil.Sub(now); wait > 0 {
		c.After(wait)
	} else {
		u.moreOpen = false
		c.Invalidate()
	}
}

var (
	iconTag   = strokeIcon(`<path d="M12.6 2.6A2 2 0 0 0 11.2 2H4a2 2 0 0 0-2 2v7.2a2 2 0 0 0 .6 1.4l8.7 8.7a2.4 2.4 0 0 0 3.4 0l6.6-6.6a2.4 2.4 0 0 0 0-3.4z"/><circle cx="7.5" cy="7.5" r="1.2"/>`)
	iconTrash = strokeIcon(`<path d="M3 6h18"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>`)
)

// localCategoryMenu is beside the rail's 分类: each category, ticked where
// s's video is in it, the first nine also by their digit; and a field to
// make one with the video in it. It stays open from one video to the next,
// so that a list is sorted flicking through it.
func (a *app) localCategoryMenu(c *ui.Context, anchor ui.Element, s *slot) {
	l := &a.lv
	u := a.localState()
	if !u.catOpen {
		return
	}
	in := l.store.Videos[localVideoPath(s.v)].Categories
	if !c.Focused(u.catBox) {
		for i, name := range l.store.Categories[:min(9, len(l.store.Categories))] {
			c.OnShortcut(0, ui.Key1+ui.Key(i), func() { a.toggleLocalCategory(s, name) })
		}
	}
	ui.PopoverBase(c.Key("local-categories"), anchor, &u.catOpen, func(panel ui.Element) {
		panel.AttachTo(anchor, ui.AnchorStart, ui.AnchorEnd).Margin(0, 8, 0, 0).
			Width(260).Padding(12).Gap(6).Radius(12).Background(vid.popover).
			Border(1, vid.hairline).Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.35)).
			Role(ui.RoleDialog).Label(tl("设置分类"))
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tl("放进分类")).Grow(1).FontSize(14).FontWeight(boldWeight(600)).TextColor(vid.text)
			if menuItem(c, iconSettings, "管理").Clicked() {
				u.catOpen, u.manageOpen = false, true
			}
		})
		if len(l.store.Categories) == 0 {
			ui.Text(c, tl("还没有分类，在下面新建一个")).FontSize(12.5).TextColor(vid.muted)
		}
		for i, name := range l.store.Categories {
			checked := slices.Contains(in, name)
			row := ui.CheckboxBase(c.Key("local-cat:"+name), &checked).Label(tl(name)).Height(34).PaddingX(8).Gap(8).Radius(7).AlignItems(ui.Center)
			row.Background(onOff(row.Hovered() || row.FocusVisible(), vid.press, vid.raised)).Children(func() {
				ui.Text(c, tl(onOff(i < 9, fmt.Sprint(i+1), ""))).FontSize(11.5).FontWeight(boldWeight(600)).TextColor(vid.muted).Width(12)
				ui.Text(c, tl(name)).FontSize(13).TextColor(vid.text).SingleLine().Grow(1).Shrink(1).MinWidth(0)
				ink := onOff(checked, vid.accent, vid.muted)
				ui.Box(c).Size(17, 17).Radius(4).Center().Border(1, ink).Background(onOff(checked, ink, ui.Transparent)).Children(func() {
					if checked {
						ui.Icon(c, iconCheck).Size(12, 12).TextColor(white)
					}
				})
			})
			if row.Changed() {
				a.toggleLocalCategory(s, name)
			}
		}
		ui.Row(c).Height(32).PaddingX(8).Radius(7).AlignItems(ui.Center).Background(vid.raised).Children(func() {
			in := ui.TextInputBase(c.Key("local-cat-new"), &u.catName).Bind(&u.catBox).Grow(1).FontSize(13).
				Placeholder(tl("新建分类，回车放进去")).Label(tl("新建分类"))
			if in.Submitted() {
				if name := l.cleanCategory(u.catName, ""); name != "" && a.addLocalCategory(name) {
					a.toggleLocalCategory(s, name)
					u.catName = ""
					anchor.Focus() // the digits and ↑/↓ go on sorting
				} else {
					a.toast = "分类名不能为空，也不能和已有的重复"
				}
			}
		})
	})
}

// localDialogs are 本地's: asking before a file goes to the trash, and
// 管理分类.
func (a *app) localDialogs(c *ui.Context) {
	l := &a.lv
	u := a.localState()
	w, h := c.Size()
	if s := l.confirm; s != nil {
		open := true
		title := onOff(runtime.GOOS == "darwin", "把这个视频移入废纸篓？", "把这个视频移入回收站？")
		ui.DialogBase(c.Key("local-trash"), &open, func(back, panel ui.Element) {
			back.Background(ui.RGBA(0, 0, 0, 0.5))
			panel.Width(min(440, w-32)).Radius(16).Padding(20).Gap(10).Background(pal.popover).Label(tl(title))
			ui.Text(c, tl(title)).FontSize(17).FontWeight(boldWeight(700)).TextColor(pal.strong)
			ui.Text(c, tl(filepath.Base(localVideoPath(s.v)))).FontSize(13.5).TextColor(pal.text).MaxLines(3)
			ui.Text(c, tl(onOff(runtime.GOOS == "darwin", "可以在废纸篓里恢复。再按一次删除快捷键也会移入。", "可以在回收站里恢复。再按一次删除快捷键也会移入。"))).FontSize(12.5).TextColor(pal.muted)
			ui.Row(c).Gap(8).Justify(ui.End).Margin(8, 0, 0, 0).Children(func() {
				if ui.Button(c.Key("local-trash-cancel"), tl("取消")).Clicked() {
					l.confirm = nil
				}
				if ui.Button(c.Key("local-trash-ok"), tl(onOff(runtime.GOOS == "darwin", "移入废纸篓", "移入回收站"))).Clicked() {
					a.trashLocal(s)
				}
			})
			for _, k := range a.bound(actLocalTrash).combos {
				c.OnShortcut(k.mods, k.key, func() { a.trashLocal(s) })
			}
		})
		if !open {
			l.confirm = nil
		}
	}
	a.localOpenListDialog(c)
	if !u.manageOpen {
		u.drafts = nil
		return
	}
	if len(u.drafts) != len(l.store.Categories) {
		u.drafts = slices.Clone(l.store.Categories)
	}
	counts := map[string]int{}
	for _, st := range l.store.Videos {
		for _, name := range st.Categories {
			counts[name]++
		}
	}
	ui.DialogBase(c.Key("local-manage"), &u.manageOpen, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(min(480, w-32)).MaxHeight(h - 32).Radius(16).Padding(20).Gap(10).Background(pal.popover).Label(tl("管理分类"))
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("管理分类")).FontSize(17).FontWeight(boldWeight(700)).TextColor(pal.strong).Grow(1)
			if iconButton(c.Key("local-manage-close"), iconClose, 16, pal.muted, "关闭").Clicked() {
				u.manageOpen = false
			}
		})
		if len(l.store.Categories) == 0 {
			ui.Text(c, tl("还没有分类")).FontSize(13).TextColor(pal.muted)
		}
		field := func(key string, text *string, placeholder string) ui.Element {
			return ui.TextInput(c.Key(key), text).Grow(1).Height(32).Placeholder(tl(placeholder)).Label(tl(placeholder))
		}
		cats, drafts := l.store.Categories, u.drafts
		ui.Scroll(c.Key("local-manage-list")).Shrink(1).MinHeight(0).Gap(8).Children(func() {
			for i, name := range cats {
				ui.Row(c.Key(fmt.Sprint("cat", i))).Gap(8).AlignItems(ui.Center).Children(func() {
					in := field("local-rename", &drafts[i], "分类名称")
					ui.Text(c, tl(fmt.Sprintf("%d 个视频", counts[name]))).FontSize(12).TextColor(pal.faint).Width(64)
					rename := ui.Button(c.Key("local-rename-ok"), tl("改名")).Disabled(drafts[i] == name).Clicked()
					if (rename || in.Submitted()) && drafts[i] != name && !a.renameLocalCategory(name, drafts[i]) {
						a.toast = "分类名不能为空，也不能和已有的重复"
						drafts[i] = name
					}
					if ui.Button(c.Key("local-delete"), tl("删除")).Label(tl("删除分类「" + name + "」")).Clicked() {
						a.deleteLocalCategory(name)
						u.drafts = nil
					}
				})
			}
		})
		ui.Row(c.Key("local-new")).Gap(8).AlignItems(ui.Center).Margin(6, 0, 0, 0).Children(func() {
			in := field("local-new-name", &l.newName, "新分类名称")
			if ui.Button(c.Key("local-new-ok"), tl("新建")).Clicked() || in.Submitted() {
				if a.addLocalCategory(l.newName) {
					l.newName, l.drafts = "", nil
				} else {
					a.toast = "分类名不能为空，也不能和已有的重复"
				}
			}
		})
	})
}

// localFileServer serves 本地's files to AVFoundation on macOS over
// 127.0.0.1, as the proxy takes them: it remuxes the .mkv, .webm and .flv
// AVPlayer cannot open, from http alone. Each path is reachable at a token
// made of it and a secret of this run. Elsewhere the players open a path.
type localFileServer struct {
	once   sync.Once
	addr   string
	secret [32]byte
	mu     sync.Mutex
	paths  map[string]string // by token
}

func (f *localFileServer) playURL(path string) string {
	if runtime.GOOS != "darwin" {
		return path
	}
	return f.httpPlayURL(path)
}

// httpPlayURL always serves the file through the loopback HTTP server, so
// players that only accept http/https (B站 player, mpv handoff) work on Windows
// too. http.ServeContent supports Range requests.
func (f *localFileServer) httpPlayURL(path string) string {
	f.once.Do(f.start)
	if f.addr == "" {
		return (&url.URL{Scheme: "file", Path: path}).String()
	}
	sum := sha256.Sum256(append(f.secret[:], path...))
	token := hex.EncodeToString(sum[:16])
	f.mu.Lock()
	f.paths[token] = path
	f.mu.Unlock()
	return "http://" + f.addr + "/" + token + "/" + url.PathEscape(filepath.Base(path))
}

func (f *localFileServer) start() {
	if _, err := rand.Read(f.secret[:]); err != nil {
		log.Printf("local: %v", err)
		return
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Printf("local: %v", err)
		return
	}
	f.paths, f.addr = map[string]string{}, ln.Addr().String()
	go func() { _ = http.Serve(ln, f) }()
}

func (f *localFileServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	f.mu.Lock()
	path, ok := f.paths[token]
	f.mu.Unlock()
	if !ok || r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, filepath.Base(path), info.ModTime(), file)
}
