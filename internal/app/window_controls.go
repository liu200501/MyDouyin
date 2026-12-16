package app

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// On Windows the main window is frameless, so the app draws its own window
// controls over the top-right corner: the same 46 DIP cells and 36x28 DIP
// rounded backplates that Windows 11's caption buttons use, so the existing
// top-bar insets and dialogs keep clear of them.
const (
	windowControlW     = 46
	windowControlPillW = 36
	windowControlPillH = 28
	windowControlPillR = 6
	windowControlsW    = windowControlW * 3
)

var (
	windowGlyphMin     = windowGlyph(`<path d="M1 5.5h8"/>`)
	windowGlyphMax     = windowGlyph(`<rect x="1.5" y="1.5" width="7" height="7"/>`)
	windowGlyphRestore = windowGlyph(`<path d="M2.5 7.5V2.5h5"/><rect x="1.5" y="4" width="5.5" height="4.5"/>`)
	windowGlyphClose   = windowGlyph(`<path d="m1.25 1.25 7.5 7.5M8.75 1.25l-7.5 7.5"/>`)
)

func windowGlyph(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

// customWindowControls reports whether the app draws the window's own
// minimize, maximize and close buttons: Windows' main window is frameless;
// other platforms keep their native controls, and full screen hides them.
func (a *app) customWindowControls() bool {
	return runtime.GOOS == "windows" && a.win != nil && !a.fullScreen()
}

// windowControls draws the custom window buttons over every view and dialog.
// While 清屏 hides them over a player, they stay in place taking the pointer,
// so moving into the top-right corner brings them back as native ones did.
func (a *app) windowControls(c *ui.Context) {
	if !a.customWindowControls() {
		return
	}
	row := ui.Row(c.Key("window-controls")).Absolute().Top(0).Right(0).Height(topBarHeight).
		AlignItems(ui.Center).ZIndex(120)
	_, _, over := row.PointerPosition()
	concealed := a.buttonsHide && !over
	row.Children(func() {
		a.windowControlButton(c, "win-min", windowGlyphMin, "最小化窗口", concealed, false, false, func() {
			a.win.Minimize()
		})
		icon, label := windowGlyphMax, "最大化窗口"
		if a.win.IsMaximized() {
			icon, label = windowGlyphRestore, "还原窗口"
		}
		a.windowControlButton(c, "win-max", icon, label, concealed, false, true, func() {
			a.win.ToggleMaximize()
		})
		a.windowControlButton(c, "win-close", windowGlyphClose, "关闭窗口", concealed, true, false, func() {
			a.win.Close()
		})
	})
}

func (a *app) windowControlButton(c *ui.Context, key string, icon *ui.SVG, label string, concealed, close, maximize bool, act func()) {
	b := ui.ButtonBase(c.Key(key)).Size(windowControlW, topBarHeight).Center().FocusRing(false).
		Label(tl(label)).Cursor(ui.CursorPointer)
	if maximize {
		b.MaximizeButton()
	}
	ink := ui.RGBA(0, 0, 0, 0.89)
	if pal.dark {
		ink = ui.RGBA(255, 255, 255, 1)
	}
	back, fore := ui.Transparent, ui.Transparent
	if !concealed {
		switch {
		case close && b.Pressed():
			back, fore = ui.RGBA(0xc4, 0x2b, 0x1c, 0.8), ui.RGBA(255, 255, 255, 1)
		case close && b.Hovered():
			back, fore = ui.Hex("#c42b1c"), ui.RGBA(255, 255, 255, 1)
		case b.Hovered() && b.Pressed():
			back, fore = ink.Alpha(0.2), ink
		case b.Hovered():
			back, fore = ink.Alpha(0.1), ink
		default:
			fore = ink
		}
	}
	if b.Clicked() && act != nil {
		act()
	}
	b.Children(func() {
		ui.Box(c).Size(windowControlPillW, windowControlPillH).Radius(windowControlPillR).Center().
			Background(back).Children(func() {
			ui.Icon(c, icon).Size(10, 10).TextColor(fore)
		})
	})
}
