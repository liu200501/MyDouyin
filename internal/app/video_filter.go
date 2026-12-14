package app

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"douyin/internal/dy"
)

// videoFilterRule is one user rule for hiding videos from Douyin's lists.
// A rule has one condition; several rules are ORed, as the userscript's
// video filter does.
type videoFilterRule struct {
	Enable  bool   `json:"enable"`
	Name    string `json:"name"`
	Scope   string `json:"scope,omitempty"`
	Field   string `json:"field"`
	Op      string `json:"op"`
	Value   string `json:"value"`
	Remarks string `json:"remarks,omitempty"`
}

const (
	videoFilterScopeAll    = "all"
	videoFilterScopeFeed   = "feed"
	videoFilterScopeFollow = "follow"
	videoFilterScopeFriend = "friends"
	videoFilterScopeSearch = "search"
	videoFilterScopeAuthor = "author"
	videoFilterScopeMix    = "mix"
	videoFilterScopePicks  = "picks"

	videoFilterFieldDesc      = "desc"
	videoFilterFieldAuthor    = "author"
	videoFilterFieldAwemeID   = "awemeId"
	videoFilterFieldDuration  = "duration"
	videoFilterFieldLikes     = "likes"
	videoFilterFieldComments  = "comments"
	videoFilterFieldCollects  = "collects"
	videoFilterFieldShares    = "shares"
	videoFilterFieldWidth     = "width"
	videoFilterFieldHeight    = "height"
	videoFilterFieldIsAds     = "isAds"
	videoFilterFieldIsLive    = "isLive"
	videoFilterFieldIsPicture = "isPicture"
	videoFilterFieldIsFollow  = "isFollow"
	videoFilterFieldMixName   = "mixName"
	videoFilterFieldMusicName = "musicTitle"

	videoFilterOpContains = "contains"
	videoFilterOpRegex    = "regex"
	videoFilterOpGT       = "gt"
	videoFilterOpGTE      = "gte"
	videoFilterOpLT       = "lt"
	videoFilterOpLTE      = "lte"
	videoFilterOpEQ       = "eq"
	videoFilterOpNE       = "ne"
)

type videoFilterOption struct {
	value string
	label string
}

var videoFilterScopeOptions = []videoFilterOption{
	{videoFilterScopeAll, "全部"},
	{videoFilterScopeFeed, "推荐"},
	{videoFilterScopeFollow, "关注"},
	{videoFilterScopeFriend, "朋友"},
	{videoFilterScopeSearch, "搜索"},
	{videoFilterScopeAuthor, "用户主页"},
	{videoFilterScopeMix, "合集"},
	{videoFilterScopePicks, "精选"},
}

var videoFilterFieldOptions = []videoFilterOption{
	{videoFilterFieldDesc, "文案"},
	{videoFilterFieldAuthor, "作者"},
	{videoFilterFieldAwemeID, "视频 ID"},
	{videoFilterFieldDuration, "时长（秒）"},
	{videoFilterFieldLikes, "点赞数"},
	{videoFilterFieldComments, "评论数"},
	{videoFilterFieldCollects, "收藏数"},
	{videoFilterFieldShares, "分享数"},
	{videoFilterFieldWidth, "宽度"},
	{videoFilterFieldHeight, "高度"},
	{videoFilterFieldIsAds, "广告"},
	{videoFilterFieldIsLive, "直播"},
	{videoFilterFieldIsPicture, "图文"},
	{videoFilterFieldIsFollow, "已关注作者"},
	{videoFilterFieldMixName, "合集名"},
	{videoFilterFieldMusicName, "音乐名"},
}

var videoFilterStringOps = []videoFilterOption{
	{videoFilterOpContains, "包含"},
	{videoFilterOpRegex, "匹配正则"},
}

var videoFilterNumberOps = []videoFilterOption{
	{videoFilterOpGT, "大于"},
	{videoFilterOpGTE, "大于等于"},
	{videoFilterOpLT, "小于"},
	{videoFilterOpLTE, "小于等于"},
	{videoFilterOpEQ, "等于"},
	{videoFilterOpNE, "不等于"},
}

var videoFilterBoolOps = []videoFilterOption{
	{videoFilterOpEQ, "等于"},
	{videoFilterOpNE, "不等于"},
}

func videoFilterOptionLabel(options []videoFilterOption, value string) string {
	for _, opt := range options {
		if opt.value == value {
			return opt.label
		}
	}
	return value
}

func videoFilterFieldLabel(field string) string {
	return videoFilterOptionLabel(videoFilterFieldOptions, field)
}

