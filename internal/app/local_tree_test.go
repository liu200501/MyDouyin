package app

import (
	"path/filepath"
	"slices"
	"testing"

	"douyin/internal/tvbox"
)

func TestLocalTreeKeepsFolderStructure(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "videos")
	writeVideos(t, root, "10.mp4", "2.mp4", "sub/3.mp4", "sub/deep/4.mp4")
	a.addLocalFolders([]string{root})

	roots, err := a.localRootPager()()
	if err != nil || len(roots) != 1 || !isLocalFolderID(roots[0].ID) {
		t.Fatalf("root = %+v, %v", roots, err)
	}
	entries, err := a.localFolderPager(root, localFilter{})()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, v := range entries {
		names = append(names, v.Desc)
	}
	if want := []string{"sub", "2", "10"}; !slices.Equal(names, want) {
		t.Fatalf("folder = %q, want %q", names, want)
	}
	sub, err := a.localFolderPager(filepath.Join(root, "sub"), localFilter{})()
	if err != nil || len(sub) != 2 || sub[0].Desc != "deep" || sub[1].Desc != "3" {
		t.Fatalf("sub = %+v, %v", sub, err)
	}
}

func TestLocalOpenListBrowseAndResolve(t *testing.T) {
	a, _ := localApp(t)
	store := tvbox.NewStore(a.tvDir())
	lib, _, err := store.AddLibrary(tvbox.RemoteLibrary{Name: "NAS", Kind: tvbox.RemoteOpenList, BaseURL: "http://nas"})
	if err != nil {
		t.Fatal(err)
	}
	fake := newFakeTVService()
	fake.remote = map[string][]tvbox.RemoteEntry{
		"": {
			{Path: "/电影", Name: "电影", IsDir: true},
			{Path: "/movie.mp4", Name: "movie.mp4", Size: 9, CoverURL: "/thumb.jpg"},
		},
	}
	fake.remotePlay = &tvbox.RemotePlayResult{URL: "http://nas/movie.mp4", Headers: map[string]string{"X-OpenList": "1"}}
	a.tv = &tvApp{svc: fake, store: store}

	vs, err := a.localRemotePager(lib.ID, "", localFilter{})()
	if err != nil || len(vs) != 2 {
		t.Fatalf("entries = %+v, %v", vs, err)
	}
	if !isOpenListDirID(vs[0].ID) || !isLocalVideo(vs[1]) || !isOpenListLocal(vs[1]) {
		t.Fatalf("entry ids = %q, %q", vs[0].ID, vs[1].ID)
	}
	if vs[1].Cover != "http://nas/thumb.jpg" {
		t.Fatalf("cover = %q", vs[1].Cover)
	}
	got, err := a.resolveOpenListVideo(vs[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PlayURL != "http://nas/movie.mp4" || got.StreamHeaders["X-OpenList"] != "1" {
		t.Fatalf("resolved = %+v", got)
	}
}
