package app

import (
	"context"
	"fmt"
	"strings"

	"douyin/internal/bili"
	"github.com/egoist/mygo/ui"
)

// 关注博主: the signed-in user's complete following list, paged from
// /x/relation/followings. 动态 only filters the handful of UPs with posts;
// this page is the full list, each card opening the UP's space.
const biliFollowingPageSize = 50

type biliFollowingState struct {
	items   []bili.FollowedUp
	total   int
	page    int
	loaded  bool
	loading bool
	hasMore bool
	err     string
	order   string // "desc" newest first (default), "asc" oldest first
	query   string // filters the loaded list by nickname or signature
	list    ui.ListState
	gen     int
}

func newBiliFollowingState() *biliFollowingState {
	return &biliFollowingState{order: "desc"}
}

func (s *biliFollowingState) reset() {
	if s == nil {
		return
	}
	s.gen++
	s.items = nil
	s.total = 0
	s.page = 0
	s.loaded = false
	s.loading = false
	s.hasMore = false
	s.err = ""
	s.list = ui.ListState{}
}

// filtered returns the loaded uploaders matching the search box.
func (s *biliFollowingState) filtered() []bili.FollowedUp {
	q := strings.ToLower(strings.TrimSpace(s.query))
	if q == "" {
		return s.items
	}
	out := make([]bili.FollowedUp, 0, len(s.items))
	for _, u := range s.items {
		if strings.Contains(strings.ToLower(u.Name), q) || strings.Contains(strings.ToLower(u.Sign), q) ||
			strings.Contains(strings.ToLower(u.Official), q) {
			out = append(out, u)
		}
	}
	return out
}

func (a *app) biliEnsureFollowingLoaded() {
	b := a.bili
	if b == nil || !b.signedIn || b.svc == nil {
		return
	}
	if b.following == nil {
		b.following = newBiliFollowingState()
	}
	s := b.following
	if !s.loaded && !s.loading && s.err == "" && s.hasMore == false && s.page == 0 {
		a.biliLoadFollowing(false)
	}
}

func (a *app) biliLoadFollowing(reset bool) {
	b := a.bili
	if b == nil || b.svc == nil || !b.signedIn {
		return
	}
	if b.following == nil {
		b.following = newBiliFollowingState()
	}
	s := b.following
	if s.loading && !reset {
		return
	}
	if reset {
		s.reset()
	}
	if s.loaded && !s.hasMore && !reset {
		return
	}
	fs, ok := b.svc.(bili.FollowingService)
	if !ok {
		s.err = "当前版本暂不支持查看关注博主"
		return
	}
	if s.order == "" {
		s.order = "desc"
	}
	gen, svc, page, order := s.gen, fs, s.page+1, s.order
	s.loading = true
	s.err = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), biliRequestTimeout)
		pg, err := svc.FollowingList(ctx, page, biliFollowingPageSize, order)
		cancel()
		a.post(func() {
			if a.bili != b || s.gen != gen {
				return
			}
			s.loading = false
			if err != nil {
				s.err = err.Error()
				return
			}
			seen := make(map[int64]bool, len(s.items))
			for _, it := range s.items {
				seen[it.MID] = true
			}
			for _, it := range pg.Items {
				if !seen[it.MID] {
					seen[it.MID] = true
					s.items = append(s.items, it)
				}
			}
			s.total = pg.Total
			s.page = page
			s.hasMore = pg.HasMore
			s.loaded = true
		})
	}()
}

// biliFollowingView is the 关注 root: every followed uploader, the newest or
// oldest follow first, with a nickname filter and click-through to the space.
func (a *app) biliFollowingView(c *ui.Context, b *biliApp) {
	if !b.signedIn {
		a.biliLoginRequiredCard(c, "following", "登录查看关注的 UP 主", "扫码登录后查看你关注的全部 UP 主，点击可进入 TA 的空间")
		return
	}
	if b.following == nil {
		b.following = newBiliFollowingState()
	}
	s := b.following
	a.biliEnsureFollowingLoaded()
	winW, _ := a.roomSize(c)
	inset := biliFeedMargin(winW - a.pageLeft())

	ui.Row(c.Key("bili-follow-bar")).Height(48).Padding(4, inset+barGutter, 4, inset).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl("关注的 UP 主")).FontSize(17).FontWeight(700).TextColor(pal.strong)
		if s.total > 0 {
			ui.Row(c.Key("bili-follow-count")).Padding(2, 8).Radius(10).Background(pal.pillBg).Shrink(0).Children(func() {
				ui.Text(c, tl(fmt.Sprintf("共 %d 位", s.total))).FontSize(12).FontWeight(500).TextColor(pal.muted).SingleLine()
			})
		}
		if a.biliUnderlineTab(c, "bflw-recent", "最近关注", s.order != "asc") && s.order == "asc" {
			s.order = "desc"
			a.biliLoadFollowing(true)
		}
		if a.biliUnderlineTab(c, "bflw-oldest", "最早关注", s.order == "asc") && s.order != "asc" {
			s.order = "asc"
			a.biliLoadFollowing(true)
		}
		ui.Spacer(c)
		ui.Row(c.Key("bflw-search")).Width(230).Shrink(1).Height(32).Radius(8).Padding(0, 4, 0, 10).Gap(6).
			AlignItems(ui.Center).Background(pal.searchTint).Border(1, pal.searchBorder).Children(func() {
			ui.Icon(c, iconSearch).Size(13, 13).TextColor(pal.faint)
			in := ui.TextInputBase(c.Key("bflw-search-input"), &s.query).Grow(1).MinWidth(0).Bind(&a.searchBox).
				Placeholder(tl("筛选昵称")).FontSize(13).Label(tl("筛选关注的 UP 主"))
			if s.query != "" && iconButton(c.Key("bflw-search-clear"), iconClose, 12, pal.muted, "清空搜索").Clicked() {
				s.query = ""
				in.Focus()
			}
		})
		rb := ui.ButtonBase(c.Key("bili-follow-refresh")).Height(30).PaddingX(12).Gap(5).Radius(6).
			AlignItems(ui.Center).FocusRing(false).Label(tl("刷新关注列表"))
		rb.Background(onOff(rb.Hovered(), pal.pillHoverBg, pal.pillBg)).Border(1, pal.pillBorder)
		rb.Children(func() {
			spinningRefresh(c, rb, iconRefresh, 13).TextColor(pal.text)
			ui.Text(c, tl("刷新")).FontSize(12.5).FontWeight(500).TextColor(pal.text).SingleLine()
		})
		if rb.Clicked() {
			a.biliLoadFollowing(true)
		}
	})
	ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
	a.biliFollowingBody(c, b, s, inset)
}

