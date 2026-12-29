package bili

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

func TestFollowingsPaginationAndParsing(t *testing.T) {
	t.Parallel()
	var (
		mu      sync.Mutex
		queries []url.Values
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/frontend/finger/spi":
			w.Write([]byte(`{"code":0,"data":{"b_3":"B3","b_4":"B4"}}`))
		case "/x/web-interface/nav":
			w.Write([]byte(`{"code":0,"data":{"isLogin":true,"mid":77,"wbi_img":{"img_url":"https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png","sub_url":"https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png"}}}`))
		case "/x/relation/followings":
			mu.Lock()
			queries = append(queries, r.URL.Query())
			mu.Unlock()
			if r.URL.Query().Get("pn") == "2" {
				w.Write([]byte(`{"code":0,"data":{"list":[],"total":2}}`))
				return
			}
			w.Write([]byte(`{"code":0,"data":{"list":[
				{"mid":99,"attribute":6,"mtime":1735000000,"uname":" 影视飓风 ","face":"//i0.hdslb.com/a.jpg","sign":"无限进步","special":1,"fans":19000000,
					"level_info":{"current_level":6},"official":{"type":0,"title":"UP主"},"vip":{"type":2}},
				{"mid":0,"uname":"坏数据"},
				{"mid":100,"attribute":2,"mtime":1734000000,"uname":"普通UP","face":"https://i0.hdslb.com/b.jpg","sign":"","official":{"type":-1,"title":"不应显示"},"vip":{"type":0}}
			],"total":2}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, HTTPClient: srv.Client()})
	c.SetSession(Session{SESSDATA: "s", BiliJCT: "j", DedeUserID: "77", Account: Account{MID: 77}})
	ctx := context.Background()

	page, err := c.FollowingList(ctx, 1, 2, "desc")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Total != 2 || page.HasMore {
		t.Fatalf("first page: %+v", page)
	}
	up := page.Items[0]
	if up.MID != 99 || up.Name != "影视飓风" || up.Avatar != "https://i0.hdslb.com/a.jpg" || up.Sign != "无限进步" ||
		up.Level != 6 || up.Fans != 19000000 || !up.VIP || up.Official != "UP主" || !up.Mutual || !up.Special || up.MTime != 1735000000 {
		t.Fatalf("first uploader: %+v", up)
	}
	plain := page.Items[1]
	if plain.MID != 100 || plain.Mutual || plain.VIP || plain.Official != "" || plain.Special {
		t.Fatalf("second uploader: %+v", plain)
	}
	mu.Lock()
	q1 := queries[0]
	mu.Unlock()
	if q1.Get("vmid") != "77" || q1.Get("pn") != "1" || q1.Get("ps") != "2" || q1.Get("order") != "desc" ||
		q1.Get("order_type") != "attention" || q1.Get("w_rid") == "" {
		t.Fatalf("followings asked %v", q1)
	}

	second, err := c.FollowingList(ctx, 2, 2, "asc")
	if err != nil || len(second.Items) != 0 || second.HasMore || second.Total != 2 {
		t.Fatalf("second page: %+v, %v", second, err)
	}
	mu.Lock()
	q2 := queries[1]
	mu.Unlock()
	if q2.Get("pn") != "2" || q2.Get("order") != "asc" {
		t.Fatalf("second page asked %v", q2)
	}
}

func TestFollowingsNeedsLogin(t *testing.T) {
	t.Parallel()
	c := New(Config{})
	if _, err := c.FollowingList(context.Background(), 1, 20, "desc"); err == nil || !strings.Contains(err.Error(), "登录") {
		t.Fatalf("Followings without a session: %v", err)
	}
}

func TestFollowingsHasMoreWithoutTotal(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/frontend/finger/spi":
			w.Write([]byte(`{"code":0,"data":{"b_3":"B3","b_4":"B4"}}`))
		case "/x/web-interface/nav":
			w.Write([]byte(`{"code":0,"data":{"wbi_img":{"img_url":"https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png","sub_url":"https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png"}}}`))
		case "/x/relation/followings":
			// No total field, and a full page of two: more may follow.
			w.Write([]byte(`{"code":0,"data":{"list":[{"mid":1,"uname":"甲"},{"mid":2,"uname":"乙"}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(Config{BaseURL: srv.URL, HTTPClient: srv.Client()})
	c.SetSession(Session{SESSDATA: "s", BiliJCT: "j", DedeUserID: "77", Account: Account{MID: 77}})
	page, err := c.FollowingList(context.Background(), 1, 2, "desc")
	if err != nil || len(page.Items) != 2 || !page.HasMore {
		t.Fatalf("full page without total: %+v, %v", page, err)
	}
}
