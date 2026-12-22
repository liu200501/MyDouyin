package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// localCreatorHeader draws the compact TA的作品 header when a row avatar was
// pressed, or the full creator profile header when the name was pressed.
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
		a.localCreatorWorksHead(c, cr)
		return
	}
	ui.Row(c.Key("local-profile-head")).Padding(8, 24, 8, 24).Gap(18).AlignItems(ui.Center).Children(func() {
		a.localCreatorAvatar(c, cr, 72)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tl(cr.Name)).FontSize(20).FontWeight(700).TextColor(pal.strong).SingleLine().Shrink(1).MinWidth(0)
				ui.Row(c).Height(22).PaddingX(8).Radius(6).AlignItems(ui.Center).Background(pal.pillBg).Children(func() {
					ui.Text(c, tl("本地博主")).FontSize(11.5).FontWeight(600).TextColor(pal.muted)
				})
			})
			ui.Row(c).Gap(18).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tl(fmt.Sprintf("作品 %d", cr.WorkCount))).FontSize(13).TextColor(pal.text)
				ui.Text(c, tl(fmt.Sprintf("合集 %d", len(cr.Collections)))).FontSize(13).TextColor(pal.text)
				ui.Text(c, tl(fmt.Sprintf("播放 %d 次", cr.PlayCount))).FontSize(13).TextColor(pal.faint)
			})
		})
	})
	tab := p.local.tab
	if tab != "作品" && tab != "合集" {
		tab = "作品"
	}
	ui.Row(c.Key("local-creator-tabs")).Padding(0, 24, 4, 24).AlignItems(ui.Center).Children(func() {
		(&settingsUI{c: c}).seg("local-creator-content", "主页内容", tab, []string{"作品", "合集"}, func(v string) {
			p.local.tab = v
			c.Invalidate()
		})
	})
}

func (a *app) localCreatorWorksHead(c *ui.Context, cr localCreator) {
	ui.Row(c.Key("local-works-head")).Padding(8, 24, 6, 24).Gap(12).AlignItems(ui.Center).Children(func() {
		a.localCreatorAvatar(c, cr, 44)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			nb := ui.ButtonBase(c.Key("local-works-name:" + cr.ID)).Row().Height(24).AlignItems(ui.Center).
				FocusRing(false).Label(tl("@" + cr.Name))
			nb.Children(func() {
				ui.Text(c, tl("@"+cr.Name)).FontSize(15).FontWeight(700).
					TextColor(onOff(nb.Hovered(), pal.accent, pal.strong)).SingleLine()
			})
			if nb.Clicked() {
				a.openLocalCreator(cr.ID)
			}
			ui.Text(c, tl(fmt.Sprintf("%d 个作品 · 播放 %d 次", cr.WorkCount, cr.PlayCount))).
				FontSize(12).TextColor(pal.faint).SingleLine()
		})
	})
}

// localCreatorWorksView is the body shared by TA的作品 and the full creator
// profile: sort controls + the works grid, or the creator's 合集 tab.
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
	if p.local.kind == localPageCreator && p.local.tab == "合集" {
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
		return
	}
	ui.Column(c.Key("local-creator-works")).Grow(1).Shrink(1).MinWidth(0).Children(func() {
		ui.Row(c.Key("local-creator-sort")).Padding(0, 24, 8, 24).Gap(12).AlignItems(ui.Center).Children(func() {
			cur := onOff(l.sort == localSortLatest, "最新发布", "综合排序")
			if trSelect(c.Key("local-profile-sort"), &cur, []string{"综合排序", "最新发布"}).
				Width(112).Label(tl("本地排序")).Changed() {
				a.setLocalSort(onOff(cur == "最新发布", localSortLatest, localSortCombined))
			}
			ui.Text(c, tl(fmt.Sprintf("共 %d 个作品", len(p.list)))).FontSize(12).TextColor(pal.faint)
		})
		if len(p.list) == 0 {
			ui.Column(c.Key("local-creator-empty")).Grow(1).Center().Gap(14).Padding(0, 16, 80, 0).Children(func() {
				ui.Icon(c, iconFolder).Size(40, 40).TextColor(pal.faint)
				ui.Text(c, tl("还没有作品")).FontSize(14).TextColor(pal.muted)
			})
			return
		}
		w, _ := a.roomSize(c)
		inner := w - a.pageLeft() - 24 - barGutter - 16
		cols := max(2, int((inner+16)/(180+16)))
		rows := (len(p.list) + cols - 1) / cols
		p.gridList.KeepOffset = true
		a.registerBackToTopList(&p.gridList)
		ui.List(c.Key("local-profile-grid"), &p.gridList, rows+1, func(row int) {
			if row == rows {
				ui.Row(c.Key("local-profile-foot")).Padding(24, 0, 32, 0).Justify(ui.Center).Children(func() {
					ui.Text(c, tl(fmt.Sprintf("共 %d 个作品", len(p.list)))).FontSize(12.5).TextColor(pal.faint)
				})
				return
			}
			ui.Row(c).Padding(0, 24, 26, 24).Gap(16).AlignItems(ui.Start).Children(func() {
				for j := range cols {
					if i := row*cols + j; i < len(p.list) {
						a.localProfileCard(c.Key(fmt.Sprint(i)), p, i, p.list[i]).Grow(1).Basis(0).MinWidth(0)
					} else {
						ui.Box(c).Grow(1).Basis(0).MinWidth(0)
					}
				}
			})
		}).Grow(1)
	})
}

func (a *app) localProfileCard(c *ui.Context, p *page, i int, s *slot) ui.Element {
	b := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Justify(ui.Start).Gap(7).
		FocusRing(false).Label(tl(s.v.Desc))
	b.Children(func() {
		a.localProfileCover(c, b.Hovered(), s)
		ui.Text(c, tl(s.v.Desc)).FontSize(13.5).TextColor(onOff(b.Hovered(), pal.strong, pal.text)).MaxLines(2)
		sub := ""
		if w, ok := a.localWorkOf(s.v.ID); ok {
			sub = "@" + w.CreatorName
			if !w.Mod.IsZero() {
				sub += " · " + w.Mod.Format("2006-01-02")
			}
		}
		ui.Text(c, tl(sub)).FontSize(11.5).TextColor(pal.faint).SingleLine()
	})
	if b.Clicked() {
		a.playLocalOrExternal(p, i)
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
