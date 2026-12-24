package app

import (
	"fmt"
	mrand "math/rand/v2"
	"slices"
	"sort"
	"strings"
	"time"

	"douyin/internal/dy"
	"douyin/internal/bili"
	"github.com/egoist/mygo/ui"
)

type localSurfaceKind uint8

const (
	localSurfaceNone localSurfaceKind = iota
	localSurfaceDy
	localSurfaceBili
)

const localDefaultFavFolder = "default"

// localUIState holds every piece of UI state private to a MyDyLocal / MyBiLocal
// tab: popovers, recommendation feedback, and local page selection. Online tabs
// have nil localUI and never read or write any of it.
type localUIState struct {
	favOpen, favNewOpen bool
	favKey, favDraft    string
	favChoices          []localFavChoice
	favUntil            time.Time
	favHoverUntil       time.Time
	favHoverUsed        bool
	moreOpen            bool
	moreUntil           time.Time
	catOpen             bool
	catName             string
	catBox              ui.Handle
	manageOpen          bool
	drafts              []string
	recommended         map[string]bool // local 推荐给朋友, never a.videoFeedback
	recommender         string          // local identity, never a.me
	biliTab             string          // MyBiLocal page
	biliDynMid          int             // MyBiLocal 动态 filter
	biliDynAll          bool            // MyBiLocal 动态 综合/视频
	biliGridCount       map[string]int  // MyBiLocal per-page preload count
	biliGridLoading     map[string]bool // guard so pages load one at a time
	biliLists           map[string]*biliVideoList // persistent grid scroll state per page
	biliHomeOrder       []dy.Video      // shuffled 首页 order for this session
	biliHomeRoot        string          // root group whose videos biliHomeOrder holds
	biliFavFolder       string          // MyBiLocal 收藏夹 selection
	biliFavOpen         bool            // local favorite-folder dialog (player star)
	biliFavKey          string
	biliFavNew          bool
	biliFavDraft        string
	biliFavChoices      []localFavChoice
	biliSpace           *localBiliSpace // MyBiLocal UP space
	biliInfoKey         string
	biliInfoDraft       string
	biliInfoBox         ui.Handle
	videoInfos          map[string]*localVideoInfo
	renameKey           string
	renameDraft         string
	renameBox           ui.Handle
	localInfoOpen       bool // MyDyLocal player's B站-style video info panel
	}

func newLocalUIState() *localUIState {
	return &localUIState{
		recommended: make(map[string]bool),
		recommender: "我",
		biliGridCount: make(map[string]int),
		biliGridLoading: make(map[string]bool),
		biliLists: make(map[string]*biliVideoList),
		videoInfos: make(map[string]*localVideoInfo),
		biliTab:     "home",
		biliDynAll:  true,
	}
}

// localState returns the private UI state of the active local tab.
func (a *app) localState() *localUIState {
	if a.localSurface == localSurfaceNone {
		if a.localClassicUI == nil {
			a.localClassicUI = newLocalUIState()
		}
		return a.localClassicUI
	}
	if a.localUI == nil {
		a.localUI = newLocalUIState()
	}
	return a.localUI
}

func (a *app) isLocalTabActive() bool {
	return a.localSurface != localSurfaceNone && a.localUI != nil
}

// enterLocalSurface opens (or activates) a dedicated browser tab for
// MyDyLocal / MyBiLocal. It never mutates the online tab's pages, mine,
// biliApp, videoFeedback, collectFolders or account state.
func (a *app) enterLocalSurface(k localSurfaceKind) {
	if k == localSurfaceNone {
		return
	}
	m := modeDouyin
	if k == localSurfaceBili {
		m = modeBiLocal
	} else {
		m = modeDyLocal
	}
	if !a.browser.on {
		// Classic single-surface mode keeps the old local behavior.
		if a.localSurface == localSurfaceNone {
			a.onlineDyMine = a.mine
		}
		a.mode = m
		a.localSurface = k
		a.localState()
		if k == localSurfaceDy {
			a.initLocalMine()
		}
		if a.lv.page != nil {
			a.root(a.lv.page)
		}
		return
	}
	for _, t := range a.browser.tabs {
		if t.localSurface == k && t.localHome {
			a.activateBrowserTab(t.id)
			return
		}
	}
	t := a.openModeBrowserTab(m, false)
	t.localSurface = k
	t.localOrigin, t.localHome = true, true
	t.localUI = newLocalUIState()
	a.localSurface = k
	a.localUI = t.localUI
	if k == localSurfaceDy {
		t.short = newLocalDySession(a)
	} else {
		t.bili = newLocalBiliSession(a)
	}
	a.browserInstallTabPointers(t)
	if k == localSurfaceDy {
		a.initLocalMine()
	}
	if a.lv.page != nil {
		a.root(a.lv.page)
	}
	a.redraw()
}

