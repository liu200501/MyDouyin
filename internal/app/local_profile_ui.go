package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// localCreatorHeader follows the source layouts of profileHeader (B) and
// worksHead (TA的作品's head), without platform-only counts.
func (a *app) localCreatorHeader(c *ui.Context, p *page) {
	l := &a.lv
	if !l.following.loaded && !l.following.loading {
		a.loadLocalFollowing()
	}
	cr, ok := a.localCreatorByID(p.local.creatorID)
	if !ok {
		msg := "正在读取本地视频…"
		if l.following.loaded {
			msg = "没有找到这个博主文件夹"
		}
		ui.Row(c).Padding(18, 24).Children(func() {
			ui.Text(c, tl(msg)).FontSize(13).TextColor(pal.muted)
		})
		return
	}
	if p.local.kind == localPageCreatorWorks {
		return
	}
	ui.Row(c.Key("local-profile-head")).Padding(6, 24, 14, 24).Gap(18).AlignItems(ui.Center).Children(func() {
		a.localCreatorAvatar(c, cr, 72)
		ui.Column(c).Gap(8).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tl(cr.Name)).FontSize(20).FontWeight(700).TextColor(pal.strong).SingleLine().Shrink(1).MinWidth(0)
			})
			ui.Row(c).Gap(18).AlignItems(ui.Baseline).Children(func() {
				for _, kv := range [][2]string{
					{"作品", fmt.Sprint(cr.WorkCount)},
					{"合集数", fmt.Sprint(len(cr.Collections))},
					{"播放", fmt.Sprint(cr.PlayCount)},
				} {
					ui.Row(c).Gap(4).AlignItems(ui.Baseline).Children(func() {
						ui.Text(c, tl(kv[0])).FontSize(13).TextColor(pal.muted)
						ui.Text(c, tl(kv[1])).FontSize(15).FontWeight(700).TextColor(pal.text)
					})
				}
			})
		})
	})
	tab := p.local.tab
	if tab != "作品" && tab != "合集" {
		tab = "作品"
	}
	ui.Row(c.Key("creator-tabs")).Padding(0, 24, 0, 24).Children(func() {
		ui.Box(c).Padding(0, 0, 10, 0).Children(func() {
			(&settingsUI{c: c}).seg("creator-content", "主页内容", tab, []string{"作品", "合集"}, func(v string) {
				p.local.tab = v
				c.Invalidate()
			})
		})
		if tab == "作品" {
			a.localWorksSortRow(c, p, 24)
		}
	})
}

func (a *app) localWorksSortRow(c *ui.Context, p *page, pad float32) {
	l := &a.lv
	cur := onOff(l.sort == localSortLatest, "最新", "最热")
	ui.Row(c.Key("works-order")).Padding(0, pad, 10, pad).Gap(10).AlignItems(ui.Center).Children(func() {
		(&settingsUI{c: c}).seg("works-sort", "作品排序", cur, []string{"最新", "最热"}, func(label string) {
			a.setLocalSort(onOff(label == "最新", localSortLatest, localSortCombined))
			c.Invalidate()
		})
	})
}

func (a *app) localCreatorWorksView(c *ui.Context, p *page) {
	l := &a.lv
	if !l.following.loaded && !l.following.loading {
		a.loadLocalFollowing()
	}
	cr, ok := a.localCreatorByID(p.local.creatorID)
	if !ok {
		ui.Box(c).Grow(1)
		return
	}
	if p.local.kind == localPageCreator {
		if p.local.tab == "合集" {
			a.localCreatorCollections(c, cr)
			return
		}
		a.grid(c, p)
		return
	}
	a.localWorksPanel(c, p, cr)
}

func (a *app) localCreatorCollections(c *ui.Context, cr localCreator) {
	ui.Scroll(c.Key("local-profile-collections")).Grow(1).Shrink(1).MinWidth(0).
		Padding(0, 24, 20, 24).Children(func() {
		if len(cr.Collections) == 0 {
			ui.Text(c, tl("还没有合集")).FontSize(13).TextColor(pal.muted)
			return
		}
		ui.Row(c).Wrap().Gap(12).Children(func() {
			for _, col := range cr.Collections {
				col := col
				a.localCollectionCard(c, cr, col)
			}
		})
	})
}

