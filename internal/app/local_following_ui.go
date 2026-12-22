package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) localCreatorAvatar(c *ui.Context, cr localCreator, size float32) {
	if a.img != nil && cr.Avatar != "" {
		a.avatar(c, pal, cr.Avatar, cr.Name, size)
		return
	}
	box := ui.Box(c).Size(size, size).Radius(size / 2).Clip().Background(pal.press).Center()
	box.Children(func() {
		ch := "?"
		if r := []rune(cr.Name); len(r) > 0 {
			ch = strings.ToUpper(string(r[0]))
		}
		ui.Text(c, tl(ch)).FontSize(size * 0.42).FontWeight(700).TextColor(pal.muted)
	})
}

// localFollowingView is 本地 in pixiv-following style: creator info on the
// left and their latest works on the right.
func (a *app) localFollowingView(c *ui.Context, p *page) {
	l := &a.lv
	if !l.following.loaded && !l.following.loading {
		a.loadLocalFollowing()
	}
	a.localFollowingSidebar(c)
	a.localFollowingWorks(c, p)
}

func (a *app) localFollowingSidebar(c *ui.Context) {
	l := &a.lv
	ui.Scroll(c.Key("local-following-side")).Width(248).Shrink(0).Gap(12).Padding(2, 8, 20, 0).Children(func() {
		creators := a.localDisplayCreators()
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("博主")).FontSize(13).FontWeight(700).TextColor(pal.strong)
			ui.Text(c, fmt.Sprintf("%d", len(creators))).FontSize(12).TextColor(pal.faint)
		})
		if l.following.loading && !l.following.loaded {
			ui.Text(c, tl("正在读取本地视频…")).FontSize(12.5).TextColor(pal.muted)
		}
		if len(creators) == 0 && l.following.loaded {
			ui.Text(c, tl("还没有 @ 开头的博主文件夹")).FontSize(12.5).TextColor(pal.muted)
		}
		for _, cr := range creators {
			cr := cr
			b := ui.ButtonBase(c.Key("local-creator:" + cr.ID)).Height(58).PaddingX(8).Radius(10).Gap(10).
				AlignItems(ui.Center).Row().FocusRing(false).Label(tl(cr.Name))
			if b.Hovered() {
				b.Background(pal.hover)
			}
			b.Children(func() {
				a.localCreatorAvatar(c, cr, 40)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, tl(cr.Name)).FontSize(13.5).FontWeight(600).TextColor(pal.strong).SingleLine()
					ui.Text(c, tl(fmt.Sprintf("%d 个作品 · %d 个合集", cr.WorkCount, len(cr.Collections)))).
						FontSize(11.5).TextColor(pal.faint).SingleLine()
				})
			})
			if b.Clicked() {
				a.openLocalCreator(cr.ID)
			}
		}
		if len(l.following.folders) > 0 {
			ui.Box(c).Height(1).Background(pal.hairline).Margin(6, 0, 2, 0)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tl("文件夹")).FontSize(13).FontWeight(700).TextColor(pal.strong)
				ui.Text(c, fmt.Sprintf("%d", len(l.following.folders))).FontSize(12).TextColor(pal.faint)
			})
			for _, f := range l.following.folders {
				f := f
				sub := tl("本地文件夹")
				if isOpenListLibID(f.ID) {
					sub = tl("OpenList 网盘")
				}
				b := ui.ButtonBase(c.Key("local-folder:" + f.ID)).Height(46).PaddingX(8).Radius(10).Gap(9).
					AlignItems(ui.Center).Row().FocusRing(false).Label(tl(f.Desc))
				if b.Hovered() {
					b.Background(pal.hover)
				}
				b.Children(func() {
					ui.Icon(c, iconFolder).Size(22, 22).TextColor(pal.muted)
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
						ui.Text(c, tl(f.Desc)).FontSize(13).FontWeight(500).TextColor(pal.text).SingleLine()
						ui.Text(c, tl(sub)).FontSize(11).TextColor(pal.faint).SingleLine()
					})
				})
				if b.Clicked() {
					a.openLocalEntry(f.ID)
				}
			}
		}
	})
}

