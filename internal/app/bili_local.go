package app

import (
	"fmt"
	"hash/fnv"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"douyin/internal/bili"
	"douyin/internal/dy"
	"github.com/egoist/mygo/ui"
)

// localBiliSpace is a local @ folder presented as a B站 UP profile page,
// following biliSpaceView's layout and controls without any B站 API calls.
type localBiliSpace struct {
	creator   localCreator
	order     string // pubdate / click / stow
	showPosts bool
	followed  bool
	videos    *biliVideoList
	originals []dy.Video
}

// biliLocalView is MyBili's 本地 root: the same local folders and OpenList
// sources as Douyin's 本地, grouped by root directory. Each @ folder is a UP
// creator whose page replicates B站's source space page.
func (a *app) biliLocalView(c *ui.Context, b *biliApp) {
	l := &a.lv
	u := a.localState()
	a.localRootTab()
	if !l.following.loaded && !l.following.loading {
		a.loadLocalFollowing()
	}
	if a.mode == modeBili {
		a.biliLegacyLocalView(c, b)
		return
	}
	if l.following.loading && !l.following.loaded {
		ui.Column(c).Grow(1).Center().Padding(0, 0, 80, 0).Children(func() {
			ui.Text(c, tl("正在读取本地视频…")).FontSize(14).TextColor(pal.muted)
		})
		return
	}
	roots := a.localRootGroups()
	if len(roots) == 0 && l.following.loaded {
		ui.Column(c.Key("bili-local-empty")).Grow(1).Center().Gap(14).Padding(0, 16, 80, 0).Children(func() {
			ui.Icon(c, iconFolder).Size(40, 40).TextColor(pal.faint)
			ui.Text(c, tl("把名字以 @ 开头的文件夹加进来，就会按博主显示在这里")).FontSize(14).TextColor(pal.muted)
		})
		return
	}
	// The virtual grid must not sit inside an outer Scroll: that would give it
	// unbounded height and build every row at once. Header stays fixed above it.
	ui.Column(c.Key("bili-local-root")).Grow(1).MinHeight(0).Children(func() {
		sel, _ := a.selectedRootGroup(roots)
		if !a.browserLocalRootsVisible() {
			for _, g := range roots {
				a.localRootDirRow(c, g, sel.Key == g.Key)
			}
		}
		ui.Row(c.Key("bili-local-tabs")).Height(42).Padding(4, 14, 8, 14).Gap(20).AlignItems(ui.Center).Children(func() {
			for _, t := range []struct{ key, label string }{
				{"home", "本地"}, {"dynamic", "动态"},
				{"history", "历史记录"}, {"favorites", "收藏夹"}, {"likes", "我的喜欢"},
			} {
				if a.biliUnderlineTab(c, "bili-local-tab:"+t.key, t.label, u.biliTab == t.key) && u.biliTab != t.key {
					u.biliTab = t.key
				}
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
		switch u.biliTab {
		case "home":
			a.biliLocalGrid(c, b, "local-home", a.biliLocalHomeVideos(u), "暂无本地视频")
			return
		case "dynamic":
			a.biliLocalDynamicBody(c, b)
			return
		case "history":
			a.biliLocalHistoryBody(c, b)
			return
		case "favorites":
			a.biliLocalFavoritesBody(c, b)
			return
		case "likes":
			a.biliLocalGrid(c, b, "local-likes", a.localBiliLikedVideos(), "暂无喜欢的本地视频")
			return
		}
		ui.Scroll(c.Key("bili-local-follow-scroll")).Grow(1).Shrink(1).MinWidth(0).
			Padding(4, barGutter, 20, 24).Children(func() {
			for _, cr := range sel.Creators {
				p, idxs := a.biliLocalCreatorPreview(cr)
				a.biliLocalFollowingRow(c, p, cr, idxs)
			}
			for _, f := range sel.Folders {
				a.localFollowingFolderRow(c, f)
			}
		})
	})
}

// biliLegacyLocalView is MyBili's original 本地 root (creator preview rows).
func (a *app) biliLegacyLocalView(c *ui.Context, b *biliApp) {
	l := &a.lv
	ui.Scroll(c.Key("bili-local-view")).Grow(1).Shrink(1).MinWidth(0).
		Padding(4, barGutter, 20, 24).Children(func() {
		if l.following.loading && !l.following.loaded {
			ui.Column(c).Grow(1).Center().Padding(0, 0, 80, 0).Children(func() {
				ui.Text(c, tl("正在读取本地视频…")).FontSize(14).TextColor(pal.muted)
			})
			return
		}
		roots := a.localRootGroups()
		if len(roots) == 0 && l.following.loaded {
			ui.Column(c.Key("bili-local-empty")).Grow(1).Center().Gap(14).Padding(0, 16, 80, 0).Children(func() {
				ui.Icon(c, iconFolder).Size(40, 40).TextColor(pal.faint)
				ui.Text(c, tl("把名字以 @ 开头的文件夹加进来，就会按博主显示在这里")).FontSize(14).TextColor(pal.muted)
			})
			return
		}
		sel, _ := a.selectedRootGroup(roots)
		if !a.browserLocalRootsVisible() {
			for _, g := range roots {
				a.localRootDirRow(c, g, sel.Key == g.Key)
			}
		}
		p := a.cur()
		if p == nil {
			p = l.page
		}
		groups := map[string][]int{}
		for i, s := range p.list {
			if w, ok := a.localWorkOf(s.v.ID); ok {
				groups[w.CreatorID] = append(groups[w.CreatorID], i)
			}
		}
		for _, cr := range sel.Creators {
			a.biliLocalFollowingRow(c, p, cr, groups[cr.ID])
		}
		for _, f := range sel.Folders {
			a.localFollowingFolderRow(c, f)
		}
	})
}

// biliLocalHomeVideos keeps one shuffled order per local session so the 首页
// grid does not reshuffle on every frame.
func (a *app) biliLocalHomeVideos(u *localUIState) []dy.Video {
	roots := a.localRootGroups()
	sel, ok := a.selectedRootGroup(roots)
	rootKey := ""
	if ok {
		rootKey = sel.Key
	}
	if len(u.biliHomeOrder) == 0 || u.biliHomeRoot != rootKey {
		vs := a.localAllVideos()
		if ok {
			allow := make(map[string]bool, len(sel.Creators))
			for _, cr := range sel.Creators {
				allow[cr.ID] = true
			}
			filtered := make([]dy.Video, 0, len(vs))
			for _, v := range vs {
				if w, found := a.localWorkOf(v.ID); found && allow[w.CreatorID] {
					filtered = append(filtered, v)
				}
			}
			vs = filtered
		}
		u.biliHomeOrder = localShuffleVideos(vs)
		u.biliHomeRoot = rootKey
		delete(u.biliGridCount, "local-home")
		delete(u.biliGridLoading, "local-home")
		delete(u.biliLists, "local-home")
	}
	return u.biliHomeOrder
}

// biliLocalCreatorPreview builds the right-hand preview strip of a 本地 row
// from the creator's own works, so the preview never disappears because of a
// filter or a browser tab's current list.
func (a *app) biliLocalCreatorPreview(cr localCreator) (*page, []int) {
	vs, _ := a.localCreatorPager(cr.ID, "")()
	p := &page{list: make([]*slot, len(vs))}
	idxs := make([]int, len(vs))
	for i, v := range vs {
		v := v
		p.list[i] = &slot{v: v}
		idxs[i] = i
	}
	return p, idxs
}

// biliLocalGrid renders local videos with MyBili's own video grid.
func (a *app) biliLocalGrid(c *ui.Context, b *biliApp, key string, vs []dy.Video, empty string) {
	u := a.localState()
	const pageSize = 24 // one page shown, the next page loads only near the end
	shown := u.biliGridCount[key]
	if shown < pageSize {
		shown = pageSize
	}
	if shown > len(vs) {
		shown = len(vs)
	}
	loading := u.biliGridLoading[key]
	items := make([]bili.Video, 0, shown)
	for _, v := range vs[:shown] {
		items = append(items, a.biliLocalVideo(v))
	}
	if u.biliLists == nil {
		u.biliLists = make(map[string]*biliVideoList)
	}
	list := u.biliLists[key]
	if list == nil {
		list = &biliVideoList{}
		u.biliLists[key] = list
	}
	list.items = items
	list.loaded = true
	list.loading = loading
	list.hasMore = shown < len(vs)
	list.err = ""
	list.side = 0
	list.onOpen = func(idx int, _ bili.Video) {
		if idx >= 0 && idx < shown {
			v := vs[idx]
			if a.browser.on {
				a.openLocalInNewTab(modeBiLocal, func() { a.biliOpenLocalVideo(v) })
				return
			}
			a.biliOpenLocalVideo(v)
		}
	}
	a.biliVideoGrid(c, b, key, list, empty, func() {
		if u.biliGridLoading[key] {
			return
		}
		next := min(shown+pageSize, len(vs))
		if next <= shown {
			return
		}
		u.biliGridLoading[key] = true
		time.AfterFunc(180*time.Millisecond, func() {
			a.post(func() {
				if u.biliGridLoading != nil {
					delete(u.biliGridLoading, key)
				}
				if next > u.biliGridCount[key] {
					u.biliGridCount[key] = next
				}
				a.redraw()
			})
		})
	}, nil)
}

// biliLocalDynamicBody mirrors biliDynamicView: 全部动态 + followed UPs on the
// left, their newest local works on the right, with no B站 API calls.
func (a *app) biliLocalDynamicBody(c *ui.Context, b *biliApp) {
	crs := a.localDisplayCreators()
	u := a.localState()
	winW, _ := a.roomSize(c)
	inset := biliFeedMargin(winW - a.pageLeft())
	ui.Row(c.Key("bili-local-dyn-bar")).Height(48).Padding(4, inset+barGutter, 4, inset).Gap(20).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl("关注动态")).FontSize(17).FontWeight(700).TextColor(pal.strong)
		if a.biliUnderlineTab(c, "bldyn-all", "综合", u.biliDynAll) {
			u.biliDynAll = true
		}
		if a.biliUnderlineTab(c, "bldyn-video", "视频", !u.biliDynAll) {
			u.biliDynAll = false
		}
		ui.Spacer(c)
		a.biliGridDensityBar(c, "dynamic")
	})
	ui.Row(c.Key("bili-local-dyn-body")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		if winW >= biliDynUpsMinWin {
			ui.Column(c.Key("bldyn-ups")).Width(biliDynUpsW).Shrink(0).Margin(0, 0, 16, inset).Radius(8).Clip().
				Background(pal.raised).Border(1, pal.cardBorder).Children(func() {
				ui.Scroll(c.Key("bldyn-ups-scroll")).Grow(1).MinHeight(0).FillWidth().Padding(6).Gap(2).Children(func() {
					item := func(mid int, cr *localCreator) {
						name := "全部动态"
						if cr != nil {
							name = "@" + cr.Name
						}
						active := u.biliDynMid == mid
						btn := ui.ButtonBase(c.Key(fmt.Sprintf("bldyn-up:%d", mid))).Row().Height(40).PaddingX(10).Gap(10).
							Radius(6).AlignItems(ui.Center).FocusRing(false).Label(tl(name)).Tooltip(tl(name))
						btn.Background(onOff(active || btn.Hovered(), pal.accent.Alpha(0.12), ui.Transparent))
						btn.Children(func() {
							if cr == nil {
								ui.Box(c).Size(28, 28).Shrink(0).Radius(14).Center().Background(pal.accent.Alpha(0.14)).Children(func() {
									ui.Icon(c, iconFollow).Size(15, 15).TextColor(pal.accent)
								})
							} else {
								a.localCreatorAvatar(c, *cr, 28)
							}
							ui.Text(c, tl(name)).FontSize(13).FontWeight(onOff(active, 600, 500)).
								TextColor(onOff(active, pal.accent, pal.text)).SingleLine().Grow(1).Shrink(1).MinWidth(0)
						})
						if btn.Clicked() {
							u.biliDynMid = mid
						}
					}
					item(0, nil)
					for i := range crs {
						if a.localIsFollowed(crs[i].ID) {
							item(i+1, &crs[i])
						}
					}
				})
			})
		}
		var vs []dy.Video
		if u.biliDynMid == 0 {
			for _, cr := range crs {
				if !a.localIsFollowed(cr.ID) {
					continue
				}
				wvs, _ := a.localCreatorPager(cr.ID, "")()
				vs = append(vs, wvs...)
			}
		} else if i := u.biliDynMid - 1; i >= 0 && i < len(crs) {
			vs, _ = a.localCreatorPager(crs[i].ID, "")()
		}
		sort.SliceStable(vs, func(i, j int) bool {
			return a.lv.following.workIndex[vs[i].ID].Mod.After(a.lv.following.workIndex[vs[j].ID].Mod)
		})
		ui.Column(c.Key("bldyn-feed")).Grow(1).Basis(0).MinWidth(0).MinHeight(0).Children(func() {
			a.biliLocalGrid(c, b, fmt.Sprintf("local-dyn:%d:%v", u.biliDynMid, u.biliDynAll), vs, "暂无关注 UP 主的本地动态")
		})
	})
}

