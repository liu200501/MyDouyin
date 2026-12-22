package app

import (
	"testing"

	"douyin/internal/dy"
)

func TestCaptionFriendRecommendPill(t *testing.T) {
	p := stub("推荐", 1)
	a := withRoots(&app{pages: []*page{p}})
	var opened []string
	a.openAuthorFn = func(_ *page, name, id string) { opened = append(opened, name+" "+id) }
	tt := newTester(a)
	tt.Frame()
	if _, ok := tt.Find("泪未凉 推荐"); ok {
		t.Fatal("pill shown without a recommender")
	}
	p.list[0].v.Recommenders = []dy.Recommender{{User: dy.User{ID: "sec-a", Name: "泪未凉", Avatar: "https://example.org/a.jpg"}}}
	tt.Frame()
	if !tt.HasText("泪未凉 推荐") {
		t.Fatalf("pill missing: %q", tt.Texts())
	}
	if err := tt.Click("泪未凉 推荐"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != "泪未凉 sec-a" {
		t.Fatalf("opened %q", opened)
	}
}
