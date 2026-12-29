package bili

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// FollowingList reads one page of the signed-in user's complete following list
// (关注博主) from /x/relation/followings. page is 1-based, ps caps at 50, and
// order is "desc" (most recently followed first, the web default) or "asc".
func (c *Client) FollowingList(ctx context.Context, page, ps int, order string) (FollowingPage, error) {
	if err := c.requireLogin(); err != nil {
		return FollowingPage{}, err
	}
	if page < 1 {
		page = 1
	}
	if ps < 1 || ps > 50 {
		ps = 50
	}
	if order != "asc" {
		order = "desc"
	}
	mid, err := c.signedInMID(ctx)
	if err != nil {
		return FollowingPage{}, err
	}
	vmid := strconv.FormatInt(mid, 10)
	params := map[string]string{
		"vmid":       vmid,
		"pn":         strconv.Itoa(page),
		"ps":         strconv.Itoa(ps),
		"order":      order,
		"order_type": "attention",
	}
	ref := "https://space.bilibili.com/" + vmid + "/relation/follow"
	data, _, err := c.getAPI(ctx, "/x/relation/followings", params, true, ref)
	if err != nil {
		return FollowingPage{}, err
	}
	var payload struct {
		List []struct {
			MID       flexInt64 `json:"mid"`
			Attribute int       `json:"attribute"` // 2 = following, 6 = mutual
			MTime     int64     `json:"mtime"`
			UName     string    `json:"uname"`
			Face      string    `json:"face"`
			Sign      string    `json:"sign"`
			Special   int       `json:"special"` // 1 = 特别关注
			Fans      int64     `json:"fans"`
			LevelInfo struct {
				CurrentLevel int `json:"current_level"`
			} `json:"level_info"`
			Official struct {
				Title string `json:"title"`
				Type  int    `json:"type"` // -1 = 无认证
			} `json:"official"`
			VIP struct {
				Type int `json:"type"` // > 0 = 大会员
			} `json:"vip"`
		} `json:"list"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return FollowingPage{}, err
	}
	out := FollowingPage{Total: payload.Total}
	for _, u := range payload.List {
		if u.MID <= 0 {
			continue
		}
		official := ""
		if u.Official.Type != -1 {
			official = strings.TrimSpace(u.Official.Title)
		}
		out.Items = append(out.Items, FollowedUp{
			MID:      int64(u.MID),
			Name:     strings.TrimSpace(u.UName),
			Avatar:   NormalizeImageURL(u.Face),
			Sign:     strings.TrimSpace(u.Sign),
			Level:    u.LevelInfo.CurrentLevel,
			Fans:     u.Fans,
			VIP:      u.VIP.Type > 0,
			Official: official,
			Mutual:   u.Attribute == 6,
			Special:  u.Special == 1,
			MTime:    u.MTime,
		})
	}
	switch {
	case payload.Total > 0:
		out.HasMore = page*ps < payload.Total && len(out.Items) > 0
	case len(payload.List) > 0:
		// Some responses omit total; a full page then means there may be more.
		out.HasMore = len(out.Items) >= ps
	}
	return out, nil
}
