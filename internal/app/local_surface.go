package app

import (
	"fmt"
	mrand "math/rand/v2"
	"slices"
	"strings"

	"douyin/internal/dy"
	"github.com/egoist/mygo/ui"
)

type localSurfaceKind uint8

const (
	localSurfaceNone localSurfaceKind = iota
	localSurfaceDy
	localSurfaceBili
)

const localDefaultFavFolder = "default"

func (a *app) enterLocalSurface(k localSurfaceKind) {
	if k == localSurfaceDy {
		a.mode = modeDouyin
	} else if k == localSurfaceBili {
		a.mode = modeBili
	}
	a.localSurface = k
	if t := a.browserActiveTab(); t != nil {
		t.localSurface = k
	}
	if k == localSurfaceDy {
		a.initLocalMine()
	}
	if a.lv.page != nil {
		a.root(a.lv.page)
	}
}

func (a *app) initLocalMine() {
	list := func(title string, from func() dy.Pager[dy.Video]) *page {
		return &page{title: title, next: from(), grid: true, restart: from, covers: portraitCovers}
	}
	a.mine = map[string]*page{
		"喜欢": list("喜欢", func() dy.Pager[dy.Video] { return oneShotLocalPager(a.localFilterVideos("喜欢")) }),
		"收藏": list("收藏", func() dy.Pager[dy.Video] { return oneShotLocalPager(a.localFilterVideos("收藏")) }),
		"推荐": list("推荐", func() dy.Pager[dy.Video] { return oneShotLocalPager(a.localFilterVideos("推荐")) }),
	}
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

func (a *app) localRecommender() string {
	if name := strings.TrimSpace(a.me.Nickname); name != "" {
		return a.me.Nickname
	}
	return "我"
}

func (a *app) localSetRecommended(key string, on bool) {
	st := a.lv.store.Videos[key]
	st.Recommended = on
	if on {
		st.RecommendedBy = a.localRecommender()
	} else {
		st.RecommendedBy = ""
	}
	a.lv.put(key, st)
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
	vs := a.localAllVideos()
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
	p := &page{title: "关注", grid: true, covers: portraitCovers,
		local: &localPageState{kind: localPageFollow}}
	p.restart = func() dy.Pager[dy.Video] { return oneShotLocalPager(nil) }
	p.next = p.restart()
	return p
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

// localFavPicker replicates collect_folders.go's Popover, rows and 保存 button
// for local favorite folders, with no network calls.
func (a *app) localFavPicker(c *ui.Context, anchor ui.Element, s *slot) {
	l := &a.lv
	if !l.favOpen {
		return
	}
	key := localVideoPath(s.v)
	ui.PopoverBase(c.Key("local-fav-picker"), anchor, &l.favOpen, func(panel ui.Element) {
		panel.AttachTo(anchor, ui.AnchorCenter, ui.AnchorRight).Margin(0, 34, 0, 0).
			Width(276).Padding(12).Gap(8).Radius(12).Background(vid.popover).
			Border(1, vid.hairline).Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.35)).
			Role(ui.RoleDialog).Label(tl("收藏夹"))
		if l.favNewOpen {
			a.localFavCreateForm(c, key)
			return
		}
		folders := a.localFavFolders()
		chosen := a.localVideoFolders(key)
		if len(l.favChoices) != len(folders) {
			l.favChoices = make([]localFavChoice, len(folders))
			for i, f := range folders {
				l.favChoices[i] = localFavChoice{folder: f, checked: slices.Contains(chosen, f.ID)}
			}
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tl("选择收藏夹")).Grow(1).FontSize(14).FontWeight(600).TextColor(vid.text)
			if menuItem(c, iconPlus, "新建").Clicked() {
				l.favNewOpen, l.favDraft = true, ""
			}
		})
		ui.Scroll(c.Key("folders")).Height(float32(min(len(l.favChoices), 4)*44 - 4)).Gap(4).FocusGroup(ui.Vertical).Children(func() {
			for i := range l.favChoices {
				a.localFavFolderRow(c, &l.favChoices[i])
			}
		})
		if collectFolderSubmit(c.Key("save"), "保存", false) {
			var ids []string
			for _, ch := range l.favChoices {
				if ch.checked {
					ids = append(ids, ch.folder.ID)
				}
			}
			a.localSetVideoFolders(key, ids)
			l.favOpen = false
		}
	})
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
	l := &a.lv
	ui.Text(c, tl("新建收藏夹")).FontSize(14).FontWeight(600).TextColor(vid.text)
	ui.TextInputBase(c.Key("local-folder-name"), &l.favDraft).AutoFocus().
		Label(tl("收藏夹名称")).Placeholder(tl("输入收藏夹名称（最多 15 个字）")).MaxLength(15).
		Height(36).PaddingX(8).Radius(7).Background(vid.raised).TextColor(vid.text).PlaceholderColor(vid.muted)
	ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
		if ui.Button(c.Key("local-folder-cancel"), tl("取消")).Clicked() {
			l.favNewOpen = false
		}
		if collectFolderSubmit(c.Key("local-folder-create"), "确认新建", strings.TrimSpace(l.favDraft) == "") {
			id := a.localAddFavFolder(l.favDraft)
			l.favDraft, l.favNewOpen = "", false
			if id != "" {
				a.localSetVideoFolders(key, append(a.localVideoFolders(key), id))
			}
		}
	})
}