// biliLocalHistoryBody mirrors biliMineHistoryBody's layout with local play
// history from local-videos.json.
func (a *app) biliLocalHistoryBody(c *ui.Context, b *biliApp) {
	vs := a.localBiliHistoryVideos()
	winW, _ := a.roomSize(c)
	inset := biliFeedMargin(winW - a.pageLeft())
	ui.Column(c.Key("bili-local-hist-header")).Padding(8, inset+barGutter, 8, inset).Children(func() {
		ui.Text(c, tl("历史记录")).FontSize(17).FontWeight(700).TextColor(pal.strong)
		ui.Text(c, tl("按本地播放次数排列")).FontSize(12).TextColor(pal.faint)
	})
	a.biliLocalGrid(c, b, "local-history", vs, "还没有观看记录")
}

// biliLocalFavoritesBody mirrors biliMineFavoritesBody's folder bar + video
// grid using MyDyLocal's own local favorite folders.
func (a *app) biliLocalFavoritesBody(c *ui.Context, b *biliApp) {
	folders := a.localBiliFavFolders()
	u := a.localState()
	if u.biliFavFolder == "" || !slices.ContainsFunc(folders, func(f localFavFolder) bool { return f.ID == u.biliFavFolder }) {
		if len(folders) > 0 {
			u.biliFavFolder = folders[0].ID
		}
	}
	winW, _ := a.roomSize(c)
	inset := biliFeedMargin(winW - a.pageLeft())
	ui.ScrollHorizontal(c.Key("bili-local-fav-bar")).Height(40+barGutter).Padding(8, inset+barGutter, barGutter, inset).Gap(8).AlignItems(ui.Center).Children(func() {
		for _, f := range folders {
			lbl := fmt.Sprintf("%s (%d)", f.Name, len(a.localBiliFolderVideos(f.ID)))
			if a.biliPill(c, "blfav:"+f.ID, lbl, u.biliFavFolder == f.ID) {
				u.biliFavFolder = f.ID
			}
		}
	})
	if u.biliFavFolder == "" {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl("暂无收藏夹")).FontSize(12.5).TextColor(pal.faint)
		})
		return
	}
	a.biliLocalGrid(c, b, "local-fav:"+u.biliFavFolder, a.localBiliFolderVideos(u.biliFavFolder), "该收藏夹暂无视频")
}

