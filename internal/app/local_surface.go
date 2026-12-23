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
	if a.lv.page != nil {
		a.root(a.lv.page)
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
	if a.me != nil && strings.TrimSpace(a.me.Nickname) != "" {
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

// localFavPicker lets the user pick/create local favorite folders for key,
// matching Douyin's 收藏夹 dialog while staying entirely on disk.
func (a *app) localFavPicker(c *ui.Context, key string, open *bool) {
	if !*open {
		return
	}
	ui.DialogBase(c.Key("local-fav-picker"), open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(340).Padding(16).Gap(12).Radius(12).Background(pal.popover).
			Role(ui.RoleDialog).Label(tl("选择收藏夹"))
		ui.Text(c, tl("选择收藏夹")).FontSize(15).FontWeight(700).TextColor(pal.strong)
		chosen := a.localVideoFolders(key)
		for _, f := range a.localFavFolders() {
			folder := f
			on := slices.Contains(chosen, folder.ID)
			if ui.Button(c.Key("local-fav-pick:"+folder.ID), tl(onOff(on, "✓ "+folder.Name, folder.Name))).Clicked() {
				next := slices.Clone(chosen)
				if on {
					next = slices.DeleteFunc(next, func(id string) bool { return id == folder.ID })
				} else {
					next = append(next, folder.ID)
				}
				a.localSetVideoFolders(key, next)
			}
		}
		if id := a.localAddFavFolder(a.lv.favDraft); id != "" {
			a.lv.favDraft = ""
			next := append(a.localVideoFolders(key), id)
			a.localSetVideoFolders(key, next)
		}
		ui.TextInput(c.Key("local-fav-new"), &a.lv.favDraft).Height(32).Placeholder(tl("新建收藏夹名称")).Label(tl("新建收藏夹名称"))
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c.Key("local-fav-done"), tl("完成")).Clicked() {
				*open = false
			}
		})
	})
}
