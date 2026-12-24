package app

import (
	"github.com/egoist/mygo/ui"
)

// localBiliMain renders MyBiLocal with the local tab's own private biliApp
// session, never calling MyBili's online view, auth sync or service calls.
func (a *app) localBiliMain(c *ui.Context) {
	b := a.ensureBili()
	if b.svc != nil || b.img == nil {
		// Never let MyBili's online session leak into MyBiLocal.
		b = newLocalBiliSession(a)
		if t := a.browserActiveTab(); t != nil && t.mode == modeBiLocal {
			t.bili = b
		}
		a.bili = b
	}
	_, winH := a.roomSize(c)
	root := ui.Box(c.Key("bili-local-root")).Fill()
	root.Children(func() {
		a.mainVideo.background(c, pal.bg)
		a.topRight(c)
		ui.Column(c.Key("bili-shell")).Fill().Children(func() {
			a.localBiliTopBar(c, b)
			ui.Column(c.Key("bili-main-body")).Grow(1).MinHeight(0).PaddingStart(a.pageLeft()).Children(func() {
				if top := b.top(); top != nil {
					switch top.kind {
					case biliPageSpace:
						if top.localSpace != nil {
							a.biliLocalSpaceView(c, b, top.localSpace)
						}
					case biliPagePlayer:
						if b.player != nil && b.player.localMedia {
							a.biliEnsurePlayerResumed()
							a.biliPlayerView(c, b, top)
						}
					}
					return
				}
				a.biliLocalView(c, b)
			})
		})
		a.localBiliDock(c, winH)
		a.renderDockBackToTop(c)
		a.biliLocalFavDialog(c)
	})
}

func (a *app) localBiliTopBar(c *ui.Context, b *biliApp) {
	ui.Row(c.Key("local-bili-topbar")).Height(topBarHeight).Padding(0, 8, 0, brandBarLeft()).Gap(4).AlignItems(ui.Center).DragWindow().Children(func() {
		a.topLeft(c, "local-bili-top-left", func() {
			if top := b.top(); top != nil {
				if iconButton(c.Key("local-bili-back"), iconBack, 18, pal.muted, "返回").Clicked() {
					a.biliPop()
				}
				title := top.title
				if top.kind == biliPageSpace && top.localSpace != nil {
					title = "@" + top.localSpace.creator.Name
				}
				ui.Text(c, tl(title)).FontSize(15).FontWeight(600).TextColor(pal.text).SingleLine().Shrink(1).MinWidth(0).MaxWidth(240)
			} else {
				a.brandSwitcher(c)
			}
		})
	})
}