// biliLocalFollowingRow matches Douyin's 本地 row: creator info on the left,
// a preview strip of their works on the right, opening B站's local UP space.
func (a *app) biliLocalFollowingRow(c *ui.Context, p *page, cr localCreator, idxs []int) {
	const leftW float32 = 300
	const rowPad, rowGap float32 = 14, 14
	w, _ := a.roomSize(c)
	inner := w - a.pageLeft() - 24 - barGutter - 16
	rightW := max(float32(160), inner-leftW-rowGap-rowPad*2)
	n := min(len(idxs), 6)
	target := float32(164)
	fit := max(1, int((rightW+12)/(target+12)))
	if n > fit {
		n = fit
	}
	cardW := float32(192)
	if n > 0 {
		cardW = min(target, (rightW-12*float32(n-1))/float32(n))
	}
	open := func() { a.openLocalInNewTab(modeBiLocal, func() { a.biliOpenLocalCreator(cr) }) }
	ui.Row(c.Key("bili-local-row:"+cr.ID)).Padding(rowPad).Gap(rowGap).AlignItems(ui.Start).
		Radius(12).Background(pal.raised).Border(1, pal.cardBorder).Children(func() {
		ui.Row(c.Key("bili-local-row-info:" + cr.ID)).Width(leftW).Shrink(0).Gap(12).AlignItems(ui.Center).Children(func() {
			ab := ui.ButtonBase(c.Key("bili-local-row-avatar:"+cr.ID)).Size(56, 56).Radius(28).
				FocusRing(false).Label(tl("查看 TA 的主页"))
			ab.Children(func() { a.localCreatorAvatar(c, cr, 56) })
			if ab.Clicked() {
				open()
			}
			nb := ui.ButtonBase(c.Key("bili-local-row-name:"+cr.ID)).Grow(1).Shrink(1).MinWidth(0).
				Column().AlignItems(ui.Start).Justify(ui.Center).Gap(5).FocusRing(false).Label(tl(cr.Name))
			nb.Children(func() {
				ui.Text(c, tl(cr.Name)).FontSize(15.5).FontWeight(700).
					TextColor(onOff(nb.Hovered(), pal.accent, pal.strong)).SingleLine()
				ui.Text(c, tl(fmt.Sprintf("%d 个作品 · %d 个合集", cr.WorkCount, len(cr.Collections)))).
					FontSize(12).TextColor(pal.faint).MaxLines(2)
				if cr.PlayCount > 0 {
					ui.Text(c, tl(fmt.Sprintf("播放 %d 次", cr.PlayCount))).FontSize(11.5).TextColor(pal.faint).SingleLine()
				}
			})
			if nb.Clicked() {
				open()
			}
			a.biliLocalFollowPill(c, cr)
		})
		ui.Row(c.Key("bili-local-row-preview:" + cr.ID)).Grow(1).Shrink(1).MinWidth(0).Gap(12).
			AlignItems(ui.Start).Children(func() {
			if len(idxs) == 0 {
				ui.Text(c, tl("当前筛选下没有作品")).FontSize(12.5).TextColor(pal.faint)
				return
			}
			for _, i := range idxs[:n] {
				a.biliLocalPreviewCard(c, p, i, p.list[i], cardW)
			}
		})
	})
}

