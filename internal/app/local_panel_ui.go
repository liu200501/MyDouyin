package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"douyin/internal/dy"
)

func (a *app) toggleLocalWorksPanel(creatorID string) {
	l := &a.lv
	if l.panel.open && l.panel.creatorID == creatorID {
		l.panel.open = false
		l.panel.hidden = true
		return
	}
	l.panel.hidden = false
	l.panel.open, l.panel.creatorID = true, creatorID
	a.localState().localInfoOpen = false
	// Do not replace the whole ui.ListState here: a click inside the panel's
	// ui.List can call this while that list is building its rows, and zeroing
	// ListState.frame would nil out the frame's own state pointer.
	l.panel.list.HoldPlace()
	l.panel.list.ScrollTo(0, ui.Start)
}

func (a *app) closeLocalWorksPanel() {
	a.lv.panel.open = false
	a.lv.panel.hidden = false
}

func (a *app) dismissLocalWorksPanel() {
	a.lv.panel.open = false
	a.lv.panel.hidden = true
}

func (a *app) autoOpenLocalWorksPanel(v dy.Video) {
	l := &a.lv
	w, ok := l.following.workIndex[v.ID]
	if !ok || w.CreatorID == "" {
		return
	}
	if _, ok := a.localCreatorByID(w.CreatorID); !ok {
		return
	}
	l.panel.hidden = false
	l.panel.open, l.panel.creatorID = true, w.CreatorID
	l.panel.list.HoldPlace()
	l.panel.list.ScrollTo(0, ui.Start)
}

func (a *app) localWorksPanelView(c *ui.Context, p *page, panelW float32) {
	l := &a.lv
	cr, ok := a.localCreatorByID(l.panel.creatorID)
	if !ok {
		l.panel.open = false
		return
	}
	panel := a.panelWidth(ui.Column(c.Key("local-works-panel")).Radius(12).Clip().
		Background(pal.raised), panelW)
	panel.Border(1, pal.cardBorder)
	panel.Children(func() {
		ui.Row(c.Key("local-panel-tabs")).Padding(10, 8, 6, 14).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(4).AlignItems(ui.Start).Children(func() {
				ui.Text(c, tl("TA的作品")).FontSize(13.5).FontWeight(700).TextColor(pal.strong)
				ui.Box(c).Width(14).Height(2).Radius(1).Background(pal.accent)
			})
			ui.Text(c, tl("评论")).FontSize(13.5).FontWeight(500).TextColor(pal.muted)
			ui.Text(c, tl("相关推荐")).FontSize(13.5).FontWeight(500).TextColor(pal.muted)
			ui.Box(c).Grow(1)
			if iconButton(c.Key("local-panel-close"), iconClose, 15, pal.muted, "关闭").Clicked() {
				a.dismissLocalWorksPanel()
			}
		})
		ui.Row(c.Key("local-panel-head")).Padding(10, 12, 12, 12).Gap(10).AlignItems(ui.Center).Children(func() {
			who := ui.ButtonBase(c.Key("local-panel-who")).Row().Gap(10).Grow(1).Shrink(1).MinWidth(0).
				AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Cursor(ui.CursorPointer).
				Label(tl("查看 " + cr.Name + " 的主页"))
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
		})
		a.localWorksSortRow(c, p, 12)
		vs, _ := a.localCreatorPager(cr.ID, "")()
		if len(vs) == 0 {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, tl("还没有作品")).FontSize(13).TextColor(pal.muted)
			})
			return
		}
		const pad, gap = 12, 4
		cellW := float32(int((panelW - 2*pad - 2*gap) / 3))
		rows := (len(vs) + 2) / 3
		playingID := ""
		if p.idx >= 0 && p.idx < len(p.list) {
			playingID = p.list[p.idx].v.ID
		}
		l.panel.list.KeepOffset = true
		ui.List(c.Key("local-panel-list"), &l.panel.list, rows+1, func(row int) {
			if row == rows {
				ui.Row(c.Key("local-panel-foot")).Padding(14, 0, 20, 0).Justify(ui.Center).Children(func() {
					ui.Text(c, tl(fmt.Sprintf("共 %d 个作品", len(vs)))).FontSize(12).TextColor(pal.faint)
				})
				return
			}
			ui.Row(c).Padding(0, pad, gap, pad).Gap(gap).Children(func() {
				for j := 0; j < 3; j++ {
					i := row*3 + j
					if i >= len(vs) {
						continue
					}
					v := vs[i]
					a.localPanelCell(c, v, cellW, v.ID == playingID, func() {
						a.playLocalPanelVideo(p, v)
					})
				}
			})
		}).Grow(1)
	})
}

func (a *app) localPanelCell(c *ui.Context, v dy.Video, width float32, playing bool, play func()) ui.Element {
	b := ui.ButtonBase(c.Key("local-panel-cell:"+v.ID)).Size(width, width*4/3).Radius(6).
		Clip().Background(pal.press).FocusRing(false).Cursor(ui.CursorPointer).Label(tl(v.Desc))
	if playing {
		b.Border(2, pal.accent)
	}
	b.Children(func() {
		coverURL := v.Cover
		if isLocalVideo(v) && !isOpenListLocal(v) {
			coverURL = localThumbURL(localVideoPath(v))
		}
		im := a.localImg
		if im == nil {
			im = a.img
		}
		var bmp *ui.Bitmap
		if isLocalVideo(v) && !isOpenListLocal(v) {
			bmp = im.getSized(localThumbURL(localVideoPath(v)), thumbEdge)
		} else if v.Cover != "" {
			bmp = im.getKeyed(localVideoPath(v), coverURL, thumbEdge)
		} else {
			bmp = im.getSized(coverURL, thumbEdge)
		}
		if bmp != nil {
			ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
		}
		if playing {
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(6).
				Background(workPlayingShade).Children(func() {
				a.playingBars(c)
				ui.Text(c, tl("播放中")).FontSize(12).FontWeight(600).TextColor(white).SingleLine()
			})
		} else if b.Hovered() {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(255, 255, 255, 0.08))
		}
	})
	if b.Clicked() {
		play()
	}
	return b
}

func (a *app) playLocalPanelVideo(p *page, v dy.Video) {
	for i, s := range p.list {
		if s.v.ID == v.ID {
			a.localPlayVideo(p, i)
			return
		}
	}
	s := &slot{v: v}
	if _, _, ok := parseOpenListVideoID(v.ID); ok {
		s.resolve = a.resolveOpenListVideo
	}
	p.list = append(p.list, s)
	a.localPlayVideo(p, len(p.list)-1)
}
