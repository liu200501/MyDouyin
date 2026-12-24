package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"douyin/internal/dy"
)

// localBiliStore is MyBiLocal's own likes, favorite folders and watch history,
// kept separate from MyDyLocal's local-videos.json.
type localBiliVideoStat struct {
	Liked    bool      `json:"liked,omitempty"`
	Folders  []string  `json:"folders,omitempty"`
	Plays    int       `json:"plays,omitempty"`
	ViewedAt time.Time `json:"viewedAt,omitempty"`
	Coined   int       `json:"coined,omitempty"`
}

type localBiliStore struct {
	Folders []localFavFolder           `json:"folders,omitempty"`
	Videos  map[string]localBiliVideoStat `json:"videos,omitempty"`
	file    string
}

func (a *app) localBiliDataSource() string {
	if a.lv.store.BiliDataSource == "dy" {
		return "dy"
	}
	return "bili"
}

func (a *app) initLocalBiliStore() {
	if a.settingsFile == "" {
		return
	}
	a.lvBili.file = filepath.Join(filepath.Dir(a.settingsFile), "local-bili.json")
	if a.lvBili.Videos == nil {
		a.lvBili.Videos = map[string]localBiliVideoStat{}
	}
	data, err := os.ReadFile(a.lvBili.file)
	if err != nil || len(data) == 0 {
		return
	}
	var st localBiliStore
	if json.Unmarshal(data, &st) == nil {
		if st.Videos != nil {
			a.lvBili.Videos = st.Videos
		}
		a.lvBili.Folders = st.Folders
	}
}

func (a *app) saveLocalBiliStore() {
	if a.lvBili.file == "" {
		return
	}
	data, err := json.MarshalIndent(a.lvBili, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(a.lvBili.file, data, 0644)
}

// localBiliStat reads the active MyBiLocal data source for key.
func (a *app) localBiliStat(key string) localStat {
	if a.localBiliDataSource() == "dy" {
		return a.lv.store.Videos[key]
	}
	st := a.lvBili.Videos[key]
	return localStat{
		Plays:       st.Plays,
		Liked:       st.Liked,
		Saved:       len(st.Folders) > 0,
		Folders:     slices.Clone(st.Folders),
		Coined:      st.Coined,
		Recommended: a.lv.store.Videos[key].Recommended,
		Danmaku:     a.lv.store.Videos[key].Danmaku,
	}
}

func (a *app) localBiliSetStat(key string, st localStat) {
	if a.localBiliDataSource() == "dy" {
		a.lv.put(key, st)
		return
	}
	cur := a.lvBili.Videos[key]
	cur.Liked, cur.Plays, cur.Coined = st.Liked, st.Plays, st.Coined
	if !st.Saved {
		cur.Folders = nil
	} else if len(st.Folders) > 0 {
		cur.Folders = slices.Clone(st.Folders)
	} else if len(cur.Folders) == 0 {
		cur.Folders = []string{localDefaultFavFolder}
	}
	cur.ViewedAt = time.Now()
	a.lvBili.Videos[key] = cur
	a.saveLocalBiliStore()
}

func (a *app) localBiliFavFolders() []localFavFolder {
	if a.localBiliDataSource() == "dy" {
		return a.localFavFolders()
	}
	if len(a.lvBili.Folders) == 0 {
		return []localFavFolder{{ID: localDefaultFavFolder, Name: "默认收藏夹"}}
	}
	return slices.Clone(a.lvBili.Folders)
}

func (a *app) localBiliAddFavFolder(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if a.localBiliDataSource() == "dy" {
		return a.localAddFavFolder(name)
	}
	for _, f := range a.lvBili.Folders {
		if f.Name == name {
			return f.ID
		}
	}
	id := fmt.Sprintf("fav-%d", len(a.lvBili.Folders)+1)
	for slices.ContainsFunc(a.lvBili.Folders, func(f localFavFolder) bool { return f.ID == id }) {
		id += "-x"
	}
	a.lvBili.Folders = append(a.lvBili.Folders, localFavFolder{ID: id, Name: name})
	a.saveLocalBiliStore()
	return id
}

// localBiliInvalidateLists drops cached local grids so favorite/like changes
// show up immediately on MyBiLocal pages.
func (a *app) localBiliInvalidateLists() {
	u := a.localState()
	if u.biliLists != nil {
		clear(u.biliLists)
	}
	if u.biliGridCount != nil {
		for k := range u.biliGridCount {
			if k != "local-home" {
				delete(u.biliGridCount, k)
			}
		}
	}
}

func (a *app) localBiliFolderVideos(folderID string) []dy.Video {
	var out []dy.Video
	for _, v := range a.localAllVideos() {
		if slices.Contains(a.localBiliStat(localVideoPath(v)).Folders, folderID) {
			out = append(out, v)
		}
	}
	return out
}

func (a *app) localBiliLikedVideos() []dy.Video {
	var out []dy.Video
	for _, v := range a.localAllVideos() {
		if a.localBiliStat(localVideoPath(v)).Liked {
			out = append(out, v)
		}
	}
	return out
}

func (a *app) localBiliHistoryVideos() []dy.Video {
	var out []dy.Video
	for _, v := range a.localAllVideos() {
		if a.localBiliStat(localVideoPath(v)).Plays > 0 {
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return a.localBiliStat(localVideoPath(out[i])).Plays > a.localBiliStat(localVideoPath(out[j])).Plays
	})
	return out
}