func (a *app) biliLocalPreviewCard(c *ui.Context, p *page, i int, s *slot, width float32) ui.Element {
	b := ui.ButtonBase(c.Key("bili-local-row-card:"+s.v.ID)).Width(width).Column().Gap(6).
		AlignItems(ui.Stretch).FocusRing(false).Label(tl(s.v.Desc))
	b.Children(func() {
		a.localProfileCover(c, b.Hovered(), s)
		ui.Text(c, tl(s.v.Desc)).FontSize(12.5).
			TextColor(onOff(b.Hovered(), pal.strong, pal.text)).MaxLines(2)
	})
	if b.Clicked() {
		a.openLocalInNewTab(modeBiLocal, func() {
			a.biliSelectRoot(biliRootLocal)
			a.biliOpenLocalVideo(s.v)
		})
	}
	return b
}

func (a *app) biliOpenLocalCreator(cr localCreator) {
	b := a.ensureBili()
	if b == nil {
		return
	}
	sp := &localBiliSpace{creator: cr, order: "pubdate"}
	sp.followed = a.localIsFollowed(cr.ID)
	a.biliLocalSpaceRefresh(sp)
	a.localState().biliSpace = sp
	b.stack = append(b.stack, &biliPage{kind: biliPageSpace, title: cr.Name, localSpace: sp})
}

