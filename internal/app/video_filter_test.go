package app

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"douyin/internal/dy"
)

func TestVideoFilterRuleMatchesFields(t *testing.T) {
	feed := &page{title: "推荐"}
	a := &app{mode: modeDouyin, feed: feed, videoFilterOn: true}
	v := dy.Video{
		ID: "1", Desc: "猫咪日常", Author: "猫猫", Likes: 12000,
		Duration: 30 * time.Second, Ad: true,
	}
	cases := []struct {
		name string
		rule videoFilterRule
		want bool
	}{
		{"description contains", videoFilterRule{Enable: true, Field: videoFilterFieldDesc, Op: videoFilterOpContains, Value: "猫咪"}, true},
		{"author regex", videoFilterRule{Enable: true, Field: videoFilterFieldAuthor, Op: videoFilterOpRegex, Value: "^猫"}, true},
		{"likes greater", videoFilterRule{Enable: true, Field: videoFilterFieldLikes, Op: videoFilterOpGT, Value: "10000"}, true},
		{"duration less", videoFilterRule{Enable: true, Field: videoFilterFieldDuration, Op: videoFilterOpLT, Value: "20"}, false},
		{"ad is true", videoFilterRule{Enable: true, Field: videoFilterFieldIsAds, Op: videoFilterOpEQ, Value: "true"}, true},
		{"unknown text", videoFilterRule{Enable: true, Field: videoFilterFieldDesc, Op: videoFilterOpContains, Value: "狗狗"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a.videoFilterRules = []videoFilterRule{tc.rule}
			if got := a.skips(feed, v); got != tc.want {
				t.Fatalf("skips = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestVideoFilterScopeLimitsRule(t *testing.T) {
	feed := &page{title: "推荐"}
	search := &page{title: "搜索：猫", query: "猫"}
	a := &app{
		mode: modeDouyin, feed: feed, videoFilterOn: true,
		videoFilterRules: []videoFilterRule{{
			Enable: true, Scope: videoFilterScopeSearch,
			Field: videoFilterFieldDesc, Op: videoFilterOpContains, Value: "猫",
		}},
	}
	v := dy.Video{Desc: "猫咪"}
	if a.skips(feed, v) {
		t.Fatal("a search-only rule filtered the recommendation feed")
	}
	if !a.skips(search, v) {
		t.Fatal("a search rule did not filter a search page")
	}
	if !a.videoFilterActive(search) || a.videoFilterActive(feed) {
		t.Fatalf("active: search=%v feed=%v, want true, false",
			a.videoFilterActive(search), a.videoFilterActive(feed))
	}
}

func TestVideoFilterValidation(t *testing.T) {
	cases := []struct {
		name string
		rule videoFilterRule
		want string
	}{
		{"missing name", videoFilterRule{Field: videoFilterFieldDesc, Op: videoFilterOpContains, Value: "猫"}, "请填写规则名称"},
		{"missing field", videoFilterRule{Name: "x", Op: videoFilterOpContains, Value: "猫"}, "请选择字段"},
		{"bad regex", videoFilterRule{Name: "x", Field: videoFilterFieldDesc, Op: videoFilterOpRegex, Value: "["}, "正则表达式无效"},
		{"bad number", videoFilterRule{Name: "x", Field: videoFilterFieldLikes, Op: videoFilterOpGT, Value: "many"}, "数字格式不正确"},
		{"valid", videoFilterRule{Name: "x", Field: videoFilterFieldDesc, Op: videoFilterOpContains, Value: "猫"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := videoFilterRuleError(tc.rule); got != tc.want {
				t.Fatalf("rule error = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestVideoFilterSettingsRoundTrip(t *testing.T) {
	in := defaultSettings
	in.VideoFilter = true
	in.VideoFilterRules = []videoFilterRule{{
		Enable: true, Name: "猫咪", Scope: videoFilterScopeFeed,
		Field: videoFilterFieldAuthor, Op: videoFilterOpContains,
		Value: "猫", Remarks: "不想看",
	}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out settings
	if !parseSettingsJSON(raw, &out) {
		t.Fatal("settings JSON did not parse")
	}
	if !out.VideoFilter || !slices.Equal(out.VideoFilterRules, in.VideoFilterRules) {
		t.Fatalf("video filter round trip = %+v", out.VideoFilterRules)
	}
	if !in.equal(out) {
		t.Fatal("settings with video filters compare unequal after a round trip")
	}
}

func TestVideoFilterSaveEditDelete(t *testing.T) {
	a := &app{mode: modeDouyin}
	a.newVideoFilterRule()
	a.videoFilterDraft.Name = "猫咪"
	a.videoFilterDraft.Field = videoFilterFieldAuthor
	a.videoFilterDraft.Op = videoFilterOpContains
	a.videoFilterDraft.Value = "猫"
	a.saveVideoFilterRule()
	if len(a.videoFilterRules) != 1 || a.videoFilterRules[0].Name != "猫咪" {
		t.Fatalf("after add: %+v", a.videoFilterRules)
	}
	a.editVideoFilterRule(0)
	a.videoFilterDraft.Value = "狗狗"
	a.saveVideoFilterRule()
	if len(a.videoFilterRules) != 1 || a.videoFilterRules[0].Value != "狗狗" {
		t.Fatalf("after edit: %+v", a.videoFilterRules)
	}
	a.deleteVideoFilterRule(0)
	if len(a.videoFilterRules) != 0 {
		t.Fatalf("after delete: %+v", a.videoFilterRules)
	}
}

func TestVideoFilterPrunesLoadedList(t *testing.T) {
	feed := &page{title: "推荐", done: true, list: []*slot{
		{v: dy.Video{ID: "keep", Desc: "狗狗"}},
		{v: dy.Video{ID: "drop", Desc: "猫咪"}},
	}}
	a := &app{
		mode: modeDouyin, feed: feed, stacks: map[*page][]*page{feed: []*page{feed}}, videoFilterOn: true,
		videoFilterRules: []videoFilterRule{{
			Enable: true, Scope: videoFilterScopeFeed,
			Field: videoFilterFieldDesc, Op: videoFilterOpContains, Value: "猫",
		}},
	}
	a.videoFilterChanged()
	if len(feed.list) != 1 || feed.list[0].v.ID != "keep" {
		t.Fatalf("pruned feed = %+v", feed.list)
	}
}