func (a *app) localFollowingWorks(c *ui.Context, p *page) {
	l := &a.lv
	ui.Column(c.Key("local-following-works")).Grow(1).Shrink(1).MinWidth(0).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tl("作品预览")).FontSize(13).FontWeight(700).TextColor(pal.strong)
			ui.Text(c, fmt.Sprintf("%d", len(p.list))).FontSize(12).TextColor(pal.faint)
		})
		if l.following.loading && !l.following.loaded {
			ui.Column(c).Grow(1).Center().Padding(0, 0, 80, 0).Children(func() {
				ui.Text(c, tl("正在读取本地视频…")).FontSize(14).TextColor(pal.muted)
			})
			return
		}
		if len(p.list) == 0 {
			hint := tl("还没有作品")
			if len(l.following.creators) == 0 && len(l.following.folders) == 0 {
				hint = tl("把名字以 @ 开头的文件夹加进来，就会按博主显示在这里")
			} else if l.filter.category != "" {
				hint = fmt.Sprintf("这个分类里还没有视频，刷视频时按 %s 加进来", a.bound(actLocalCategory).name)
			} else if l.filter.shelf == localLiked {
				hint = tl("还没有喜欢的本地视频")
			} else if l.filter.shelf == localSaved {
				hint = tl("还没有收藏的本地视频")
			}
			ui.Column(c.Key("local-following-empty")).Grow(1).Center().Gap(14).Padding(0, 16, 80, 0).Children(func() {
				ui.Icon(c, iconFolder).Size(40, 40).TextColor(pal.faint)
				ui.Text(c, tl(hint)).FontSize(14).TextColor(pal.muted)
			})
			return
		}
		w, _ := a.roomSize(c)
		inner := w - a.pageLeft() - 24 - barGutter - 16 - 248 - 16
		cols := max(2, int((inner+16)/(180+16)))
		rows := (len(p.list) + cols - 1) / cols
		p.gridList.KeepOffset = true
		a.registerBackToTopList(&p.gridList)
		ui.List(c.Key("local-following-list"), &p.gridList, rows+1, func(row int) {
			if row == rows {
				ui.Row(c.Key("local-following-foot")).Padding(24, 0, 32, 0).Justify(ui.Center).Children(func() {
					ui.Text(c, tl(fmt.Sprintf("共 %d 个作品", len(p.list)))).FontSize(12.5).TextColor(pal.faint)
				})
				return
			}
			ui.Row(c).Padding(0, 0, 26, 0).Gap(16).AlignItems(ui.Start).Children(func() {
				for j := range cols {
					if i := row*cols + j; i < len(p.list) {
						a.localWorkCard(c.Key(fmt.Sprint(i)), p, i, p.list[i]).Grow(1).Basis(0).MinWidth(0)
					} else {
						ui.Box(c).Grow(1).Basis(0).MinWidth(0)
					}
				}
			})
		}).Grow(1).Padding(4, 0, 0, 0)
	})
}

func (a *app) localWorkCard(c *ui.Context, p *page, i int, s *slot) ui.Element {
	info := a.localCardInfo(s.v)
	w, has := a.localWorkOf(s.v.ID)
	b := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Justify(ui.Start).Gap(8).FocusRing(false).Label(tl(s.v.Desc))
	b.Children(func() {
		a.localCardCover(c, b.Hovered(), s, info)
		ui.Text(c, tl(s.v.Desc)).FontSize(14).TextColor(onOff(b.Hovered(), pal.strong, pal.text)).MaxLines(2)
		sub := info.dir
		if has {
			sub = w.CreatorName
			if w.Collection != "" {
				sub += " · 合集 · " + w.Collection
			}
		}
		ui.Text(c, tl(sub)).FontSize(12).TextColor(pal.faint).SingleLine()
	})
	if b.Clicked() {
		a.play(p, i)
	}
	return b
}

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
	ui.Row(c).Padding(8, 24, 12, 24).Gap(18).AlignItems(ui.Center).Children(func() {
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
	if len(cr.Collections) > 0 {
		ui.Column(c.Key("local-creator-collections")).Padding(0, 24, 10, 24).Gap(8).Children(func() {
			ui.Text(c, tl("合集")).FontSize(13).FontWeight(700).TextColor(pal.strong)
			ui.ScrollHorizontal(c.Key("local-creator-collection-cards")).Gap(12).Height(132).Children(func() {
				for _, col := range cr.Collections {
					col := col
					a.localCollectionCard(c, cr, col)
				}
			})
		})
	}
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