// biliOpenLocalPlayerOwner opens the local UP page for a local player's
// 视频作者 card. It returns true when bp belongs to local media so callers do
// not fall through to Bilibili's online space lookup.
func (a *app) biliOpenLocalPlayerOwner(bp *biliPlayer) bool {
	if bp == nil || !bp.localMedia {
		return false
	}
	if cr, ok := a.biliLocalPlayerCreator(bp); ok {
		a.biliHidePlayer()
		a.biliOpenLocalCreator(cr)
		return true
	}
	return true
}

func (a *app) biliLocalPlayerCreator(bp *biliPlayer) (localCreator, bool) {
	if bp == nil || !bp.localMedia {
		return localCreator{}, false
	}
	if w, ok := a.localWorkOf(bp.localVideo.ID); ok {
		if cr, ok := a.localCreatorByID(w.CreatorID); ok {
			return cr, true
		}
	}
	name := bp.video.Owner.Name
	if name != "" {
		for _, cr := range a.localDisplayCreators() {
			if cr.Name == name {
				return cr, true
			}
		}
	}
	return localCreator{}, false
}

// biliLocalCreatorForVideo resolves the local creator behind a MyBiLocal card.
func (a *app) biliLocalCreatorForVideo(v bili.Video) (localCreator, bool) {
	if a.mode != modeBiLocal {
		return localCreator{}, false
	}
	if w, ok := a.localWorkOf(v.BVID); ok {
		if cr, ok := a.localCreatorByID(w.CreatorID); ok {
			return cr, true
		}
	}
	if v.Owner.Name != "" {
		for _, cr := range a.localDisplayCreators() {
			if cr.Name == v.Owner.Name {
				return cr, true
			}
		}
	}
	return localCreator{}, false
}

// biliLocalFollowPill draws the 关注/已关注 button for a local creator.
func (a *app) biliLocalFollowPill(c *ui.Context, cr localCreator) {
	if cr.ID == "" {
		return
	}
	followed := a.localIsFollowed(cr.ID)
	if followPill(c, "bili-local-follow", onOff(followed, "已关注", "+ 关注"), followed, false) {
		followed = a.localToggleFollow(cr.ID)
		a.toast = onOff(followed, "已关注", "已取消关注")
		a.redraw()
	}
}

func (a *app) biliPlayerFollowButton(c *ui.Context, bp *biliPlayer) {
	if bp != nil && bp.localMedia {
		if cr, ok := a.biliLocalPlayerCreator(bp); ok {
			a.biliLocalFollowPill(c, cr)
		}
		return
	}
	a.biliFollowButton(c, bp)
}