func (a *app) biliFollowingBody(c *ui.Context, b *biliApp, s *biliFollowingState, inset float32) {
	winW, _ := a.roomSize(c)
	items := s.filtered()
	cols, spec := biliGridForWidth(winW-a.pageLeft(), a.biliDensity(""), 0)
	nCardRows := 0
	if len(items) > 0 {
		nCardRows = (len(items) + cols - 1) / cols
	}
	totalRows := nCardRows + 1
	s.list.KeepOffset = true
	s.list.Key = func(row int) any {
		if row == nCardRows {
			return "bflw-foot"
		}
		return fmt.Sprintf("%d:%d", cols, row)
	}
	a.registerBackToTopList(&s.list)
	ui.List(c.Key("bili-follow-list"), &s.list, totalRows, func(row int) {
		if row >= nCardRows-2 && s.hasMore && !s.loading && s.err == "" {
			a.biliLoadFollowing(false)
		}
		if row == nCardRows {
			ui.Column(c.Key("bflw-foot-col")).Padding(16, inset, 32, inset).AlignItems(ui.Center).Children(func() {
				if s.err != "" {
					a.biliErrorBanner(c, "following", s.err, func() { a.biliLoadFollowing(len(s.items) == 0) })
					return
				}
				txt := ""
				filtering := strings.TrimSpace(s.query) != ""
				switch {
				case s.loading:
					txt = "载入中…"
				case s.loaded && len(items) == 0 && filtering:
					txt = "没有匹配的关注 UP 主"
				case s.loaded && len(s.items) == 0:
					txt = "还没有关注任何 UP 主"
				case s.loaded && !s.hasMore && !filtering:
					txt = "没有更多了"
				}
				if txt != "" {
					ui.Text(c, tl(txt)).FontSize(12.5).TextColor(pal.faint)
				}
			})
			return
		}
		start := row * cols
		ui.Row(c).Padding(0, inset+barGutter, spec.rowGap, inset).Gap(spec.gap).AlignItems(ui.Stretch).Children(func() {
			for j := range cols {
				idx := start + j
				if idx < len(items) {
					u := items[idx]
					a.biliFollowingCard(c, b, fmt.Sprintf("bflw:%d:%d", u.MID, idx), u)
				} else {
					ui.Box(c).Grow(1).Basis(0).MinWidth(0)
				}
			}
		})
	}).Grow(1).Padding(8, 0, 0, 0)
}

func (a *app) biliFollowingCard(c *ui.Context, b *biliApp, key string, u bili.FollowedUp) {
	btn := ui.ButtonBase(c.Key(key)).Column().Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Stretch).Gap(7).
		Padding(14).Radius(10).Background(pal.raised).Border(1, pal.cardBorder).FocusRing(false).Label(tl(u.Name))
	if btn.Hovered() {
		btn.Background(pal.hover).Border(1, pal.cardHoverBd)
	}
	btn.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			a.biliAvatar(c, b, u.Avatar, u.Name, 60)
		})
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl(u.Name)).FontSize(14.5).FontWeight(600).TextColor(pal.strong).SingleLine().Shrink(1).MinWidth(0)
			if u.Special {
				biliTag(c, "特别关注", pal.accent, pal.accent.Alpha(0.16))
			} else if u.Mutual {
				biliTag(c, "互关", pal.accent, pal.accent.Alpha(0.16))
			}
		})
		sign := strings.TrimSpace(u.Sign)
		if sign == "" {
			sign = "这个人很神秘，什么都没写"
		}
		ui.Text(c, tl(sign)).FontSize(12.5).TextColor(pal.muted).SingleLine()
		meta := fmt.Sprintf("粉丝 %s", biliCount(u.Fans))
		if u.Level > 0 {
			meta += fmt.Sprintf(" · LV%d", u.Level)
		}
		ui.Text(c, tl(meta)).FontSize(12).TextColor(pal.faint).SingleLine()
		if u.Official != "" {
			ui.Text(c, tl(u.Official)).FontSize(12).TextColor(pal.accent.Alpha(0.85)).SingleLine()
		}
	})
	if btn.Clicked() {
		a.biliOpenSpace(u.MID, u.Name, u.Avatar)
	}
}
