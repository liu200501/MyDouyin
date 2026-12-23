package app

import (
	"os"
	"path/filepath"
	"testing"

	"douyin/internal/tvbox"
)

func TestLocalFollowingStyleCreatorAndCollection(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "library")
	writeVideos(t, root,
		"@泪未凉/作品一.mp4", "@泪未凉/作品二.mp4",
		"@泪未凉/合集A/1.mp4", "@泪未凉/合集A/2.mp4",
		"@泪未凉/合集B/3.mp4")
	a.addLocalFolders([]string{root})
	tt := newTester(a)
	tt.Frame()
	if err := tt.Click("本地"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.cur() == a.lv.page && a.lv.following.loaded && len(a.lv.page.list) == 5
	})
	if !tt.HasText("根目录 · library") || !tt.HasText("泪未凉") || !tt.HasText("5 个作品 · 2 个合集") {
		t.Fatalf("following page: %q", tt.Texts())
	}
	if len(a.lv.page.list) != 5 {
		t.Fatalf("preview works = %d", len(a.lv.page.list))
	}
	if err := tt.Click("泪未凉"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.cur().local != nil && a.cur().local.kind == localPageCreator
	})
	if !tt.HasText("合集") || !tt.HasText("2") || !tt.HasText("5") {
		t.Fatalf("creator page: %q", tt.Texts())
	}
	if err := tt.Click("合集"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("合集A") || !tt.HasText("合集B") {
		t.Fatalf("creator collections tab: %q", tt.Texts())
	}
	if err := tt.Click("合集A"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.cur().local != nil && a.cur().local.kind == localPageCollection && len(a.cur().list) == 2
	})
}

func TestLocalFollowingOpenListCreator(t *testing.T) {
	a, _ := localApp(t)
	cfg := localOpenList{ID: "ol-creators", Name: "NAS", BaseURL: "http://nas"}
	a.lv.openLists = []localOpenList{cfg}
	fake := newFakeTVService()
	fake.remote = map[string][]tvbox.RemoteEntry{
		"": {
			{Path: "/@远程博主", Name: "@远程博主", IsDir: true},
		},
		"/@远程博主": {
			{Path: "/@远程博主/合集X", Name: "合集X", IsDir: true},
			{Path: "/@远程博主/单集.mp4", Name: "单集.mp4", IsDir: false},
		},
		"/@远程博主/合集X": {
			{Path: "/@远程博主/合集X/一.mp4", Name: "一.mp4", IsDir: false},
		},
	}
	a.lv.olSvc = fake
	f := a.buildLocalFollowing()
	a.lv.following = f
	if len(f.creators) != 1 || f.creators[0].Name != "远程博主" || f.creators[0].WorkCount != 2 {
		t.Fatalf("remote creators = %+v", f.creators)
	}
	if len(f.creators[0].Collections) != 1 || f.creators[0].Collections[0].Name != "合集X" {
		t.Fatalf("remote collections = %+v", f.creators[0].Collections)
	}
}

func TestLocalFollowingNestedFoldersAndPersistedCache(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "library")
	writeVideos(t, root,
		"分类A/再一层/@深博主/作品1.mp4",
		"分类A/再一层/@深博主/合集X/作品2.mp4",
		"分类A/普通/3.mp4",
		"@浅博主/作品4.mp4")
	a.addLocalFolders([]string{root})
	f := a.buildLocalFollowing()
	if len(f.creators) != 2 || len(f.works) != 3 {
		t.Fatalf("nested creators=%d works=%d: %+v", len(f.creators), len(f.works), f.creators)
	}
	var deep *localCreator
	for i := range f.creators {
		if f.creators[i].Name == "深博主" {
			deep = &f.creators[i]
		}
	}
	if deep == nil || deep.WorkCount != 2 || len(deep.Collections) != 1 || deep.Collections[0].Name != "合集X" {
		t.Fatalf("deep creator = %+v", deep)
	}
	a.lv.following = f
	a.saveLocalFollowing(f)
	if _, err := os.Stat(a.lv.followFile); err != nil {
		t.Fatalf("cache file: %v", err)
	}
	b := reloaded(a)
	if !b.lv.following.loaded || len(b.lv.following.creators) != 2 || len(b.lv.following.works) != 3 {
		t.Fatalf("restored cache: loaded=%v creators=%d works=%d",
			b.lv.following.loaded, len(b.lv.following.creators), len(b.lv.following.works))
	}
	if b.lv.following.works[0].Video.PlayURL == "" {
		t.Fatal("restored local video lost its play URL")
	}
}

