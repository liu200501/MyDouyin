package app

import (
	"path/filepath"
	"slices"
	"testing"

	"douyin/internal/dy"
	"douyin/internal/tvbox"
)

func TestLocalTreeKeepsFolderStructure(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "videos")
	writeVideos(t, root, "10.mp4", "2.mp4", "sub/3.mp4", "sub/deep/4.mp4")
	a.addLocalFolders([]string{root})

	f := a.buildLocalFollowing()
	if len(f.folders) != 1 || !isLocalFolderID(f.folders[0].ID) {
		t.Fatalf("folders = %+v", f.folders)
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

func TestLocalCreatorsAndCollections(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "library")
	writeVideos(t, root,
		"@泪未凉/作品一.mp4", "@泪未凉/作品二.mp4",
		"@泪未凉/合集A/1.mp4", "@泪未凉/合集A/2.mp4",
		"@泪未凉/合集B/3.mp4")
	a.addLocalFolders([]string{root})

	f := a.buildLocalFollowing()
	a.lv.following = f
	if len(f.creators) != 1 || f.creators[0].Name != "泪未凉" || f.creators[0].WorkCount != 5 {
		t.Fatalf("creators = %+v", f.creators)
	}
	cr := f.creators[0]
	if len(cr.Collections) != 2 || cr.Collections[0].Name != "合集A" || cr.Collections[0].Count != 2 ||
		cr.Collections[1].Name != "合集B" || cr.Collections[1].Count != 1 {
		t.Fatalf("collections = %+v", cr.Collections)
	}
	vs, err := a.localCreatorPager(cr.ID, "")()
	if err != nil || len(vs) != 5 {
		t.Fatalf("creator works = %d, %v", len(vs), err)
	}
	col, err := a.localCreatorPager(cr.ID, "合集A")()
	if err != nil || len(col) != 2 {
		t.Fatalf("collection works = %d, %v", len(col), err)
	}
}

func TestLocalOpenListBrowseAndResolve(t *testing.T) {
	a, _ := localApp(t)
	cfg := localOpenList{ID: "ol-local", Name: "NAS", BaseURL: "http://nas"}
	a.lv.openLists = []localOpenList{cfg}
	fake := newFakeTVService()
	fake.remote = map[string][]tvbox.RemoteEntry{
		"": {
			{Path: "/电影", Name: "电影", IsDir: true},
			{Path: "/movie.mp4", Name: "movie.mp4", Size: 9, CoverURL: "/thumb.jpg"},
		},
	}
	fake.remotePlay = &tvbox.RemotePlayResult{URL: "http://nas/movie.mp4", Headers: map[string]string{"X-OpenList": "1"}}
	a.lv.olSvc = fake

	vs, err := a.localRemotePager(cfg.ID, "", localFilter{})()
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

// Resolving an OpenList video only supplies the play URL; the slot's cover,
// rail counts and like/save state must survive the resolve.
func TestMergeResolvedVideoKeepsLocalFields(t *testing.T) {
	id := makeOpenListVideoID("ol-1", "/电影/movie.mp4")
	likes, comments, collects, shares := localRailCounts(id)
	prev := dy.Video{
		ID: id, Desc: "movie", Cover: "http://nas/thumb.jpg",
		Likes: likes, Collects: collects, Comments: comments, Shares: shares,
		Liked: true, Saved: true,
	}
	resolved := dy.Video{
		ID: id, Desc: "movie", PlayURL: "http://nas/p/movie.mp4",
		StreamHeaders: map[string]string{"X-OpenList": "1"},
	}
	got := mergeResolvedVideo(prev, resolved)
	if got.PlayURL != resolved.PlayURL || got.StreamHeaders["X-OpenList"] != "1" {
		t.Fatalf("stream not applied: %+v", got)
	}
	if got.Cover != prev.Cover || got.Likes != likes || got.Collects != collects ||
		got.Comments != comments || got.Shares != shares || !got.Liked || !got.Saved {
		t.Fatalf("local fields lost on resolve: %+v", got)
	}
	foreign := dy.Video{ID: "42", PlayURL: "https://cdn/x.mp4"}
	if got := mergeResolvedVideo(prev, foreign); got.ID != "42" {
		t.Fatalf("non-local resolve should use the resolved video: %+v", got)
	}
}

func TestLocalOpenListIsIndependentOfMyTV(t *testing.T) {
	a, _ := localApp(t)
	store := tvbox.NewStore(a.tvDir())
	if _, _, err := store.AddLibrary(tvbox.RemoteLibrary{Name: "MyTV NAS", Kind: tvbox.RemoteOpenList, BaseURL: "http://mytv"}); err != nil {
		t.Fatal(err)
	}
	f := a.buildLocalFollowing()
	if len(f.folders) != 0 {
		t.Fatalf("本地 read MyTV libraries: %+v", f.folders)
	}
}
