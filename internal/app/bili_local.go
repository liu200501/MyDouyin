package app

import (
	"fmt"
	"hash/fnv"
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
	p := a.cur()
	if p == nil {
		p = l.page
	}
	a.localRootTab()
	if !l.following.loaded && !l.following.loading {
		a.loadLocalFollowing()
	}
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
		groups := map[string][]int{}
		for i, s := range p.list {
			if w, ok := a.localWorkOf(s.v.ID); ok {
				groups[w.CreatorID] = append(groups[w.CreatorID], i)
			}
		}
		switch b.localTab {
		case "关注":
			for _, cr := range a.localDisplayCreators() {
				if a.localIsFollowed(cr.ID) {
					a.biliLocalFollowingRow(c, p, cr, groups[cr.ID])
				}
			}
			return
		case "推荐", "我的喜欢", "我的收藏", "我的推荐":
			var vs []dy.Video
			switch b.localTab {
			case "推荐":
				vs = a.localShuffledVideos()
			case "我的喜欢":
				vs = a.localFilterVideos("喜欢")
			case "我的收藏":
				vs = a.localFilterVideos("收藏")
			case "我的推荐":
				vs = a.localFilterVideos("推荐")
			}
			items := make([]bili.Video, 0, len(vs))
			for _, v := range vs {
				items = append(items, a.biliLocalVideo(v))
			}
			list := &biliVideoList{items: items, loaded: true, hasMore: false}
			list.onOpen = func(idx int, _ bili.Video) {
				if idx >= 0 && idx < len(vs) {
					a.biliOpenLocalVideo(vs[idx])
				}
			}
			a.biliVideoGrid(c, b, "bili-local:"+b.localTab, list, "暂无本地视频", nil, nil)
			return
		}
		for _, cr := range sel.Creators {
			a.biliLocalFollowingRow(c, p, cr, groups[cr.ID])
		}
		for _, f := range sel.Folders {
			a.localFollowingFolderRow(c, f)
		}
	})
}

// biliLocalFollowingRow matches Douyin's 本地 row: creator info on the left,
// a preview strip of their works on the right, opening B站's local UP space.
func (a *app) biliLocalFollowingRow(c *ui.Context, p *page, cr localCreator, idxs []int) {
	const leftW float32 = 236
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
	open := func() { a.openLocalInNewTab(modeBili, func() { a.biliOpenLocalCreator(cr) }) }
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
		a.openLocalInNewTab(modeBili, func() {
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
	a.biliLocalSpaceRefresh(sp)
	b.stack = append(b.stack, &biliPage{kind: biliPageSpace, title: cr.Name, localSpace: sp})
}

func (a *app) biliLocalSpaceRefresh(sp *localBiliSpace) {
	vs, _ := a.localCreatorPager(sp.creator.ID, "")()
	sort.SliceStable(vs, func(i, j int) bool {
		si, sj := a.lv.store.Videos[localVideoPath(vs[i])], a.lv.store.Videos[localVideoPath(vs[j])]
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
				sp.followed = !sp.followed
				a.indicate(onOff(sp.followed, "已关注", "已取消关注"), "")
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
	if cover == "" && isLocalVideo(v) && !isOpenListLocal(v) {
		cover = localThumbURL(localVideoPath(v))
	}
	st := a.lv.store.Videos[localVideoPath(v)]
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

func (a *app) biliLocalInitPlayer(bp *biliPlayer) {
	st := a.lv.store.Videos[bp.localKey]
	a.biliLocalSyncPlayer(bp, st)
	for _, d := range st.Danmaku {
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
	bp.video.Stat.Danmaku = int64(len(st.Danmaku))
	bp.video.Stat.View = int64(localBiliViews(bp.localVideo.ID))
}

// biliLocalAction handles 点赞 / 投币 / 一键三连 / 收藏 / 弹幕 for a local
// video without ever calling Bilibili's API.
func (a *app) biliLocalAction(bp *biliPlayer, what string) {
	if bp == nil || bp.localKey == "" {
		return
	}
	st := a.lv.store.Videos[bp.localKey]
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
		st.Danmaku = append(st.Danmaku, localDanmaku{AtMS: at.Milliseconds(), Text: text, Color: 0xFFFFFF})
		bp.dmDraft = ""
		dm := bili.Danmaku{At: at + 200*time.Millisecond, Mode: 1, Color: 0xFFFFFF, Text: text}
		idx := sort.Search(len(bp.danmaku), func(i int) bool { return bp.danmaku[i].At > dm.At })
		bp.danmaku = append(bp.danmaku, bili.Danmaku{})
		copy(bp.danmaku[idx+1:], bp.danmaku[idx:])
		bp.danmaku[idx] = dm
		a.biliNotify(bp, "弹幕已发送")
	}
	a.lv.put(bp.localKey, st)
	a.biliLocalSyncPlayer(bp, st)
}