// enterLocalSurfaceInCurrentTab is used by the 本地 dock entry: it keeps the
// current tab but gives it a fresh private local session, so online state is
// never shared with MyDyLocal / MyBiLocal.
func (a *app) enterLocalSurfaceInCurrentTab(k localSurfaceKind) {
	if k == localSurfaceNone {
		return
	}
	m := modeDyLocal
	if k == localSurfaceBili {
		m = modeBiLocal
	}
	if !a.browser.on {
		a.enterLocalSurface(k)
		return
	}
	if t := a.browserActiveTab(); t != nil {
		t.mode = m
		t.localSurface = k
		t.localOrigin, t.localHome = true, true
		t.localUI = newLocalUIState()
		if k == localSurfaceDy {
			t.short = newLocalDySession(a)
		} else {
			t.bili = newLocalBiliSession(a)
		}
	}
	a.localSurface, a.localUI = k, nil
	a.mode = m
	if t := a.browserActiveTab(); t != nil {
		a.localUI = t.localUI
		a.browserInstallTabPointers(t)
	}
	if k == localSurfaceDy {
		a.initLocalMine()
	}
	if a.lv.page != nil {
		a.root(a.lv.page)
	}
	a.redraw()
}

// exitLocalSurface activates an online tab, leaving the local tab's entire
// session intact for when the user comes back.
func (a *app) exitLocalSurface() {
	if a.localSurface == localSurfaceNone {
		return
	}
	if !a.browser.on {
		a.localSurface = localSurfaceNone
		if a.onlineDyMine != nil {
			a.mine = a.onlineDyMine
			a.onlineDyMine = nil
		}
		return
	}
	want := modeDouyin
	if a.localSurface == localSurfaceBili {
		want = modeBili
	}
	cur := a.browserActiveTab()
	for _, t := range a.browser.tabs {
		if t != cur && t.localSurface == localSurfaceNone && t.mode == want {
			a.activateBrowserTab(t.id)
			return
		}
	}
	t := a.openModeBrowserTab(want, false)
	t.localSurface = localSurfaceNone
	t.localUI = nil
	a.localSurface = localSurfaceNone
	a.localUI = nil
	a.redraw()
}

func newLocalDySession(a *app) *shortTabSession {
	s := &shortTabSession{mode: modeDyLocal, stacks: map[*page][]*page{}, tabPages: map[int]*page{}}
	s.pages = []*page{a.lv.page}
	s.mine = a.newLocalMineMap()
	return s
}

func newLocalBiliSession(a *app) *biliApp {
	b := newBiliApp(bili.Config{})
	b.root = biliRootLocal
	b.signedIn = false
	b.img = newImages(a.fetchImage, a.post)
	b.img.failed = a.imageFailed
	b.img.keep, b.img.budget = biliPictureKeep, biliPictureBudget
	b.img.cacheDir = programTempThumbDir()
	b.img.releasePixels = a.win != nil
	return b
}

// initLocalMine builds MyDyLocal's own 喜欢 / 收藏 / 推荐 pages inside the
// local tab's private shortTabSession (a.mine), never touching online a.mine.
func (a *app) newLocalMineMap() map[string]*page {
	list := func(title string, from func() dy.Pager[dy.Video]) *page {
		return &page{title: title, next: from(), grid: true, restart: from, covers: portraitCovers}
	}
	return map[string]*page{
		"喜欢": list("喜欢", func() dy.Pager[dy.Video] { return oneShotLocalPager(a.localFilterVideos("喜欢")) }),
		"收藏": list("收藏", func() dy.Pager[dy.Video] { return oneShotLocalPager(a.localFilterVideos("收藏")) }),
		"推荐": list("推荐", func() dy.Pager[dy.Video] { return oneShotLocalPager(a.localFilterVideos("推荐")) }),
	}
}

