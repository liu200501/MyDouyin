package app

import (
	"path/filepath"
	"testing"
)

func TestLocalHomeGroupsByRootAndCollapses(t *testing.T) {
	a, home := localApp(t)
	rootA := filepath.Join(home, "a")
	rootB := filepath.Join(home, "b")
	writeVideos(t, rootA, "@甲/作品一.mp4")
	writeVideos(t, rootB, "@乙/作品二.mp4")
	a.addLocalFolders([]string{rootA, rootB})
	tt := newTester(a)
	tt.Frame()
	if err := tt.Click("本地"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.cur() == a.lv.page && a.lv.following.loaded &&
			len(a.lv.following.creators) == 2 && len(a.lv.page.list) == 2
	})
	gs := a.localRootGroups()
	if len(gs) != 2 || gs[0].Title != filepath.Base(rootA) || gs[1].Title != filepath.Base(rootB) {
		t.Fatalf("root groups = %+v", gs)
	}
	if len(gs[0].Creators) != 1 || gs[0].Creators[0].Name != "甲" ||
		len(gs[1].Creators) != 1 || gs[1].Creators[0].Name != "乙" {
		t.Fatalf("group creators = %+v, %+v", gs[0].Creators, gs[1].Creators)
	}
	if !tt.HasText("作品一") || !tt.HasText("作品二") {
		t.Fatalf("both roots' works should show: %q", tt.Texts())
	}
	if err := tt.Click("折叠或展开 " + filepath.Base(rootA)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !a.lv.collapsed["local:"+rootA] {
		t.Fatal("root A was not collapsed")
	}
	if tt.HasText("作品一") || !tt.HasText("作品二") {
		t.Fatalf("collapsed root A still shows its works: %q", tt.Texts())
	}
	if err := tt.Click("折叠或展开 " + filepath.Base(rootA)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("作品一") {
		t.Fatal("expanding root A did not bring its works back")
	}
}

func TestManageFoldersDialogShowsLocalFolders(t *testing.T) {
	a, home := localApp(t)
	tt := newTester(a)
	tt.Frame()
	a.openLocalOLDialog()
	tt.Frame()
	if !tt.HasText("管理文件夹") || !tt.HasText("添加本地文件夹") || !tt.HasText("OpenList") {
		t.Fatalf("manage folders dialog missing sections: %q", tt.Texts())
	}
	dir := filepath.Join(home, "v")
	writeVideos(t, dir, "@甲/作品一.mp4")
	a.addLocalFolders([]string{dir})
	tt.Frame()
	if !tt.HasText(dir) {
		t.Fatalf("added local folder not listed: %q", tt.Texts())
	}
}

func TestLocalRootsInSideTabBar(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "library")
	writeVideos(t, root, "@甲/作品一.mp4")
	a.addLocalFolders([]string{root})
	a.setBrowserMode(true)
	a.setBrowserTabLayout(browserTabsSide)
	dy := a.browserActiveTab()
	tt := newTester(a)
	tt.Frame()
	if err := tt.Click("本地"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, a, tt, func() bool {
		return a.browserActiveTab() == dy && a.cur() != nil && a.cur().local != nil &&
			a.cur().local.kind == localPageRoot && a.lv.following.loaded && len(a.lv.page.list) == 1
	})
	if !tt.HasText("根目录 · library") || !tt.HasText("作品一") {
		t.Fatalf("side root directory and works should show: %q", tt.Texts())
	}
	if err := tt.Click("折叠或展开 library"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !a.lv.collapsed["local:"+root] || tt.HasText("作品一") {
		t.Fatalf("side directory did not fold the root: %q", tt.Texts())
	}
	a.openModeBrowserTab(modeBili, false)
	tt.Frame()
	if tt.HasText("根目录 · library") {
		t.Fatalf("root directory should only show on the local tab: %q", tt.Texts())
	}
}