func (a *app) biliLocalSpaceRefresh(sp *localBiliSpace) {
	vs, _ := a.localCreatorPager(sp.creator.ID, "")()
	sort.SliceStable(vs, func(i, j int) bool {
		si, sj := a.localBiliStat(localVideoPath(vs[i])), a.localBiliStat(localVideoPath(vs[j]))
		switch sp.order {
		case "click":
			return si.Plays > sj.Plays
		case "stow":
			if si.Saved != sj.Saved {
				return si.Saved
			}
			return si.Plays > sj.Plays
		default:
			return vs[i].Created.After(vs[j].Created)
		}
	})
	items := make([]bili.Video, 0, len(vs))
	for _, v := range vs {
		items = append(items, a.biliLocalVideo(v))
	}
	sp.originals = vs
	sp.videos = &biliVideoList{items: items, loaded: true, hasMore: false}
	sp.videos.onOpen = func(idx int, _ bili.Video) {
		if idx >= 0 && idx < len(sp.originals) {
			a.biliOpenLocalVideo(sp.originals[idx])
		}
	}
}

// biliLocalSpaceView replicates biliSpaceView's header, underline tabs and
// biliVideoGrid verbatim, with all numbers and videos coming from local data.
func (a *app) biliLocalSpaceView(c *ui.Context, b *biliApp, sp *localBiliSpace) {
	cr := sp.creator
	likes, fans, _, _ := localRailCounts(cr.ID)
	winW, _ := a.roomSize(c)
	inset := biliFeedMargin(winW - a.pageLeft())

	ui.Column(c.Key(fmt.Sprintf("bili-space-head:%s", cr.ID))).Padding(12, inset+barGutter, 0, inset).Gap(10).Children(func() {
		ui.Row(c).Padding(16, 20).Gap(16).Radius(10).AlignItems(ui.Center).
			Background(pal.raised).Border(1, pal.cardBorder).Children(func() {
			a.biliAvatar(c, b, cr.Avatar, cr.Name, 64)
			ui.Column(c).Gap(5).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				ui.Text(c, tl(cr.Name)).FontSize(18).FontWeight(700).TextColor(pal.strong).SingleLine()
				ui.Row(c).Gap(18).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tl("粉丝 "+biliCount(int64(fans)))).FontSize(12.5).FontWeight(600).TextColor(pal.text)
					ui.Text(c, tl("获赞 "+biliCount(int64(likes)))).FontSize(12.5).TextColor(pal.muted)
					ui.Text(c, tl(fmt.Sprintf("投稿 %d", cr.WorkCount))).FontSize(12.5).TextColor(pal.muted)
				})
			})
			label := "+ 关注"
			if sp.followed {
				label = "已关注"
			}
			fBtn := ui.ButtonBase(c.Key("bili-space-follow")).Height(34).PaddingX(18).Radius(6).
				Center().FocusRing(false).Label(tl(label))
			if sp.followed {
				fBtn.Background(onOff(fBtn.Hovered(), pal.pillHoverBg, pal.pillBg)).Border(1, pal.hairline)
			} else {
				fBtn.Background(onOff(fBtn.Hovered(), pal.accent.Alpha(0.88), pal.accent))
			}
			fBtn.Children(func() {
				ui.Text(c, tl(label)).FontSize(13).FontWeight(600).TextColor(onOff(sp.followed, pal.muted, white)).SingleLine()
			})
			if fBtn.Clicked() {
				a.localToggleFollow(cr.ID)
				sp.followed = a.localIsFollowed(cr.ID)
				a.localSaveToast(onOff(sp.followed, "已关注", "已取消关注"))
			}
		})

		ui.Column(c).Children(func() {
			ui.Row(c).Height(40).Gap(22).AlignItems(ui.Center).Children(func() {
				for _, ord := range []struct{ key, lbl string }{
					{"pubdate", "最新发布"},
					{"click", "最多播放"},
					{"stow", "最多收藏"},
				} {
					if a.biliUnderlineTab(c, "bsp-ord:"+ord.key, ord.lbl, !sp.showPosts && sp.order == ord.key) {
						sp.showPosts = false
						if sp.order != ord.key {
							sp.order = ord.key
							a.biliLocalSpaceRefresh(sp)
						}
					}
				}
				if a.biliUnderlineTab(c, "bsp-posts", "动态", sp.showPosts) && !sp.showPosts {
					sp.showPosts = true
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
		})
	})

	if sp.showPosts {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl("本地视频没有动态")).FontSize(13).TextColor(pal.muted)
		})
		return
	}
	a.biliVideoGrid(c, b, fmt.Sprintf("space:%s:%s", cr.ID, sp.order), sp.videos, "暂无投稿视频", nil, nil)
}

