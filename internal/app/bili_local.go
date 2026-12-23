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

// biliLocalView is MyBili's 本地 root: the same local folders and OpenList
// sources as Douyin's 本地, grouped by root directory in B站's video grid.
// The foldable directory itself lives in the lower half of the side tab bar.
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
		w, _ := a.roomSize(c)
		avail := w - a.pageLeft()
		inset := biliFeedMargin(avail)
		cols, spec := biliGridForWidth(avail, a.biliDensity("local"), 0)
		sel, _ := a.selectedRootGroup(roots)
		if !a.browserLocalRootsVisible() {
			for _, g := range roots {
				a.localRootDirRow(c, g, sel.Key == g.Key)
			}
		}
		var items []bili.Video
		var originals []dy.Video
		for _, cr := range sel.Creators {
			vs, _ := a.localCreatorPager(cr.ID, "")()
			for _, v := range vs {
				items = append(items, a.biliLocalVideo(v))
				originals = append(originals, v)
			}
		}
		for i := 0; i < len(items); i += cols {
			row := i
			ui.Row(c).Padding(0, inset+barGutter, spec.rowGap, inset).Gap(spec.gap).
				AlignItems(ui.Start).Children(func() {
				for j := range cols {
					k := row + j
					if k >= len(items) {
						ui.Box(c).Grow(1).Basis(0).MinWidth(0)
						continue
					}
					v, orig := items[k], originals[k]
					video, source := v, orig
					a.biliVideoCardWithOpen(c.Key(fmt.Sprintf("bili-local:%s", video.BVID)), b, video, spec, func() {
						a.biliOpenLocalVideo(source)
					}).Grow(1).Basis(0).MinWidth(0)
				}
			})
		}
	})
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