func videoFilterOpLabel(op string) string {
	for _, list := range [][]videoFilterOption{videoFilterStringOps, videoFilterNumberOps, videoFilterBoolOps} {
		if label := videoFilterOptionLabel(list, op); label != op {
			return label
		}
	}
	return op
}

// videoFilterKind is a field's compare kind: string, number, or bool.
func videoFilterKind(field string) string {
	switch field {
	case videoFilterFieldDesc, videoFilterFieldAuthor, videoFilterFieldAwemeID, videoFilterFieldMixName, videoFilterFieldMusicName:
		return "string"
	case videoFilterFieldDuration, videoFilterFieldLikes, videoFilterFieldComments, videoFilterFieldCollects,
		videoFilterFieldShares, videoFilterFieldWidth, videoFilterFieldHeight:
		return "number"
	case videoFilterFieldIsAds, videoFilterFieldIsLive, videoFilterFieldIsPicture, videoFilterFieldIsFollow:
		return "bool"
	default:
		return ""
	}
}

func videoFilterOpsFor(field string) []videoFilterOption {
	switch videoFilterKind(field) {
	case "string":
		return videoFilterStringOps
	case "number":
		return videoFilterNumberOps
	case "bool":
		return videoFilterBoolOps
	default:
		return nil
	}
}

func videoFilterDefaultOp(field string) string {
	switch videoFilterKind(field) {
	case "number":
		return videoFilterOpGT
	case "bool":
		return videoFilterOpEQ
	default:
		return videoFilterOpContains
	}
}

// videoFilterPageKind names the list p belongs to, following p.from for a
// playing overlay. It returns "" for lists the filter does not apply to,
// such as 本地.
func (a *app) videoFilterPageKind(p *page) string {
	for q := p; q != nil; q = q.from {
		switch {
		case q == a.feed:
			return videoFilterScopeFeed
		case q == a.picks, q == a.orbitPicks:
			return videoFilterScopePicks
		case q == a.follow:
			return videoFilterScopeFollow
		case q == a.friends:
			return videoFilterScopeFriend
		case q.authorID != "":
			return videoFilterScopeAuthor
		case strings.HasPrefix(q.title, mixTitle):
			return videoFilterScopeMix
		case q.query != "":
			return videoFilterScopeSearch
		}
	}
	return ""
}

func videoFilterScopeMatches(scope, kind string) bool {
	if kind == "" {
		return false
	}
	return scope == "" || scope == videoFilterScopeAll || scope == kind
}

// videoFilterActive reports whether any enabled rule applies to p. The
// page fetcher uses it to know that an empty batch may be the filter's doing.
func (a *app) videoFilterActive(p *page) bool {
	if !a.videoFilterOn || a.mode != modeDouyin {
		return false
	}
	kind := a.videoFilterPageKind(p)
	for _, rule := range a.videoFilterRules {
		if rule.Enable && videoFilterScopeMatches(rule.Scope, kind) {
			return true
		}
	}
	return false
}

// videoFilterSkips reports whether v matches a rule that applies to p.
func (a *app) videoFilterSkips(p *page, v dy.Video) bool {
	if !a.videoFilterOn || a.mode != modeDouyin {
		return false
	}
	kind := a.videoFilterPageKind(p)
	for _, rule := range a.videoFilterRules {
		if !rule.Enable || !videoFilterScopeMatches(rule.Scope, kind) {
			continue
		}
		if videoFilterRuleMatches(v, rule) {
			return true
		}
	}
	return false
}

func videoFilterRuleMatches(v dy.Video, rule videoFilterRule) bool {
	value, ok := videoFilterValue(v, rule.Field)
	if !ok {
		return false
	}
	switch videoFilterKind(rule.Field) {
	case "string":
		return videoFilterMatchString(value.(string), rule)
	case "number":
		return videoFilterMatchNumber(value.(float64), rule)
	case "bool":
		return videoFilterMatchBool(value.(bool), rule)
	default:
		return false
	}
}

func videoFilterValue(v dy.Video, field string) (any, bool) {
	switch field {
	case videoFilterFieldDesc:
		return v.Desc, true
	case videoFilterFieldAuthor:
		return v.Author, true
	case videoFilterFieldAwemeID:
		return v.ID, true
	case videoFilterFieldDuration:
		return v.Duration.Seconds(), true
	case videoFilterFieldLikes:
		return float64(v.Likes), true
	case videoFilterFieldComments:
		return float64(v.Comments), true
	case videoFilterFieldCollects:
		return float64(v.Collects), true
	case videoFilterFieldShares:
		return float64(v.Shares), true
	case videoFilterFieldWidth:
		return float64(v.W), true
	case videoFilterFieldHeight:
		return float64(v.H), true
	case videoFilterFieldIsAds:
		return v.Ad, true
	case videoFilterFieldIsLive:
		return v.Live != nil, true
	case videoFilterFieldIsPicture:
		return v.IsAlbum(), true
	case videoFilterFieldIsFollow:
		return v.AuthorFollow != 0, true
	case videoFilterFieldMixName:
		return v.Mix.Name, true
	case videoFilterFieldMusicName:
		if v.MusicTitle != "" {
			return v.MusicTitle, true
		}
		if v.Album != nil {
			return v.Album.MusicTitle, true
		}
		return "", true
	default:
		return nil, false
	}
}

