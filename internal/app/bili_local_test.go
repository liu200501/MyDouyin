package app

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"douyin/internal/dy"
)

func TestLocalBiliDockShowsLocalVideos(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "library")
	writeVideos(t, root, "@UP主/作品一.mp4")
	a.addLocalFolders([]string{root})
	a.switchMode(modeBili)
	tt := newTester(a)
	tt.Frame()
	if err := tt.Click("本地"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.bili != nil && a.bili.root == biliRootLocal &&
			a.lv.following.loaded && tt.HasText("UP主")
	})
	if err := tt.Click("UP主"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return len(a.bili.stack) > 0 && a.bili.top().kind == biliPageSpace &&
			a.bili.top().localSpace != nil && tt.HasText("作品一")
	})
	for _, tab := range []string{"最新发布", "最多播放", "最多收藏", "动态"} {
		if !tt.HasText(tab) {
			t.Fatalf("local UP space missing %q: %q", tab, tt.Texts())
		}
	}
}

func TestLocalBiliViewsRange(t *testing.T) {
	for _, id := range []string{"local:D:\\v\\a.mp4", "local:openlist:ol-1:%2F@Aung15%2FAcacia.mp4"} {
		v := localBiliViews(id)
		if v < 500000 || v > 1000000 || localBiliViews(id) != v {
			t.Fatalf("%s: views=%d, want stable 50w~100w", id, v)
		}
	}
}

func TestLocalFileHTTPPlayURL(t *testing.T) {
	a, home := localApp(t)
	dir := filepath.Join(home, "v")
	writeVideos(t, dir, "a.mp4")
	p := filepath.Join(dir, "a.mp4")
	u := a.lv.files.httpPlayURL(p)
	if !strings.HasPrefix(u, "http://") {
		t.Fatalf("httpPlayURL = %q, want http URL", u)
	}
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "not really a video" {
		t.Fatalf("GET %s: status=%d body=%q", u, resp.StatusCode, body)
	}
}

func TestLocalCreatorOpensInNewTabAndRootReusesIt(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "library")
	writeVideos(t, root, "@甲/作品一.mp4")
	a.addLocalFolders([]string{root})
	a.setBrowserMode(true)
	a.setBrowserTabLayout(browserTabsSide)
	tt := newTester(a)
	tt.Frame()
	if err := tt.Click("本地"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.cur() != nil && a.cur().local != nil && a.cur().local.kind == localPageRoot &&
			a.lv.following.loaded && tt.HasText("甲")
	})
	before := len(a.browser.tabs)
	if err := tt.Click("甲"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	active := a.browserActiveTab()
	if len(a.browser.tabs) != before+1 || active == nil || !active.localOrigin ||
		a.cur() == nil || a.cur().local == nil ||
		(a.cur().local.kind != localPageCreator && a.cur().local.kind != localPageCreatorWorks) {
		t.Fatalf("new local tab failed: tabs=%d active=%v origin=%v cur=%+v texts=%q",
			len(a.browser.tabs), active != nil, active != nil && active.localOrigin, a.cur(), tt.Texts())
	}
	if !a.browserLocalRootsVisible() {
		t.Fatal("root directory should stay visible on the new local tab")
	}
	if err := tt.Click("选择根目录：library"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return len(a.browser.tabs) == before+1 && a.cur() != nil && a.cur().local != nil &&
			a.cur().local.kind == localPageRoot
	})
}

func TestLocalBiliInteractionsStayLocal(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "library")
	writeVideos(t, root, "@UP主/作品一.mp4")
	a.addLocalFolders([]string{root})
	a.switchMode(modeBili)
	b := a.ensureBili()
	v := dy.Video{ID: localIDPrefix + filepath.Join(root, "@UP主", "作品一.mp4"), Desc: "作品一"}
	bp := &biliPlayer{localMedia: true, localKey: localVideoPath(v), localVideo: v}
	a.biliLocalInitPlayer(bp)
	a.biliStartVideoLoads(bp)
	if bp.detailLoading || bp.relatedLoading || bp.relLoaded || bp.infoLoading {
		t.Fatal("a local video started Bilibili API loads")
	}
	a.biliLocalAction(bp, "like")
	a.biliLocalAction(bp, "coin")
	a.biliLocalAction(bp, "fav")
	st := a.lv.store.Videos[bp.localKey]
	if !st.Liked || st.Coined != 1 || !st.Saved || !bp.rel.Liked || bp.rel.Coins != 1 || !bp.rel.Favorited {
		t.Fatalf("local like/coin/fav did not stick: st=%+v rel=%+v", st, bp.rel)
	}
	bp.dmDraft = "本地弹幕"
	a.biliLocalAction(bp, "danmaku")
	st = a.lv.store.Videos[bp.localKey]
	if len(st.Danmaku) != 1 || st.Danmaku[0].Text != "本地弹幕" || len(bp.danmaku) != 1 {
		t.Fatalf("local danmaku did not stick: st=%+v bp.danmaku=%+v", st, bp.danmaku)
	}
	a.biliLocalAction(bp, "triple")
	if saved := reloaded(a).lv.store.Videos[bp.localKey]; !saved.Liked || saved.Coined != 1 || !saved.Saved || len(saved.Danmaku) != 1 {
		t.Fatalf("local interactions were not persisted: %+v", saved)
	}
	if b.player != nil {
		t.Fatal("local actions should not touch the Bilibili player")
	}
}
