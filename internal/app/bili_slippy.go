package app

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
)

type biliSlippyBinding struct {
	Action string  `json:"action,omitempty"`
	Value  float64 `json:"value,omitempty"`
}

type biliSlippyActionDef struct {
	action, label string
	value         float64
}

var biliSlippyActions = []biliSlippyActionDef{
	{"none", "无", 0},
	{"volume_up", "音量 +", 5},
	{"volume_down", "音量 -", 5},
	{"volume_set", "音量设为", 100},
	{"seek", "快进 / 快退", 2},
	{"speed_up", "倍速 +", 0.25},
	{"speed_down", "倍速 -", 0.25},
	{"speed_set", "倍速设为", 1},
	{"toggle_play_pause", "播放 / 暂停", 0},
}

var biliSlippyZoneNames = [3]string{"左侧区", "中间区", "右侧区"}

var defaultBiliSlippyBinds = [3][2]biliSlippyBinding{
	{{"volume_up", 5}, {"volume_down", 5}},
	{{"seek", -2}, {"seek", 2}},
	{{"speed_up", 0.25}, {"speed_down", 0.25}},
}

var defaultBiliSlippyWidths = [3]int{30, 40, 30}

func biliSlippyActionLabel(action string) string {
	for _, d := range biliSlippyActions {
		if d.action == action {
			return d.label
		}
	}
	return biliSlippyActions[0].label
}

func biliSlippyActionValue(action string) float64 {
	for _, d := range biliSlippyActions {
		if d.action == action {
			return d.value
		}
	}
	return 0
}

func validBiliSlippyAction(action string) bool {
	for _, d := range biliSlippyActions {
		if d.action == action {
			return true
		}
	}
	return false
}

func normalizeBiliSlippyWidths(w [3]int) [3]int {
	if w[0] < 5 || w[1] < 5 || w[2] < 5 || w[0]+w[1]+w[2] != 100 {
		return defaultBiliSlippyWidths
	}
	return w
}

func normalizeBiliSlippyBinds(in [3][2]biliSlippyBinding) [3][2]biliSlippyBinding {
	out := defaultBiliSlippyBinds
	for z := range 3 {
		for d := range 2 {
			b := in[z][d]
			if b.Action == "" || !validBiliSlippyAction(b.Action) {
				continue
			}
			if b.Value == 0 && b.Action != "none" && b.Action != "toggle_play_pause" {
				b.Value = biliSlippyActionValue(b.Action)
				if b.Action == "seek" && d == 0 {
					b.Value = -b.Value
				}
			}
			out[z][d] = b
		}
	}
	return out
}

type biliSlippyWheelState struct {
	accum      float64
	dir        int
	events     int
	last       time.Time
	lastAction time.Time
}

const (
	slippyWheelStep    = 100
	slippyGestureGap   = 150 * time.Millisecond
	slippyMinActionGap = 80 * time.Millisecond
	slippyImpulseMin   = 20
)

func (s *biliSlippyWheelState) feed(ev ui.InputEvent) (int, bool) {
	if ev.Kind != ui.InputScroll || ev.DY == 0 || ev.Momentum {
		return 0, false
	}
	dir := 1
	if ev.DY < 0 {
		dir = -1
	}
	now := ev.Time
	if now.IsZero() {
		now = time.Now()
	}
	if s.last.IsZero() || now.Sub(s.last) > slippyGestureGap || dir != s.dir {
		s.accum, s.events, s.dir = 0, 0, dir
	}
	s.last = now
	delta := math.Abs(float64(ev.DY))
	if !ev.Precise {
		delta = slippyWheelStep
	}
	s.accum += delta
	s.events++
	threshold := float64(slippyWheelStep)
	if !ev.Precise {
		threshold = 3
		if s.events == 1 {
			s.lastAction = time.Time{}
		}
	}
	if s.accum < threshold || s.accum < slippyImpulseMin {
		return 0, false
	}
	if !s.lastAction.IsZero() && now.Sub(s.lastAction) < slippyMinActionGap {
		return 0, false
	}
	s.accum -= threshold
	s.lastAction = now
	return dir, true
}

func (a *app) biliSlippyZone(bp *biliPlayer, ev ui.InputEvent) int {
	w := bp.slippyW
	if w <= 0 {
		return 0
	}
	x := float64(ev.X) / float64(w) * 100
	boundary := float64(a.biliSlippyWidths[0])
	if x >= boundary {
		boundary += float64(a.biliSlippyWidths[1])
		if x >= boundary {
			return 2
		}
		return 1
	}
	return 0
}