func videoFilterMatchString(value string, rule videoFilterRule) bool {
	switch rule.Op {
	case videoFilterOpContains:
		return strings.Contains(strings.ToLower(value), strings.ToLower(strings.TrimSpace(rule.Value)))
	case videoFilterOpRegex:
		re := videoFilterRegexp(rule.Value)
		return re != nil && re.MatchString(value)
	default:
		return false
	}
}

func videoFilterMatchNumber(value float64, rule videoFilterRule) bool {
	want, err := strconv.ParseFloat(strings.TrimSpace(rule.Value), 64)
	if err != nil {
		return false
	}
	switch rule.Op {
	case videoFilterOpGT:
		return value > want
	case videoFilterOpGTE:
		return value >= want
	case videoFilterOpLT:
		return value < want
	case videoFilterOpLTE:
		return value <= want
	case videoFilterOpEQ:
		return value == want
	case videoFilterOpNE:
		return value != want
	default:
		return false
	}
}

func videoFilterMatchBool(value bool, rule videoFilterRule) bool {
	want, ok := videoFilterBoolValue(rule.Value)
	if !ok {
		return false
	}
	switch rule.Op {
	case videoFilterOpEQ, "":
		return value == want
	case videoFilterOpNE:
		return value != want
	default:
		return false
	}
}

func videoFilterBoolValue(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "是", "yes":
		return true, true
	case "false", "0", "否", "no":
		return false, true
	default:
		return false, false
	}
}

var videoFilterRegexCache = struct {
	sync.Mutex
	m map[string]*regexp.Regexp
}{m: map[string]*regexp.Regexp{}}

func videoFilterRegexp(pattern string) *regexp.Regexp {
	videoFilterRegexCache.Lock()
	defer videoFilterRegexCache.Unlock()
	if re, ok := videoFilterRegexCache.m[pattern]; ok {
		return re
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		re = nil
	}
	videoFilterRegexCache.m[pattern] = re
	return re
}

// videoFilterRuleError is the reason rule cannot be saved, or "" if it can.
func videoFilterRuleError(rule videoFilterRule) string {
	if strings.TrimSpace(rule.Name) == "" {
		return "请填写规则名称"
	}
	kind := videoFilterKind(rule.Field)
	if kind == "" {
		return "请选择字段"
	}
	validOp := false
	for _, opt := range videoFilterOpsFor(rule.Field) {
		if opt.value == rule.Op {
			validOp = true
			break
		}
	}
	if !validOp {
		return "请选择条件"
	}
	value := strings.TrimSpace(rule.Value)
	if value == "" {
		return "请填写属性值"
	}
	switch kind {
	case "number":
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return "数字格式不正确"
		}
	case "bool":
		if _, ok := videoFilterBoolValue(value); !ok {
			return "请填写是或否"
		}
	case "string":
		if rule.Op == videoFilterOpRegex && videoFilterRegexp(value) == nil {
			return "正则表达式无效"
		}
	}
	return ""
}

// videoFilterRuleSummary is a rule as the dialog lists it, such as
// "作者 包含 \"猫\"".
func videoFilterRuleSummary(rule videoFilterRule) string {
	field := tl(videoFilterFieldLabel(rule.Field))
	op := tl(videoFilterOpLabel(rule.Op))
	value := strings.TrimSpace(rule.Value)
	if videoFilterKind(rule.Field) == "bool" {
		if b, ok := videoFilterBoolValue(value); ok {
			value = tl(onOff(b, "是", "否"))
		}
	}
	if videoFilterKind(rule.Field) == "string" && value != "" {
		value = "\"" + value + "\""
	}
	return fmt.Sprintf("%s %s %s", field, op, value)
}

func videoFilterCloneRules(rules []videoFilterRule) []videoFilterRule {
	if len(rules) == 0 {
		return nil
	}
	return append([]videoFilterRule(nil), rules...)
}

func (a *app) setVideoFilterOn(on bool) {
	a.videoFilterOn = on
	a.pruneSkipped()
}

func (a *app) videoFilterChanged() {
	a.pruneSkipped()
}