func (a *app) biliLocalVideo(v dy.Video) bili.Video {
	cover := v.Cover
	if isLocalVideo(v) && !isOpenListLocal(v) {
		cover = localThumbURL(localVideoPath(v))
	}
	st := a.localBiliStat(localVideoPath(v))
	creator := ""
	if w, ok := a.localWorkOf(v.ID); ok {
		creator = w.CreatorName
	}
	return bili.Video{
		BVID: v.ID, Title: v.Desc, Cover: cover, PubDate: v.Created,
		Owner: bili.Author{Name: creator},
		Stat:  bili.Stat{View: int64(localBiliViews(v.ID)), Danmaku: int64(len(st.Danmaku))},
	}
}

// localBiliViews gives a local video a stable, random-looking 50w~100w play
// count for B站's cards and player.
func localBiliViews(id string) int {
	h := fnv.New64a()
	_, _ = h.Write([]byte("bili-view:" + id))
	return 500000 + int(h.Sum64()%500000)
}

// biliOpenLocalVideo opens a 本地 file or OpenList video in MyBili's own player,
// with likes, coins, saves and danmaku kept purely in local-videos.json.
func (a *app) biliOpenLocalVideo(v dy.Video) {
	b := a.ensureBili()
	if b == nil {
		return
	}
	key := localVideoPath(v)
	if key == "" {
		key = v.ID
	}
	bp := &biliPlayer{
		video:      a.biliLocalVideo(v),
		localMedia: true,
		localKey:   key,
		localVideo: v,
		drawerTab:  biliDrawerTabComments,
	}
	if isOpenListLocal(v) {
		resolved, err := a.resolveOpenListVideo(v.ID)
		if err != nil {
			a.biliNotify(bp, err.Error())
			return
		}
		bp.localURL = resolved.PlayURL
	} else {
		bp.localPath = key
	}
	a.biliLocalInitPlayer(bp)
	b.stack = append(b.stack, &biliPage{kind: biliPagePlayer, title: v.Desc, video: bp.video})
	b.player = bp
	a.biliOpenLocalStream(b, bp)
}

// biliLocalEpisodes lists the local videos belonging with the current playing
// video: its creator's collection when the video is in one, otherwise all of
// that creator's local works.
func (a *app) biliLocalEpisodes(bp *biliPlayer) []dy.Video {
	if bp == nil || !bp.localMedia {
		return nil
	}
	w, ok := a.localWorkOf(bp.localVideo.ID)
	if !ok {
		return nil
	}
	var vs []dy.Video
	if w.Collection != "" {
		vs, _ = a.localCreatorPager(w.CreatorID, w.Collection)()
		if len(vs) <= 1 {
			vs, _ = a.localCreatorPager(w.CreatorID, "")()
		}
	} else {
		vs, _ = a.localCreatorPager(w.CreatorID, "")()
	}
	return vs
}

func (a *app) biliLocalPartsDrawerBody(c *ui.Context, b *biliApp, bp *biliPlayer, eps []dy.Video) {
	if len(eps) == 0 {
		return
	}
	idx := 0
	for i, v := range eps {
		if v.ID == bp.localVideo.ID {
			idx = i
			break
		}
	}
	ui.Row(c.Key("bili-local-parts-head")).Padding(10, 14, 6, 14).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl(fmt.Sprintf("视频选集（%d/%d）", idx+1, len(eps)))).FontSize(12).FontWeight(600).TextColor(pal.faint).Grow(1).SingleLine().MinWidth(0)
	})
	ui.Scroll(c.Key("bili-local-parts")).Grow(1).MinHeight(0).Padding(4, 8, 12, 8).Children(func() {
		for i, v := range eps {
			active := v.ID == bp.localVideo.ID
			bv := a.biliLocalVideo(v)
			title := v.Desc
			if strings.TrimSpace(title) == "" {
				title = filepath.Base(localVideoPath(v))
			}
			if a.biliEpisodeRow(c, b, bp, fmt.Sprintf("localpart:%d", i), title, bv.Cover, 0, active) {
				a.biliLocalSwitchEpisode(v)
			}
		}
	})
}