func (a *app) initLocalMine() {
	mine := a.newLocalMineMap()
	if a.browser.on {
		if a.isLocalTabActive() {
			a.mine = mine
		}
		return
	}
	a.localClassicMine = mine
	a.mine = mine
}

// refreshLocalMine reloads MyDyLocal's 喜欢 / 收藏 / 推荐 pages after local
// state changes, without ever touching any online page.
func (a *app) refreshLocalMine() {
	if a.mode != modeDyLocal || !a.isLocalTabActive() {
		return
	}
	mine := a.mine
	if !a.browser.on {
		mine = a.localClassicMine
	}
	for kind, p := range mine {
		if p == nil {
			continue
		}
		kind, p := kind, p
		from := func() dy.Pager[dy.Video] {
			if kind == "收藏" && p.localFav != "" && p.localFav != "__all__" {
				return oneShotLocalPager(a.localFolderVideos(p.localFav))
			}
			return oneShotLocalPager(a.localFilterVideos(kind))
		}
		p.restart = from
		p.next = from()
		if a.cur() == p {
			a.refresh(p)
		} else {
			a.empty(p)
			delete(a.stacks, p)
		}
	}
}

// openLocalMine refreshes and opens one of MyDyLocal's 喜欢 / 收藏 / 推荐 pages.
func (a *app) openLocalMine(kind string) {
	a.refreshLocalMine()
	a.showMine(kind)
}

func (a *app) localSurfaceTitle() string {
	switch a.localSurface {
	case localSurfaceDy:
		return "MyDyLocal"
	case localSurfaceBili:
		return "MyBiLocal"
	}
	return ""
}

// localFavFolders returns the local favorite folders, with a default folder
// when the user has not created one yet.
func (a *app) localFavFolders() []localFavFolder {
	fs := slices.Clone(a.lv.store.FavFolders)
	if len(fs) == 0 {
		return []localFavFolder{{ID: localDefaultFavFolder, Name: "默认收藏夹"}}
	}
	return fs
}

func (a *app) localFavFolderName(id string) string {
	for _, f := range a.lv.store.FavFolders {
		if f.ID == id {
			return f.Name
		}
	}
	if id == localDefaultFavFolder || id == "" {
		return "默认收藏夹"
	}
	return id
}

func (a *app) localAddFavFolder(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	for _, f := range a.lv.store.FavFolders {
		if f.Name == name {
			return f.ID
		}
	}
	id := fmt.Sprintf("fav-%d", len(a.lv.store.FavFolders)+1)
	for _, f := range a.lv.store.FavFolders {
		if f.ID == id {
			id += "-x"
		}
	}
	a.lv.store.FavFolders = append(a.lv.store.FavFolders, localFavFolder{ID: id, Name: name})
	a.lv.save()
	return id
}

func (a *app) localRemoveFavFolder(id string) {
	a.lv.store.FavFolders = slices.DeleteFunc(slices.Clone(a.lv.store.FavFolders), func(f localFavFolder) bool { return f.ID == id })
	for k, st := range a.lv.store.Videos {
		st.Folders = slices.DeleteFunc(slices.Clone(st.Folders), func(f string) bool { return f == id })
		st.Saved = len(st.Folders) > 0
		a.lv.store.Videos[k] = st
	}
	a.lv.save()
}

func (a *app) localRenameFavFolder(id, name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	for i := range a.lv.store.FavFolders {
		if a.lv.store.FavFolders[i].ID == id {
			a.lv.store.FavFolders[i].Name = name
			a.lv.save()
			return
		}
	}
}

func (a *app) localVideoFolders(key string) []string {
	st := a.lv.store.Videos[key]
	if len(st.Folders) > 0 {
		return st.Folders
	}
	if st.Saved {
		return []string{localDefaultFavFolder}
	}
	return nil
}

