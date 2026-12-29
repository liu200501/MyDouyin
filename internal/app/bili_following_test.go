package app

import (
	"context"
	"strconv"
	"sync"
	"testing"

	"douyin/internal/bili"
)

type stubFollowingService struct {
	*stubBiliService
	mu      sync.Mutex
	calls   []string
	pagesFn func(page int, order string) bili.FollowingPage
}

func (s *stubFollowingService) FollowingList(_ context.Context, page, ps int, order string) (bili.FollowingPage, error) {
	s.mu.Lock()
	s.calls = append(s.calls, order+":"+strconv.Itoa(page))
	s.mu.Unlock()
	if s.pagesFn != nil {
		return s.pagesFn(page, order), nil
	}
	return bili.FollowingPage{}, nil
}

func TestBiliFollowingPageListsAndFilters(t *testing.T) {
	t.Parallel()
	svc := &stubFollowingService{stubBiliService: &stubBiliService{
		loggedIn: true,
		account:  bili.Account{MID: 1, Name: "我"},
	}}
	svc.pagesFn = func(page int, order string) bili.FollowingPage {
		if order == "asc" {
			return bili.FollowingPage{Items: []bili.FollowedUp{{MID: 9, Name: "最早关注的UP", Fans: 1200}}, Total: 1}
		}
		if page == 1 {
			return bili.FollowingPage{Items: []bili.FollowedUp{
				{MID: 5, Name: "影视飓风", Sign: "无限进步", Fans: 19000000, Level: 6, Mutual: true},
				{MID: 6, Name: "普通UP", Sign: "", Fans: 320},
			}, Total: 3, HasMore: true}
		}
		return bili.FollowingPage{Items: []bili.FollowedUp{{MID: 7, Name: "第三位UP", Fans: 88}}, Total: 3}
	}
	a, tt, _ := newBiliTestApp(t, svc)
	tt.SetSize(1280, 850)
	a.switchMode(modeBili)
	a.biliSelectRoot(biliRootFollowing)
	waitUntil(t, a, tt, "关注的 UP 主", func() bool { return tt.HasText("影视飓风") && tt.HasText("共 3 位") })
	if !tt.HasText("普通UP") || !tt.HasText("互关") {
		t.Fatalf("following page texts: %v", tt.Texts())
	}

	// Filtering by nickname narrows the loaded cards.
	b := a.bili
	b.following.query = "普通"
	tt.Frame()
	if !tt.HasText("普通UP") || tt.HasText("影视飓风") {
		t.Fatalf("filtered following page texts: %v", tt.Texts())
	}
	b.following.query = ""

	// Switching to 最早关注 reloads from page 1 with order=asc.
	if err := tt.Click("最早关注"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, a, tt, "最早关注的UP", func() bool { return tt.HasText("最早关注的UP") && !tt.HasText("影视飓风") })
	svc.mu.Lock()
	calls := append([]string(nil), svc.calls...)
	svc.mu.Unlock()
	if len(calls) == 0 || calls[len(calls)-1] != "asc:1" {
		t.Fatalf("Followings calls: %v", calls)
	}
}

func TestBiliFollowingNeedsLogin(t *testing.T) {
	t.Parallel()
	a, tt, _ := newBiliTestApp(t, &stubBiliService{})
	tt.SetSize(1280, 850)
	a.switchMode(modeBili)
	a.biliSelectRoot(biliRootFollowing)
	waitUntil(t, a, tt, "login card", func() bool { return tt.HasText("登录查看关注的 UP 主") })
}
