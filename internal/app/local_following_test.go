package app

import (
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
	if !tt.HasText("博主") || !tt.HasText("泪未凉") || !tt.HasText("作品预览") {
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
	if !tt.HasText("合集 2") || !tt.HasText("合集A") || !tt.HasText("合集B") {
		t.Fatalf("creator page: %q", tt.Texts())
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