func (a *app) localSetVideoFolders(key string, ids []string) {
	if key == "" {
		return
	}
	st := a.lv.store.Videos[key]
	st.Folders = slices.Clone(ids)
	st.Saved = len(st.Folders) > 0
	a.lv.put(key, st)
	if p := a.cur(); p != nil && p.playing && p.idx >= 0 && p.idx < len(p.list) {
		if s := p.list[p.idx]; localVideoPath(s.v) == key {
			turn(&s.v.Saved, &s.v.Collects, st.Saved)
		}
	}
	if p := a.mine["收藏"]; p != nil && p.savesFolders != nil {
		p.savesFolders.dirty = true
	}
	if p := a.lv.page; p != nil && p.savesFolders != nil {
		p.savesFolders.dirty = true
	}
	a.refreshLocalMine()
}

func (a *app) localToggleFollow(creatorID string) bool {
	if creatorID == "" {
		return false
	}
	followed := a.localIsFollowed(creatorID)
	if followed {
		a.lv.store.Followed = slices.DeleteFunc(slices.Clone(a.lv.store.Followed), func(id string) bool { return id == creatorID })
	} else {
		a.lv.store.Followed = append(slices.Clone(a.lv.store.Followed), creatorID)
	}
	a.lv.save()
	return !followed
}

func (a *app) localIsFollowed(creatorID string) bool {
	return slices.Contains(a.lv.store.Followed, creatorID)
}

// localRecommender is the local-only identity used for 推荐给朋友 cards;
// it never reads the online logged-in account.
func (a *app) localRecommender() string {
	if name := strings.TrimSpace(a.lv.store.RecommenderName); name != "" {
		return name
	}
	if name := strings.TrimSpace(a.localState().recommender); name != "" {
		return name
	}
	return "我"
}

func (a *app) localRecommended(key string) bool {
	return a.localState().recommended[key]
}

func (a *app) localSetRecommended(key string, on bool) {
	st := a.lv.store.Videos[key]
	st.Recommended = on
	if on {
		st.RecommendedBy = a.localRecommender()
		a.localState().recommended[key] = true
	} else {
		st.RecommendedBy = ""
		delete(a.localState().recommended, key)
	}
	a.lv.put(key, st)
	if p := a.cur(); p != nil && p.playing && p.idx >= 0 && p.idx < len(p.list) {
		if s := p.list[p.idx]; localVideoPath(s.v) == key {
			s.v.Recommended = on
			s.v.Recommenders = a.localVideoRecommenders(key)
		}
	}
	a.refreshLocalMine()
}

// localVideoRecommenders shows the same lower-left recommendation card as
// MyDouyin, backed purely by local-videos.json.
func (a *app) localVideoRecommenders(key string) []dy.Recommender {
	st := a.lv.store.Videos[key]
	if !st.Recommended {
		return nil
	}
	name := st.RecommendedBy
	if strings.TrimSpace(name) == "" {
		name = a.localRecommender()
	}
	return []dy.Recommender{{User: dy.User{Name: name, Avatar: a.localRecommenderAvatar()}}}
}

func (a *app) localRecommenderAvatar() string {
	return strings.TrimSpace(a.lv.store.RecommenderAvatar)
}

func oneShotLocalPager(vs []dy.Video) dy.Pager[dy.Video] {
	served := false
	return func() ([]dy.Video, error) {
		if served {
			return nil, nil
		}
		served = true
		return vs, nil
	}
}

func (a *app) localAllVideos() []dy.Video {
	out := make([]dy.Video, 0, len(a.lv.following.works))
	for _, w := range a.lv.following.works {
		v := w.Video
		if isLocalVideo(v) {
			out = append(out, v)
		}
	}
	return out
}

func (a *app) localShuffledVideos() []dy.Video {
	return localShuffleVideos(a.localAllVideos())
}

func localShuffleVideos(in []dy.Video) []dy.Video {
	vs := slices.Clone(in)
	mrand.Shuffle(len(vs), func(i, j int) { vs[i], vs[j] = vs[j], vs[i] })
	return vs
}

