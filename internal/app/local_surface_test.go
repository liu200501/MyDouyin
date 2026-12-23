package app

import (
	"path/filepath"
	"testing"
)

func TestLocalSurfaceFoldersFollowsAndRecommendations(t *testing.T) {
	a, home := localApp(t)
	root := filepath.Join(home, "v")
	writeVideos(t, root, "@甲/作品一.mp4", "@甲/作品二.mp4")
	a.addLocalFolders([]string{root})
	a.lv.following = a.buildLocalFollowing()
	if len(a.lv.following.works) != 2 {
		t.Fatalf("works = %d", len(a.lv.following.works))
	}
	v := a.lv.following.works[0].Video
	key := localVideoPath(v)
	cr := a.lv.following.creators[0]

	// Like is local and shows up in 我的喜欢.
	a.enterLocalSurface(localSurfaceDy)
	a.like(&slot{v: v})
	if !a.lv.store.Videos[key].Liked || len(a.localFilterVideos("喜欢")) != 1 {
		t.Fatalf("like not kept: %+v", a.lv.store.Videos[key])
	}

	// Favorite folders are real: create, pick, rename, remove.
	fid := a.localAddFavFolder("测试收藏夹")
	if fid == "" {
		t.Fatal("favorite folder not created")
	}
	a.localSetVideoFolders(key, []string{fid})
	if !a.lv.store.Videos[key].Saved || len(a.localFilterVideos("收藏")) != 1 ||
		a.localFavFolderName(fid) != "测试收藏夹" {
		t.Fatalf("favorite folder not applied: %+v", a.lv.store.Videos[key])
	}
	a.localRenameFavFolder(fid, "改名收藏夹")
	if a.localFavFolderName(fid) != "改名收藏夹" {
		t.Fatal("favorite folder rename failed")
	}
	a.localRemoveFavFolder(fid)
	if a.lv.store.Videos[key].Saved || len(a.localFilterVideos("收藏")) != 0 {
		t.Fatal("favorite folder removal failed")
	}

	// Recommendations use a local identity, never the online Douyin account.
	a.localState().recommender = "测试用户"
	a.localSetRecommended(key, true)
	if !a.lv.store.Videos[key].Recommended || a.lv.store.Videos[key].RecommendedBy != "测试用户" ||
		len(a.localFilterVideos("推荐")) != 1 {
		t.Fatalf("recommendation not kept: %+v", a.lv.store.Videos[key])
	}
	if a.me.Nickname != "" {
		t.Fatalf("online account leaked into local recommendation: %+v", a.me)
	}

	// Follows are local and drive the 关注 page.
	if !a.localToggleFollow(cr.ID) || !a.localIsFollowed(cr.ID) {
		t.Fatal("follow not kept")
	}
	if a.windowTitle() != "MyDyLocal" {
		t.Fatalf("title = %q", a.windowTitle())
	}
	a.enterLocalSurface(localSurfaceBili)
	if a.windowTitle() != "MyBiLocal" {
		t.Fatalf("title = %q", a.windowTitle())
	}
}
