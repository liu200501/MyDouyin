package app

import (
	"testing"

	"douyin/internal/dy"
	"github.com/egoist/mygo/ui"
)

// fakeSizedWindow is a window that keeps what the layout asks of it.
type fakeSizedWindow struct {
	maximized, fullScreen, minimized bool
	sizes                            [][2]int
}

func (w *fakeSizedWindow) IsMaximized() bool       { return w.maximized }
func (w *fakeSizedWindow) IsFullScreen() bool      { return w.fullScreen }
func (w *fakeSizedWindow) IsMinimized() bool       { return w.minimized }
func (w *fakeSizedWindow) SetMinimumSize(int, int) {}
func (w *fakeSizedWindow) SetSize(width, height int) {
	w.sizes = append(w.sizes, [2]int{width, height})
}

// #1007: the window's size is the user's, not the layout's. A window
// maximized while 推荐 plays, then restored too small for the regular layout
// (网页全屏 comes on by itself), keeps its size when 网页全屏 is left by hand.
func TestWindowSizeLeavingTheaterKeepsTheUsersSize(t *testing.T) {
	a := withRoots(&app{pages: []*page{stub("推荐", 3)}})
	win := &fakeSizedWindow{}
	a.syncWindowSize(win, 1200, 800, 1) // the user's window
	win.maximized = true
	a.syncWindowSize(win, 1920, 1040, 1)
	win.maximized = false
	a.syncWindowSize(win, 900, 560, 1) // restored, smaller than the regular layout needs
	if !a.theater || !a.autoTheater {
		t.Fatalf("shrunk while playing: theater %v, auto %v, want 网页全屏 on its own", a.theater, a.autoTheater)
	}
	if len(win.sizes) != 0 {
		t.Fatalf("in 网页全屏 the window was sized %v", win.sizes)
	}

	a.escape() // out of 网页全屏, as Esc or a back press does
	a.syncWindowSize(win, 900, 560, 1)
	if len(win.sizes) != 0 {
		t.Fatalf("out of 网页全屏 the window was sized %v, want it kept", win.sizes)
	}
}

// #1007: a maximized window whose view is smaller than the regular layout
// (a small display, or 界面大小 zoomed) is never resized, whether maximized
// or restored.
func TestWindowSize1007MaximizedWindowIsNeverSized(t *testing.T) {
	a := withRoots(&app{pages: []*page{stub("推荐", 3)}})
	win := &fakeSizedWindow{}
	a.syncWindowSize(win, 1200, 800, 1)
	win.maximized = true
	a.syncWindowSize(win, 1024, 550, 1.25)
	if !a.theater {
		t.Fatal("a maximized window too small for the layout: no 网页全屏 while playing")
	}
	a.escape()
	for range 3 {
		a.syncWindowSize(win, 1024, 550, 1.25)
	}
	if len(win.sizes) != 0 {
		t.Fatalf("the maximized window was sized %v", win.sizes)
	}

	win.maximized = false // restored by the user: still never sized
	a.syncWindowSize(win, 1024, 550, 1.25)
	if len(win.sizes) != 0 {
		t.Fatalf("restored, the window was sized %v, want it kept", win.sizes)
	}
}

// A full-screen window's frame is not the regular layout's size either.
func TestWindowSize1007FullScreenFrameIsNotTheRegularSize(t *testing.T) {
	a := withRoots(&app{pages: []*page{stub("推荐", 3)}})
	win := &fakeSizedWindow{}
	a.syncWindowSize(win, 1200, 800, 1)
	win.fullScreen = true
	a.syncWindowSize(win, 1920, 1080, 1) // a frame before 网页全屏 follows full screen
	if a.regularSize != [2]int{1200, 800} {
		t.Fatalf("regular size = %v after full screen, want the normal window's 1200x800", a.regularSize)
	}
}

// A window snapped to the right third of a three-way split is narrower than
// the regular layout. The video fills it (网页全屏) and comments open over it.
// Esc closes the comments first and keeps 网页全屏; a second Esc leaves 网页全屏.
// Neither resizes the window, which stays the size the user gave it.
func TestRightThirdCommentsEscapeClosesPanelWithoutResizingWindow(t *testing.T) {
	t.Parallel()
	p := stub("推荐", 1)
	ready(t, p.list[0])
	a := withRoots(&app{mode: modeDouyin, pages: []*page{p}})
	tt := newTesterSized(a, 640, 1000)
	tt.Frame()
	tt.Frame()
	if !a.theater || !a.autoTheater {
		t.Fatalf("narrow window while playing: theater %v, auto %v, want 网页全屏", a.theater, a.autoTheater)
	}
	a.sheet = &sheet{v: p.list[0].v, total: 1, done: true, items: []dy.Comment{{Author: "甲", Text: "评论"}}}
	tt.Frame()
	if a.sheet == nil {
		t.Fatal("comments did not stay open")
	}
	win := &fakeSizedWindow{}
	a.syncWindowSize(win, 640, 1000, 1)

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	a.syncWindowSize(win, 640, 1000, 1)
	if a.sheet != nil {
		t.Fatal("Esc did not close the comments")
	}
	if !a.theater {
		t.Fatal("closing the comments left 网页全屏")
	}
	if len(win.sizes) != 0 {
		t.Fatalf("closing the comments resized the window %v", win.sizes)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	a.syncWindowSize(win, 640, 1000, 1)
	if a.theater {
		t.Fatal("second Esc did not leave 网页全屏")
	}
	if len(win.sizes) != 0 {
		t.Fatalf("leaving 网页全屏 resized the window %v", win.sizes)
	}
}