func (a *app) localWorksPanel(c *ui.Context, p *page, cr localCreator) {
	w, _ := a.roomSize(c)
	panelW := min(float32(420), w-a.pageLeft()-24-barGutter-16)
	const pad, gap = 12, 4
	cellW := float32(int((panelW - 2*pad - 2*gap) / 3))
	ui.Row(c).Grow(1).Justify(ui.Center).Children(func() {
		ui.Column(c.Key("local-works-panel")).Width(panelW).Grow(1).MinHeight(0).
			Radius(12).Clip().Background(pal.raised).Border(1, pal.cardBorder).Children(func() {
			ui.Column(c).Children(func() {
				who := ui.ButtonBase(c.Key("works-who")).Row().Gap(10).Padding(10, 12, 12, 12).
					Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Center).Justify(ui.Start).
					FocusRing(false).Cursor(ui.CursorPointer).Label(tl("查看 " + cr.Name + " 的主页"))
				who.Children(func() {
					a.localCreatorAvatar(c, cr, 40)
					ui.Column(c).Gap(4).Grow(1).Shrink(1).MinWidth(0).Children(func() {
						ui.Text(c, tl("@"+cr.Name)).FontSize(14.5).FontWeight(600).
							TextColor(onOff(who.Hovered(), pal.accent, pal.strong)).SingleLine()
						ui.Text(c, tl(fmt.Sprintf("%d 个作品 · 播放 %d 次", cr.WorkCount, cr.PlayCount))).
							FontSize(12).TextColor(pal.faint).SingleLine()
					})
				})
				if who.Clicked() {
					a.openLocalCreator(cr.ID)
				}
				a.localWorksSortRow(c, p, pad)
			})
			if len(p.list) == 0 {
				ui.Column(c).Grow(1).Center().Children(func() {
					ui.Text(c, tl("还没有作品")).FontSize(13).TextColor(pal.muted)
				})
				return
			}
			ui.Scroll(c.Key("local-works-panel-list")).Grow(1).MinHeight(0).Children(func() {
				for i := 0; i < len(p.list); i += 3 {
					ui.Row(c).Padding(0, pad, gap, pad).Gap(gap).Children(func() {
						for j := i; j < min(i+3, len(p.list)); j++ {
							a.localWorkCell(c, p, j, p.list[j], cellW)
						}
					})
				}
			})
		})
	})
}

func (a *app) localWorkCell(c *ui.Context, p *page, i int, s *slot, width float32) ui.Element {
	b := ui.ButtonBase(c.Key(fmt.Sprint("work:", i, s.v.ID))).Size(width, width*4/3).Radius(6).
		Clip().Background(pal.press).FocusRing(false).Cursor(ui.CursorPointer).Label(tl(s.v.Desc))
	b.Children(func() {
		coverURL := a.cardCover(p, s.v)
		im := a.localImg
		if im == nil {
			im = a.img
		}
		var bmp *ui.Bitmap
		if isLocalVideo(s.v) && !isOpenListLocal(s.v) {
			bmp = im.getSized(localThumbURL(localVideoPath(s.v)), thumbEdge)
		} else if coverURL != "" {
			bmp = im.getKeyed(localVideoPath(s.v), coverURL, thumbEdge)
		} else {
			bmp = im.getSized(coverURL, thumbEdge)
		}
		if bmp != nil {
			ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
		}
		if b.Hovered() {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(255, 255, 255, 0.08))
		}
	})
	if b.Clicked() {
		a.localPlayVideo(p, i)
	}
	return b
}

func (a *app) localCollectionHeader(c *ui.Context, p *page) {
	l := &a.lv
	if !l.following.loaded && !l.following.loading {
		a.loadLocalFollowing()
	}
	cr, ok := a.localCreatorByID(p.local.creatorID)
	if !ok {
		msg := "正在读取本地视频…"
		if l.following.loaded {
			msg = "没有找到这个合集"
		}
		ui.Row(c).Padding(18, 24).Children(func() {
			ui.Text(c, tl(msg)).FontSize(13).TextColor(pal.muted)
		})
		return
	}
	ui.Row(c).Padding(10, 24, 12, 24).Gap(14).AlignItems(ui.Center).Children(func() {
		a.localCreatorAvatar(c, cr, 44)
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, tl(p.local.collection)).FontSize(18).FontWeight(700).TextColor(pal.strong).SingleLine()
			ui.Text(c, tl(fmt.Sprintf("%s · 合集", cr.Name))).FontSize(12.5).TextColor(pal.faint).SingleLine()
		})
	})
}

func (a *app) localCollectionCard(c *ui.Context, cr localCreator, col localCollection) {
	b := ui.ButtonBase(c).Width(188).Column().Gap(6).AlignItems(ui.Stretch).FocusRing(false).Label(tl(col.Name))
	b.Children(func() {
		ui.Box(c).Height(98).Radius(8).Clip().Gradient(ui.Hex("#3a4a6b"), ui.Hex("#1d2538"), 160).Children(func() {
			if a.img != nil && col.Cover != "" {
				if bmp := a.img.getSized(col.Cover, coverEdge); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				}
			}
			ui.Column(c).Absolute().Left(10).Top(8).Children(func() {
				ui.Icon(c, iconLayers).Size(18, 18).TextColor(white)
			})
			ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Padding(14, 10, 6, 10).
				Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.62), 180).Children(func() {
				ui.Text(c, tl(fmt.Sprintf("%d 个视频", col.Count))).FontSize(11.5).FontWeight(600).TextColor(white)
			})
		})
		ui.Text(c, tl(col.Name)).FontSize(13).FontWeight(600).TextColor(onOff(b.Hovered(), pal.accent, pal.text)).SingleLine()
	})
	if b.Clicked() {
		a.openLocalCollection(cr.ID, col.Name)
	}
}
