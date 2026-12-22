package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestBiliSlippyWheelFilter(t *testing.T) {
	var st biliSlippyWheelState
	t0 := time.Unix(100, 0)
	if dir, ok := st.feed(ui.InputEvent{Kind: ui.InputScroll, DY: -120, Time: t0}); !ok || dir != -1 {
		t.Fatalf("first notch = %d, %v", dir, ok)
	}
	if _, ok := st.feed(ui.InputEvent{Kind: ui.InputScroll, DY: -120, Time: t0.Add(20 * time.Millisecond)}); ok {
		t.Fatal("a second notch inside the minimum gap fired")
	}
	if dir, ok := st.feed(ui.InputEvent{Kind: ui.InputScroll, DY: 120, Time: t0.Add(200 * time.Millisecond)}); !ok || dir != 1 {
		t.Fatalf("reversed notch = %d, %v", dir, ok)
	}
	var precise biliSlippyWheelState
	if _, ok := precise.feed(ui.InputEvent{Kind: ui.InputScroll, DY: -30, Precise: true, Time: t0}); ok {
		t.Fatal("30 px of precise scroll fired early")
	}
	if dir, ok := precise.feed(ui.InputEvent{Kind: ui.InputScroll, DY: -80, Precise: true, Time: t0.Add(100 * time.Millisecond)}); !ok || dir != -1 {
		t.Fatalf("110 px of precise scroll = %d, %v", dir, ok)
	}
	if _, ok := precise.feed(ui.InputEvent{Kind: ui.InputScroll, DY: -100, Precise: true, Momentum: true, Time: t0.Add(time.Second)}); ok {
		t.Fatal("momentum fired an action")
	}
}

func TestBiliSlippyZonesAndDefaults(t *testing.T) {
	a := &app{biliSlippyWidths: normalizeBiliSlippyWidths([3]int{0, 0, 0}), biliSlippyBinds: normalizeBiliSlippyBinds([3][2]biliSlippyBinding{})}
	if a.biliSlippyWidths != defaultBiliSlippyWidths {
		t.Fatalf("widths = %v", a.biliSlippyWidths)
	}
	if a.biliSlippyBinds[0][0].Action != "volume_up" || a.biliSlippyBinds[1][1].Value != 2 || a.biliSlippyBinds[2][1].Action != "speed_down" {
		t.Fatalf("bindings = %+v", a.biliSlippyBinds)
	}
	bp := &biliPlayer{slippyW: 100}
	for _, tc := range []struct {
		x    float32
		zone int
	}{{10, 0}, {29, 0}, {30, 1}, {69, 1}, {70, 2}, {99, 2}} {
		if got := a.biliSlippyZone(bp, ui.InputEvent{X: tc.x}); got != tc.zone {
			t.Errorf("x=%v zone=%d, want %d", tc.x, got, tc.zone)
		}
	}
}