func TestLocalFollowingNestedOpenListRefreshAndResolve(t *testing.T) {
	a, _ := localApp(t)
	cfg := localOpenList{ID: "ol-deep", Name: "NAS", BaseURL: "http://nas"}
	a.lv.openLists = []localOpenList{cfg}
	a.lv.saveOpenLists()
	fake := newFakeTVService()
	fake.remote = map[string][]tvbox.RemoteEntry{
		"": {
			{Path: "/分类", Name: "分类", IsDir: true},
		},
		"/分类": {
			{Path: "/分类/@远端", Name: "@远端", IsDir: true},
		},
		"/分类/@远端": {
			{Path: "/分类/@远端/合集Y", Name: "合集Y", IsDir: true},
			{Path: "/分类/@远端/一.mp4", Name: "一.mp4", IsDir: false},
		},
		"/分类/@远端/合集Y": {
			{Path: "/分类/@远端/合集Y/二.mp4", Name: "二.mp4", IsDir: false},
		},
	}
	a.lv.olSvc = fake
	f := a.buildLocalFollowing()
	if len(f.creators) != 1 || f.creators[0].Name != "远端" || f.creators[0].WorkCount != 2 ||
		len(f.creators[0].Collections) != 1 || f.creators[0].Collections[0].Name != "合集Y" {
		t.Fatalf("remote nested creators = %+v", f.creators)
	}
	a.lv.following = f
	a.saveLocalFollowing(f)
	b := reloaded(a)
	if !b.lv.following.loaded || len(b.lv.following.creators) != 1 || len(b.lv.following.works) != 2 {
		t.Fatalf("remote cache not restored: %+v", b.lv.following)
	}
	a.lv.page.next = a.lv.page.restart()

	tt := newTester(a)
	tt.Frame()
	if err := tt.Click("本地"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.cur() == a.lv.page && a.lv.following.loaded && len(a.lv.page.list) == 2
	})
	if a.lv.page.list[0].resolve == nil {
		t.Fatal("OpenList slot has no resolve function, playback would open an empty address")
	}

	fake.remote["/分类"] = append(fake.remote["/分类"], tvbox.RemoteEntry{
		Path: "/分类/@新博主", Name: "@新博主", IsDir: true,
	})
	fake.remote["/分类/@新博主"] = []tvbox.RemoteEntry{
		{Path: "/分类/@新博主/三.mp4", Name: "三.mp4", IsDir: false},
	}
	a.refreshLocalFollowing()
	waitFor(t, a, tt, func() bool {
		return a.lv.following.loaded && !a.lv.following.loading &&
			len(a.lv.following.creators) == 2 && len(a.lv.page.list) == 3
	})
	reloadedAgain := reloaded(a)
	if len(reloadedAgain.lv.following.creators) != 2 {
		t.Fatalf("refreshed scan was not persisted: %+v", reloadedAgain.lv.following.creators)
	}
}

func TestLocalPlaybackOpensCreatorWorksPanel(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "library")
	writeVideos(t, root, "@作者/作品一.mp4", "@作者/作品二.mp4")
	a.addLocalFolders([]string{root})

	tt := newTester(a)
	tt.Frame()
	if err := tt.Click("本地"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.cur() == a.lv.page && a.lv.following.loaded && len(a.lv.page.list) == 2
	})
	if err := tt.Click("作品一"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.cur().playing && a.lv.panel.open &&
			tt.HasText("TA的作品") && tt.HasText("评论") && tt.HasText("相关推荐")
	})
	if !tt.HasText("@作者") {
		t.Fatalf("creator name missing: %q", tt.Texts())
	}
	a.dismissLocalWorksPanel()
	waitFor(t, a, tt, func() bool { return !a.lv.panel.open })
	a.playLocalOrExternal(a.cur(), 1)
	waitFor(t, a, tt, func() bool {
		return a.lv.panel.open && a.lv.panel.creatorID == a.lv.following.creators[0].ID
	})
}

// Clicking another work inside the panel calls autoOpenLocalWorksPanel while
// the panel's ui.List is building its rows: resetting the whole ListState
// there nil-ed the frame's state pointer and crashed the app.
func TestLocalWorksPanelClickDoesNotCrash(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "library")
	writeVideos(t, root, "@作者/作品一.mp4", "@作者/作品二.mp4")
	a.addLocalFolders([]string{root})

	tt := newTester(a)
	tt.Frame()
	if err := tt.Click("本地"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.cur() == a.lv.page && a.lv.following.loaded && len(a.lv.page.list) == 2
	})
	if err := tt.Click("作品一"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.cur().playing && a.lv.panel.open && tt.HasText("TA的作品")
	})
	if err := tt.Click("作品二"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !a.lv.panel.open || a.cur().idx != 1 {
		t.Fatalf("panel click: open=%v idx=%d", a.lv.panel.open, a.cur().idx)
	}
}