func (a *app) localFilterVideos(kind string) []dy.Video {
	var out []dy.Video
	for _, v := range a.localAllVideos() {
		st := a.lv.store.Videos[localVideoPath(v)]
		switch kind {
		case "喜欢":
			if !st.Liked {
				continue
			}
		case "收藏":
			if !st.Saved {
				continue
			}
		case "推荐":
			if !st.Recommended {
				continue
			}
		}
		out = append(out, v)
	}
	return out
}

func (a *app) localFolderVideos(folderID string) []dy.Video {
	var out []dy.Video
	for _, v := range a.localAllVideos() {
		if slices.Contains(a.localVideoFolders(localVideoPath(v)), folderID) {
			out = append(out, v)
		}
	}
	return out
}

func (a *app) localFolderCover(folderID string) string {
	vs := a.localFolderVideos(folderID)
	if len(vs) == 0 {
		return ""
	}
	v := vs[0]
	if v.Cover != "" {
		return v.Cover
	}
	return localThumbURL(localVideoPath(v))
}

func (a *app) localFeedPage() *page {
	p := &page{title: "推荐", grid: true, covers: portraitCovers}
	p.restart = func() dy.Pager[dy.Video] { return oneShotLocalPager(a.localShuffledVideos()) }
	p.next = p.restart()
	return p
}

func (a *app) localMinePage(kind string) *page {
	p := &page{title: kind, localMine: kind, grid: true, covers: portraitCovers}
	p.restart = func() dy.Pager[dy.Video] { return oneShotLocalPager(a.localFilterVideos(kind)) }
	p.next = p.restart()
	return p
}

func (a *app) localFollowPage() *page {
	p := &page{title: "关注", covers: portraitCovers,
		local: &localPageState{kind: localPageFollow}}
	p.restart = func() dy.Pager[dy.Video] { return oneShotLocalPager(a.localFollowVideos(p.local.creatorID)) }
	p.next = p.restart()
	return p
}

// localFollowVideos returns local videos ordered by file modification time,
// optionally limited to one followed creator.
func (a *app) localFollowVideos(creatorID string) []dy.Video {
	works := a.lv.following.works
	out := make([]dy.Video, 0, len(works))
	for _, w := range works {
		if creatorID != "" && w.CreatorID != creatorID {
			continue
		}
		out = append(out, w.Video)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return a.lv.following.workIndex[out[i].ID].Mod.After(a.lv.following.workIndex[out[j].ID].Mod)
	})
	return out
}

func (a *app) localSaveToast(msg string) {
	a.toast = msg
}

func (a *app) localFavKey() string {
	p := a.cur()
	if p == nil || !p.playing || p.idx < 0 || p.idx >= len(p.list) {
		return ""
	}
	return localVideoPath(p.list[p.idx].v)
}

type localFavChoice struct {
	folder  localFavFolder
	checked bool
}

