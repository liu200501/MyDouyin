package app

import (
	"fmt"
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
		for _, cr := range sel.Creators {
			a.biliLocalCreatorRow(c, b, cr)
		}
		for _, f := range sel.Folders {
			a.localFollowingFolderRow(c, f)
		}
	})
}

// biliLocalCreatorRow mirrors biliSpaceView's profile header card, sized for
// the creator list on MyBili's 本地 home.
func (a *app) biliLocalCreatorRow(c *ui.Context, b *biliApp, cr localCreator) {
	likes, fans, _, _ := localRailCounts(cr.ID)
	ui.Row(c.Key("bili-local-up:"+cr.ID)).Padding(16, 20).Gap(16).Radius(10).
		Margin(0, 0, 10, 0).AlignItems(ui.Center).
		Background(pal.raised).Border(1, pal.cardBorder).Children(func() {
		a.biliAvatar(c, b, cr.Avatar, cr.Name, 64)
		ui.Column(c).Gap(5).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Text(c, tl(cr.Name)).FontSize(18).FontWeight(700).TextColor(pal.strong).SingleLine()
			ui.Row(c).Gap(18).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tl("粉丝 "+biliCount(int64(fans)))).FontSize(12.5).FontWeight(600).TextColor(pal.text)
				ui.Text(c, tl("获赞 "+biliCount(int64(likes)))).FontSize(12.5).TextColor(pal.muted)
				ui.Text(c, tl(fmt.Sprintf("投稿 %d", cr.WorkCount))).FontSize(12.5).TextColor(pal.muted)
				ui.Text(c, tl(fmt.Sprintf("%d 个合集", len(cr.Collections)))).FontSize(12.5).TextColor(pal.muted)
			})
		})
		goBtn := ui.ButtonBase(c.Key("bili-local-up-open:"+cr.ID)).Height(34).PaddingX(18).Radius(6).
			Center().FocusRing(false).Label(tl("查看 TA 的主页"))
		goBtn.Background(onOff(goBtn.Hovered(), pal.accent.Alpha(0.88), pal.accent))
		goBtn.Children(func() {
			ui.Text(c, tl("进入主页")).FontSize(13).FontWeight(600).TextColor(white).SingleLine()
		})
		if goBtn.Clicked() {
			a.biliOpenLocalCreator(cr)
		}
	})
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
		Stat:  bili.Stat{View: int64(st.Plays), Danmaku: int64(len(st.Danmaku))},
	}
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
	likes, _, collects, shares := localRailCounts(bp.localVideo.ID)
	bp.rel.Liked, bp.rel.Coins, bp.rel.Favorited = st.Liked, st.Coined, st.Saved
	bp.video.Stat.Like = int64(likes) + onOff[int64](st.Liked, 1, 0)
	bp.video.Stat.Coin = int64(collects) + int64(st.Coined)
	bp.video.Stat.Favorite = int64(collects) + onOff[int64](st.Saved, 1, 0)
	bp.video.Stat.Danmaku = int64(len(st.Danmaku))
	bp.video.Stat.View = int64(st.Plays) + int64(shares)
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