// biliLocalSwitchEpisode replaces the current local player with another local
// video from the 选集 drawer without pushing an extra player page.
func (a *app) biliLocalSwitchEpisode(v dy.Video) {
	b := a.ensureBili()
	if b == nil {
		return
	}
	key := localVideoPath(v)
	if key == "" {
		key = v.ID
	}
	old := b.player
	drawerOpen, drawerTab := false, biliDrawerTabComments
	if old != nil {
		drawerOpen, drawerTab = old.drawerOpen, old.drawerTab
	}
	bp := &biliPlayer{
		video: a.biliLocalVideo(v), localMedia: true, localKey: key, localVideo: v,
		drawerOpen: drawerOpen, drawerTab: drawerTab,
	}
	if isOpenListLocal(v) {
		resolved, err := a.resolveOpenListVideo(v.ID)
		if err != nil {
			a.biliNotify(bp, err.Error())
			return
		}
		bp.localURL = resolved.PlayURL
	} else {
		bp.localPath = key
	}
	if old != nil {
		a.biliReleasePlayer()
	}
	a.biliLocalInitPlayer(bp)
	if top := b.top(); top != nil && top.kind == biliPagePlayer {
		top.video, top.title = bp.video, v.Desc
	} else {
		b.stack = append(b.stack, &biliPage{kind: biliPagePlayer, title: v.Desc, video: bp.video})
	}
	b.player = bp
	a.biliOpenLocalStream(b, bp)
	a.localBiliInvalidateLists()
	a.redraw()
}

func (a *app) biliLocalInitPlayer(bp *biliPlayer) {
	st := a.localBiliStat(bp.localKey)
	a.biliLocalSyncPlayer(bp, st)
	for _, d := range a.lv.store.Videos[bp.localKey].Danmaku {
		bp.danmaku = append(bp.danmaku, bili.Danmaku{
			At:    time.Duration(d.AtMS) * time.Millisecond,
			Mode:  1,
			Color: d.Color,
			Text:  d.Text,
		})
	}
	sort.SliceStable(bp.danmaku, func(i, j int) bool { return bp.danmaku[i].At < bp.danmaku[j].At })
	bp.dmLoaded = true
}

func (a *app) biliLocalSyncPlayer(bp *biliPlayer, st localStat) {
	likes, _, collects, _ := localRailCounts(bp.localVideo.ID)
	bp.rel.Liked, bp.rel.Coins, bp.rel.Favorited = st.Liked, st.Coined, st.Saved
	bp.video.Stat.Like = int64(likes) + onOff[int64](st.Liked, 1, 0)
	bp.video.Stat.Coin = int64(collects) + int64(st.Coined)
	bp.video.Stat.Favorite = int64(collects) + onOff[int64](st.Saved, 1, 0)
	bp.video.Stat.Danmaku = int64(len(a.lv.store.Videos[bp.localKey].Danmaku))
	bp.video.Stat.View = int64(localBiliViews(bp.localVideo.ID))
}

// biliLocalAction handles 点赞 / 投币 / 一键三连 / 收藏 / 弹幕 for a local
// video without ever calling Bilibili's API.
func (a *app) biliLocalAction(bp *biliPlayer, what string) {
	if bp == nil || bp.localKey == "" {
		return
	}
	st := a.localBiliStat(bp.localKey)
	switch what {
	case "like":
		st.Liked = !st.Liked
		a.biliNotify(bp, onOff(st.Liked, "已点赞", "已取消点赞"))
	case "coin":
		st.Coined = onOff(st.Coined > 0, 0, 1)
		a.biliNotify(bp, onOff(st.Coined > 0, "已投币", "已取消投币"))
	case "triple":
		st.Liked, st.Coined, st.Saved = true, max(1, st.Coined), true
		a.biliNotify(bp, "一键三连成功！")
	case "fav":
		st.Saved = !st.Saved
		a.biliNotify(bp, onOff(st.Saved, "已收藏", "已取消收藏"))
	case "danmaku":
		text := strings.TrimSpace(bp.dmDraft)
		if text == "" {
			return
		}
		at := bp.currentPos()
		full := a.lv.store.Videos[bp.localKey]
		full.Danmaku = append(full.Danmaku, localDanmaku{AtMS: at.Milliseconds(), Text: text, Color: 0xFFFFFF})
		a.lv.put(bp.localKey, full)
		bp.dmDraft = ""
		dm := bili.Danmaku{At: at + 200*time.Millisecond, Mode: 1, Color: 0xFFFFFF, Text: text}
		idx := sort.Search(len(bp.danmaku), func(i int) bool { return bp.danmaku[i].At > dm.At })
		bp.danmaku = append(bp.danmaku, bili.Danmaku{})
		copy(bp.danmaku[idx+1:], bp.danmaku[idx:])
		bp.danmaku[idx] = dm
		a.biliNotify(bp, "弹幕已发送")
	}
	if what == "danmaku" {
		st.Danmaku = a.lv.store.Videos[bp.localKey].Danmaku
	} else {
		a.localBiliSetStat(bp.localKey, st)
	}
	a.biliLocalSyncPlayer(bp, st)
}
