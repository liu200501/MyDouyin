package core

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"douyin/internal/bili"
)

type followingBili struct {
	fakeBili
	logged    bool
	gotPage   int
	gotPS     int
	gotOrder  string
	pageReply bili.FollowingPage
}

func (f *followingBili) LoggedIn() bool { return f.logged }
func (f *followingBili) FollowingList(_ context.Context, page, ps int, order string) (bili.FollowingPage, error) {
	f.gotPage, f.gotPS, f.gotOrder = page, ps, order
	return f.pageReply, nil
}

func TestBiliFollowingChannel(t *testing.T) {
	t.Parallel()
	f := &followingBili{}
	m := &biliMode{e: &env{}, svc: f}
	tabs, err := m.Channels(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	idx := -1
	for i, tab := range tabs {
		if tab.ID == biliChFollowing {
			idx = i
			if tab.Title != "关注" || tab.Kind != "grid" {
				t.Fatalf("following tab = %+v", tab)
			}
		}
	}
	if idx < 0 || tabs[idx-1].ID != biliChDynamic {
		t.Fatalf("following tab position: %+v", tabs)
	}

	// Signed out: asks for sign-in before touching the list.
	if _, err := m.Feed(t.Context(), FeedQuery{Channel: biliChFollowing}); err == nil || !strings.Contains(err.Error(), "登录") {
		t.Fatalf("signed-out feed err = %v", err)
	}

	f.logged = true
	f.pageReply = bili.FollowingPage{
		Items: []bili.FollowedUp{
			{MID: 99, Name: "影视飓风", Avatar: "//i0.hdslb.com/a.jpg", Sign: "无限进步", Fans: 19000000, Level: 6, Mutual: true},
			{MID: 100, Name: "普通UP", Fans: 1200},
		},
		Total: 120, HasMore: true,
	}
	page, err := m.Feed(t.Context(), FeedQuery{Channel: biliChFollowing, Cursor: "2", Filter: url.Values{"order": {"asc"}}})
	if err != nil {
		t.Fatal(err)
	}
	if f.gotPage != 2 || f.gotPS != 50 || f.gotOrder != "asc" {
		t.Fatalf("Followings asked page=%d ps=%d order=%q", f.gotPage, f.gotPS, f.gotOrder)
	}
	if len(page.Filters) != 1 || page.Filters[0].Key != "order" || len(page.Filters[0].Options) != 2 {
		t.Fatalf("order filters = %+v", page.Filters)
	}
	if len(page.Items) != 2 || page.NextCursor != "3" || !page.HasMore {
		t.Fatalf("page = %+v", page)
	}
	c := page.Items[0]
	if c.ID != "author:99" || c.AuthorID != "99" || c.Title != "影视飓风" || c.Extra["kind"] != "user" ||
		c.Extra["followed"] != true || c.Extra["mutual"] != true || c.Extra["level"] != 6 {
		t.Fatalf("first user card = %+v", c)
	}
	if c.Cover == "" || c.Aspect != Aspect1x1 || c.Subtitle != "无限进步" {
		t.Fatalf("first user card cover/subtitle = %+v", c)
	}
	plain := page.Items[1]
	if plain.Extra["mutual"] == true || plain.Subtitle != "1200 粉丝" {
		t.Fatalf("second user card = %+v", plain)
	}

	// Default order is newest-first; last page has no cursor.
	f.pageReply.HasMore = false
	f.pageReply.Total = 2
	last, err := m.Feed(t.Context(), FeedQuery{Channel: biliChFollowing, Cursor: "1"})
	if err != nil || f.gotOrder != "desc" || last.NextCursor != "" || last.HasMore {
		t.Fatalf("default order: %+v %v (order=%q)", last, err, f.gotOrder)
	}
}