// localFavPicker replicates collect_folders.go's Popover, anchor geometry and
// leaveUntil auto-dismiss for local favorite folders, with no network calls.
func (a *app) localFavPicker(c *ui.Context, anchor ui.Element, s *slot) {
	u := a.localState()
	if a.localState().moreOpen || a.moreOpen || a.shareOpen || a.loginOpen {
		u.favOpen = false
		return
	}
	key := localVideoPath(s.v)
	now := c.Now()
	onAnchor := anchor.Hovered()
	if !u.favOpen {
		if !onAnchor {
			u.favHoverUntil, u.favHoverUsed = time.Time{}, false
			return
		}
		if !u.favHoverUsed {
			if u.favHoverUntil.IsZero() {
				u.favHoverUntil = now.Add(600 * time.Millisecond)
			}
			if wait := u.favHoverUntil.Sub(now); wait > 0 {
				c.After(wait)
				return
			}
			u.favOpen, u.favHoverUsed = true, true
			u.favChoices, u.favKey, u.favNewOpen = nil, "", false
		}
	} else if onAnchor {
		u.favHoverUntil, u.favHoverUsed = time.Time{}, false
	}
	panel := ui.PopoverBase(c.Key("local-fav-picker"), anchor, &u.favOpen, func(panel ui.Element) {
		panel.AttachTo(anchor, ui.AnchorStart, ui.AnchorEnd).Margin(0, 8, 0, 0).
			Width(276).Padding(12).Gap(8).Radius(12).Background(vid.popover).
			Border(1, vid.hairline).Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.35)).
			Role(ui.RoleDialog).Label(tl("收藏夹"))
		if u.favNewOpen {
			a.localFavCreateForm(c, key)
			return
		}
		folders := a.localFavFolders()
		chosen := a.localVideoFolders(key)
		if len(u.favChoices) != len(folders) || u.favKey != key {
			u.favChoices = make([]localFavChoice, len(folders))
			for i, f := range folders {
				u.favChoices[i] = localFavChoice{folder: f, checked: slices.Contains(chosen, f.ID)}
			}
			u.favKey = key
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tl("选择收藏夹")).Grow(1).FontSize(14).FontWeight(600).TextColor(vid.text)
			if menuItem(c, iconPlus, "新建").Clicked() {
				u.favNewOpen, u.favDraft = true, ""
			}
		})
		ui.Scroll(c.Key("folders")).Height(float32(min(len(u.favChoices), 4)*44 - 4)).Gap(4).FocusGroup(ui.Vertical).Children(func() {
			for i := range u.favChoices {
				a.localFavFolderRow(c, &u.favChoices[i])
			}
		})
		if collectFolderSubmit(c.Key("save"), "保存", false) {
			var ids []string
			for _, ch := range u.favChoices {
				if ch.checked {
					ids = append(ids, ch.folder.ID)
				}
			}
			a.localSetVideoFolders(key, ids)
			u.favOpen = false
		}
	})
	if !u.favOpen || onAnchor || panel.Hovered() || u.favNewOpen {
		u.favUntil = time.Time{}
	} else if u.favUntil.IsZero() {
		u.favUntil = now.Add(240 * time.Millisecond)
		c.After(u.favUntil.Sub(now))
	} else if wait := u.favUntil.Sub(now); wait > 0 {
		c.After(wait)
	} else {
		u.favOpen = false
		c.Invalidate()
	}
}

func (a *app) localFavFolderRow(c *ui.Context, choice *localFavChoice) {
	f := choice.folder
	row := ui.CheckboxBase(c.Key(f.ID), &choice.checked).Label(tl(f.Name)).
		Height(40).PaddingX(8).Gap(8).Radius(7).AlignItems(ui.Center)
	row.Background(onOff(row.Hovered() || row.FocusVisible(), vid.press, vid.raised)).Children(func() {
		ui.Box(c).Size(26, 26).Radius(5).Clip().Background(vid.hover).Center().Children(func() {
			ui.Icon(c, iconFolder).Size(15, 15).TextColor(vid.muted)
		})
		ui.Text(c, tl(f.Name)).FontSize(13).TextColor(vid.text).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		ink := onOff(choice.checked, vid.accent, vid.muted)
		ui.Box(c).Size(17, 17).Radius(4).Center().Border(1, ink).Background(onOff(choice.checked, ink, ui.Transparent)).Children(func() {
			if choice.checked {
				ui.Icon(c, iconCheck).Size(12, 12).TextColor(white)
			}
		})
	})
}

func (a *app) localFavCreateForm(c *ui.Context, key string) {
	u := a.localState()
	ui.Text(c, tl("新建收藏夹")).FontSize(14).FontWeight(600).TextColor(vid.text)
	ui.TextInputBase(c.Key("local-folder-name"), &u.favDraft).AutoFocus().
		Label(tl("收藏夹名称")).Placeholder(tl("输入收藏夹名称（最多 15 个字）")).MaxLength(15).
		Height(36).PaddingX(8).Radius(7).Background(vid.raised).TextColor(vid.text).PlaceholderColor(vid.muted)
	ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
		if ui.Button(c.Key("local-folder-cancel"), tl("取消")).Clicked() {
			u.favNewOpen = false
		}
		if collectFolderSubmit(c.Key("local-folder-create"), "确认新建", strings.TrimSpace(u.favDraft) == "") {
			id := a.localAddFavFolder(u.favDraft)
			u.favDraft, u.favNewOpen = "", false
			if id != "" {
				a.localSetVideoFolders(key, append(a.localVideoFolders(key), id))
			}
		}
	})
}
