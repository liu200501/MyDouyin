package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"douyin/internal/dy"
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

// localFollowingView is 本地's root: one foldable group per configured root
// directory, with a row per creator inside (info on the left, previews right).
func (a *app) localFollowingView(c *ui.Context, p *page) {
	l := &a.lv
	a.localRootTab()
	if !l.following.loaded && !l.following.loading {
		a.loadLocalFollowing()
	}
	groups := map[string][]int{}
	for i, s := range p.list {
		if w, ok := a.localWorkOf(s.v.ID); ok {
			groups[w.CreatorID] = append(groups[w.CreatorID], i)
		}
	}
	if p.local != nil && p.local.kind == localPageFollow {
		ui.Scroll(c.Key("local-follow-creators")).Grow(1).Shrink(1).MinWidth(0).Gap(12).
			Padding(4, barGutter, 20, 24).Children(func() {
			for _, cr := range a.localDisplayCreators() {
				if a.localIsFollowed(cr.ID) {
					a.localFollowingCreatorRow(c, p, cr, groups[cr.ID])
				}
			}
		})
		return
	}
	ui.Scroll(c.Key("local-following-rows")).Grow(1).Shrink(1).MinWidth(0).Gap(12).
		Padding(4, barGutter, 20, 24).Children(func() {
		if l.following.loading && !l.following.loaded {
			ui.Column(c).Grow(1).Center().Padding(0, 0, 80, 0).Children(func() {
				ui.Text(c, tl("正在读取本地视频…")).FontSize(14).TextColor(pal.muted)
			})
			return
		}
		roots := a.localRootGroups()
		if len(roots) == 0 && len(l.following.creators) == 0 && len(l.following.folders) == 0 && l.following.loaded {
			ui.Column(c.Key("local-following-empty")).Grow(1).Center().Gap(14).Padding(0, 16, 80, 0).Children(func() {
				ui.Icon(c, iconFolder).Size(40, 40).TextColor(pal.faint)
				ui.Text(c, tl("把名字以 @ 开头的文件夹加进来，就会按博主显示在这里")).FontSize(14).TextColor(pal.muted)
			})
			return
		}
		// In browser tab mode the root directory lives in the lower half of the
		// side tab bar; classic mode keeps it above these rows.
		sel, _ := a.selectedRootGroup(roots)
		if !a.browserLocalRootsVisible() {
			for _, g := range roots {
				a.localRootDirRow(c, g, sel.Key == g.Key)
			}
		}
		a.localRootGroupBody(c, p, sel, groups)
	})
}

// localFollowSplitView is MyDyLocal 关注: the followed creators on the left,
// and the video playback stage on the right. Without a creator selected it
// plays all local videos in modification-time order; clicking a creator filters
// to their works and highlights it, clicking again cancels the filter.
func (a *app) localFollowSplitView(c *ui.Context, p *page) {
	l := &a.lv
	if !l.following.loaded && !l.following.loading {
		a.loadLocalFollowing()
	}
	if p.local == nil {
		p.local = &localPageState{kind: localPageFollow}
	}
	ui.Row(c.Key("local-follow-split")).Grow(1).MinHeight(0).MinWidth(0).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c.Key("local-follow-ups")).Width(220).Shrink(0).Margin(0, 0, 16, 12).Radius(10).Clip().
			Background(pal.raised).Border(1, pal.cardBorder).Children(func() {
			ui.Scroll(c.Key("local-follow-ups-scroll")).Grow(1).MinHeight(0).FillWidth().Padding(6).Gap(2).Children(func() {
				row := func(id, name string, cr *localCreator) {
					active := p.local.creatorID == id
					btn := ui.ButtonBase(c.Key("local-follow-up:"+id)).Row().Height(42).PaddingX(10).Gap(10).
						Radius(6).AlignItems(ui.Center).FocusRing(false).Label(tl(name)).Tooltip(tl(name))
					btn.Background(onOff(active || btn.Hovered(), pal.accent.Alpha(0.14), ui.Transparent))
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
						p.local.creatorID = onOff(active, "", id)
						a.refresh(p)
					}
				}
				row("", "全部关注", nil)
				for _, cr := range a.localDisplayCreators() {
					if a.localIsFollowed(cr.ID) {
						cr := cr
						row(cr.ID, cr.Name, &cr)
					}
				}
			})
		})
		ui.Column(c.Key("local-follow-stage-col")).Grow(1).Basis(0).MinWidth(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			if len(p.list) == 0 && !p.fetching {
				ui.Column(c).Grow(1).Center().Children(func() {
					ui.Text(c, tl("这些文件夹里没有视频")).FontSize(14).TextColor(pal.muted)
				})
				return
			}
			a.stage(c, p)
		})
	})
}