func (a *app) biliSlippyWheel(bp *biliPlayer, ev ui.InputEvent) bool {
	if !a.biliSlippy || bp == nil || ev.Mods&(ui.Ctrl|ui.Cmd) != 0 {
		return false
	}
	dir, ok := bp.slippyWheel.feed(ev)
	if !ok {
		return true
	}
	zone := a.biliSlippyZone(bp, ev)
	index := 0
	if dir > 0 {
		index = 1
	}
	b := a.biliSlippyBinds[zone][index]
	if b.Action == "none" {
		return false
	}
	a.biliSlippyDo(bp, b)
	return true
}

func (a *app) biliSlippyIndicate(bp *biliPlayer, label, value string) {
	if bp.owner != nil {
		bp.owner.indicate(label, value)
		return
	}
	a.indicate(label, value)
}

func biliSlippyClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d / time.Second)
	if total >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", total/3600, total/60%60, total%60)
	}
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

func (a *app) biliSlippyDo(bp *biliPlayer, b biliSlippyBinding) {
	if bp == nil {
		return
	}
	switch b.Action {
	case "volume_up", "volume_down", "volume_set":
		vol, muted := a.biliVolumeFor(bp)
		if muted {
			vol = 0
		}
		next := vol
		switch b.Action {
		case "volume_up":
			next = min(1, vol+b.Value/100)
		case "volume_down":
			next = max(0, vol-b.Value/100)
		default:
			next = min(1, max(0, b.Value/100))
		}
		a.biliSetVolumeFor(bp, next, false)
		a.biliSlippyIndicate(bp, tl("音量"), fmt.Sprintf("%d%%", int(math.Round(next*100))))
	case "seek":
		delta := time.Duration(b.Value * float64(time.Second))
		target := max(time.Duration(0), bp.currentPos()+delta)
		dur := bp.duration()
		if dur > 0 && target > dur {
			target = dur
		}
		a.biliSeek(bp, target)
		a.biliSlippyIndicate(bp, onOff(delta >= 0, tl("快进"), tl("快退")), biliSlippyClock(target)+" / "+biliSlippyClock(dur))
	case "speed_up", "speed_down", "speed_set":
		cur := a.speedOf(modeBili)
		if bp.owner != nil {
			cur = bp.owner.speed
		}
		if cur <= 0 {
			cur = 1
		}
		next := cur
		switch b.Action {
		case "speed_up":
			next = clampSpeed(cur + b.Value)
		case "speed_down":
			next = clampSpeed(cur - b.Value)
		default:
			next = clampSpeed(b.Value)
		}
		a.biliSetSpeedFor(bp, next)
		a.biliSlippyIndicate(bp, tl("倍速"), strconv.FormatFloat(math.Round(next*100)/100, 'f', -1, 64)+"x")
	case "toggle_play_pause":
		a.biliTogglePlayFor(bp)
	}
}

func biliSlippyBindingLabel(b biliSlippyBinding) string {
	label := tl(biliSlippyActionLabel(b.Action))
	if b.Value == 0 {
		return label
	}
	switch b.Action {
	case "volume_up", "volume_down", "volume_set":
		return label + " " + fmt.Sprintf("%g%%", b.Value)
	case "seek":
		if b.Value > 0 {
			return label + " +" + fmt.Sprintf("%gs", b.Value)
		}
		return label + " " + fmt.Sprintf("%gs", b.Value)
	case "speed_up", "speed_down", "speed_set":
		return label + " " + fmt.Sprintf("%gx", b.Value)
	}
	return label
}

func (a *app) biliSlippyOverlay(c *ui.Context, bp *biliPlayer, bounds ui.Rect) {
	w := bounds.W
	if w <= 0 {
		return
	}
	colors := [3]ui.Color{
		ui.RGBA(255, 0, 0, 0.24),
		ui.RGBA(0, 255, 0, 0.20),
		ui.RGBA(0, 0, 255, 0.26),
	}
	x := float32(0)
	for i := range 3 {
		zw := w * float32(a.biliSlippyWidths[i]) / 100
		zone := ui.Box(c.Key(fmt.Sprintf("bili-slippy-zone-%d", i))).Absolute().Left(x).Top(0).Width(zw).Bottom(0).
			Background(colors[i]).PassThrough()
		zone.Children(func() {
			ui.Column(c).Absolute().Left(12).Top(12).Gap(4).PassThrough().Children(func() {
				ui.Text(c, tl(biliSlippyZoneNames[i])).FontSize(13).FontWeight(700).TextColor(white)
				ui.Text(c, tl(tl("向上滚动")+" "+biliSlippyBindingLabel(a.biliSlippyBinds[i][0]))).FontSize(12).TextColor(white)
				ui.Text(c, tl(tl("向下滚动")+" "+biliSlippyBindingLabel(a.biliSlippyBinds[i][1]))).FontSize(12).TextColor(white)
			})
		})
		x += zw
	}
}
