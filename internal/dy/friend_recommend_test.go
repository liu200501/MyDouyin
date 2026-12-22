package dy

import (
	"encoding/json"
	"testing"
)

func TestVideosFriendRecommenders(t *testing.T) {
	raw := `{"aweme_list":[{"aweme_id":"v","video":{"play_addr":{"url_list":["https://example.org/aweme/v1/play?id=a"]}},
		"friend_recommend_info":{
			"primary_label_user":{"user":{"nickname":"泪未凉","sec_uid":"sec-a","uid":123456789012345,"avatar_thumb":{"url_list":["https://example.org/a.jpg"]}}},
			"label_user_list":[
				{"user":{"nickname":"泪未凉","sec_uid":"sec-a","uid":"1","avatar_thumb":{"url_list":["https://example.org/a.jpg"]}}},
				{"user":{"nickname":"朋友乙","sec_uid":"sec-b","uid":"2","avatar_thumb":{"url_list":["https://example.org/b.jpg"]}}}
			]}}]}`
	var list awemeList
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		t.Fatal(err)
	}
	vs := videos(list.List)
	if len(vs) != 1 || len(vs[0].Recommenders) != 2 {
		t.Fatalf("videos = %+v", vs)
	}
	if r := vs[0].Recommenders[0]; r.Name != "泪未凉" || r.ID != "sec-a" || r.UID != "123456789012345" || r.Avatar == "" {
		t.Fatalf("first recommender = %+v", r)
	}
	if r := vs[0].Recommenders[1]; r.Name != "朋友乙" || r.ID != "sec-b" {
		t.Fatalf("second recommender = %+v", r)
	}
}