func (a *app) localFollowingCreatorRow(c *ui.Context, p *page, cr localCreator, idxs []int) {
	const leftW float32 = 236
	const rowPad float32 = 14
	const rowGap float32 = 14
	w, _ := a.roomSize(c)
	inner := w - a.pageLeft() - 24 - barGutter - 16
	rightW := max(float32(160), inner-leftW-rowGap-rowPad*2)
	n := len(idxs)
	if n > 6 {
		n = 6
	}
	target := float32(164)
	fit := max(1, int((rightW+12)/(target+12)))
	if n > fit {
		n = fit
	}
	cardW := float32(192)
	if n > 0 {
		cardW = min(target, (rightW-12*float32(n-1))/float32(n))
	}
	ui.Row(c.Key("local-row:"+cr.ID)).Padding(rowPad).Gap(rowGap).AlignItems(ui.Start).
		Radius(12).Background(pal.raised).Border(1, pal.cardBorder).Children(func() {
		ui.Row(c.Key("local-row-info:" + cr.ID)).Width(leftW).Shrink(0).Gap(12).AlignItems(ui.Center).Children(func() {
			ab := ui.ButtonBase(c.Key("local-row-avatar:"+cr.ID)).Size(56, 56).Radius(28).
				FocusRing(false).Label(tl("查看 TA 的作品"))
			ab.Children(func() { a.localCreatorAvatar(c, cr, 56) })
			if ab.Clicked() {
				a.openLocalInNewTab(modeDyLocal, func() { a.openLocalCreatorWorks(cr.ID) })
			}
			nb := ui.ButtonBase(c.Key("local-row-name:" + cr.ID)).Grow(1).Shrink(1).MinWidth(0).
				Column().AlignItems(ui.Start).Justify(ui.Center).Gap(5).FocusRing(false).Label(tl(cr.Name))
			nb.Children(func() {
				ui.Text(c, tl(cr.Name)).FontSize(15.5).FontWeight(700).
					TextColor(onOff(nb.Hovered(), pal.accent, pal.strong)).SingleLine()
				stats := fmt.Sprintf("%d 个作品 · %d 个合集", cr.WorkCount, len(cr.Collections))
				ui.Text(c, tl(stats)).FontSize(12).TextColor(pal.faint).MaxLines(2)
				if cr.PlayCount > 0 {
					ui.Text(c, tl(fmt.Sprintf("播放 %d 次", cr.PlayCount))).FontSize(11.5).TextColor(pal.faint).SingleLine()
				}
			})
			if nb.Clicked() {
				a.openLocalInNewTab(modeDyLocal, func() { a.openLocalCreator(cr.ID) })
			}
			followed := a.localIsFollowed(cr.ID)
			fb := ui.ButtonBase(c.Key("local-follow:"+cr.ID)).Size(26, 26).Radius(13).Shrink(0).
				Center().FocusRing(false).Label(tl(onOff(followed, "已关注", "关注")))
			fb.Background(onOff(followed, pal.pillBg, pal.accent))
			fb.Children(func() { ui.Icon(c, onOff(followed, iconCheck, iconPlus)).Size(13, 13).TextColor(white) })
			if fb.Clicked() {
				on := a.localToggleFollow(cr.ID)
				a.toast = onOff(on, "已关注", "已取消关注")
			}
		})
		ui.Row(c.Key("local-row-preview:" + cr.ID)).Grow(1).Shrink(1).MinWidth(0).Gap(12).
			AlignItems(ui.Start).Children(func() {
			if len(idxs) == 0 {
				ui.Text(c, tl("当前筛选下没有作品")).FontSize(12.5).TextColor(pal.faint)
				return
			}
			for _, i := range idxs[:n] {
				a.localRowPreviewCard(c, p, i, p.list[i], cardW)
			}
		})
	})
}

func (a *app) localRowPreviewCard(c *ui.Context, p *page, i int, s *slot, width float32) ui.Element {
	b := ui.ButtonBase(c.Key("local-row-card:" + s.v.ID)).Width(width).Column().Gap(6).
		AlignItems(ui.Stretch).FocusRing(false).Label(tl(s.v.Desc))
	b.Children(func() {
		a.localProfileCover(c, b.Hovered(), s)
		ui.Text(c, tl(s.v.Desc)).FontSize(12.5).
			TextColor(onOff(b.Hovered(), pal.strong, pal.text)).MaxLines(2)
	})
	if b.Clicked() {
		a.openLocalInNewTab(modeDyLocal, func() {
			if a.browser.on {
				q := a.localPageCopy()
				a.root(q)
				a.playLocalOrExternal(q, i)
			} else {
				a.playLocalOrExternal(p, i)
			}
		})
	}
	return b
}

func (a *app) localFollowingFolderRow(c *ui.Context, f dy.Video) {
	sub := tl("本地文件夹")
	if isOpenListLibID(f.ID) {
		sub = tl("OpenList 网盘")
	}
	b := ui.ButtonBase(c.Key("local-folder-row:" + f.ID)).Row().Height(54).PaddingX(14).Radius(10).
		Gap(10).AlignItems(ui.Center).FocusRing(false).Label(tl("打开 " + f.Desc))
	b.Background(pal.raised).Border(1, pal.cardBorder)
	if b.Hovered() {
		b.Background(pal.hover)
	}
	b.Children(func() {
		ui.Icon(c, iconFolder).Size(24, 24).TextColor(pal.muted)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Text(c, tl(f.Desc)).FontSize(13.5).FontWeight(600).
				TextColor(onOff(b.Hovered(), pal.accent, pal.text)).SingleLine()
			ui.Text(c, tl(sub)).FontSize(11.5).TextColor(pal.faint).SingleLine()
		})
	})
	if b.Clicked() {
		a.openLocalEntry(f.ID)
	}
}

// localProfileCover is a clean cover for the creator rows and profile grid:
// no engagement data, just the video's frame (or its gradient before one is
// ready).
func (a *app) localProfileCover(c *ui.Context, hovered bool, s *slot) ui.Element {
	info := a.localCardInfo(s.v)
	tint := localTint(info.tint)
	box := ui.Box(c).AspectRatio(portraitCovers.ratio()).Radius(9).Clip().
		Gradient(tint[0], tint[1], 160)
	box.Children(func() {
		im := a.localImg
		if im == nil {
			im = a.img
		}
		if im != nil {
			var bmp *ui.Bitmap
			if info.remote {
				if s.v.Cover != "" {
					bmp = im.getKeyed(info.key, s.v.Cover, thumbEdge)
				}
			} else {
				bmp = im.getSized(localThumbURL(info.key), thumbEdge)
			}
			if bmp != nil {
				ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
			}
		}
		if hovered {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Background(ui.RGBA(255, 255, 255, 0.07))
		}
	})
	return box
}
