package app

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// localBiliCreatorEntry is one line of local-bili-creators.json. The file is
// generated from every local creator found and kept up to date on each scan;
// avatar may be edited by hand to set or override a creator's avatar URL.
type localBiliCreatorEntry struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Path   string `json:"path,omitempty"`
	Avatar string `json:"avatar,omitempty"`
}

type localBiliCreatorConfig struct {
	Creators []localBiliCreatorEntry `json:"creators"`
}

func (a *app) localBiliCreatorsPath() string {
	if a.settingsFile == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.settingsFile), "local-bili-creators.json")
}

// localBiliSyncCreators merges every scanned local creator into the creator
// JSON config (adding new ones, refreshing names/paths) and applies the avatar
// links from it back to the creators shown by MyBiLocal.
func (a *app) localBiliSyncCreators(creators []localCreator) []localCreator {
	path := a.localBiliCreatorsPath()
	if path == "" {
		return creators
	}
	var cfg localBiliCreatorConfig
	existed := false
	if raw, err := os.ReadFile(path); err == nil && len(raw) > 0 {
		existed = true
		if err := json.Unmarshal(raw, &cfg); err != nil {
			log.Printf("local bili creators: read %s: %v", path, err)
			return creators
		}
	}
	changed := !existed
	if cfg.Creators == nil {
		cfg.Creators = []localBiliCreatorEntry{}
	}
	byID := make(map[string]int, len(cfg.Creators))
	for i, e := range cfg.Creators {
		if e.ID != "" {
			byID[e.ID] = i
		}
	}
	for i := range creators {
		c := &creators[i]
		if c.ID == "" {
			continue
		}
		if j, ok := byID[c.ID]; ok {
			e := &cfg.Creators[j]
			if e.Name != c.Name {
				e.Name = c.Name
				changed = true
			}
			if e.Path != c.Path {
				e.Path = c.Path
				changed = true
			}
			if e.Avatar != "" {
				c.Avatar = e.Avatar
			}
			continue
		}
		cfg.Creators = append(cfg.Creators, localBiliCreatorEntry{
			ID: c.ID, Name: c.Name, Path: c.Path, Avatar: c.Avatar,
		})
		byID[c.ID] = len(cfg.Creators) - 1
		changed = true
	}
	if changed {
		sort.SliceStable(cfg.Creators, func(i, j int) bool {
			a, b := strings.ToLower(cfg.Creators[i].Name), strings.ToLower(cfg.Creators[j].Name)
			if a == b {
				return cfg.Creators[i].ID < cfg.Creators[j].ID
			}
			return a < b
		})
		raw, err := json.MarshalIndent(cfg, "", "  ")
		if err == nil {
			raw = append(raw, '\n')
			if err = writeFileAtomic(filepath.Dir(path), path, raw); err != nil {
				log.Printf("local bili creators: write %s: %v", path, err)
			}
		}
	}
	return creators
}

// localBiliEnsureCreatorsConfig writes/refreshes the shared local creators
// config with every known local creator and returns its path.
func (a *app) localBiliEnsureCreatorsConfig() string {
	path := a.localBiliCreatorsPath()
	if path == "" {
		return ""
	}
	a.lv.following.creators = a.localBiliSyncCreators(a.lv.following.creators)
	return path
}

func (a *app) localBiliReloadCreatorsConfig() {
	a.lv.following.creators = a.localBiliSyncCreators(a.lv.following.creators)
	if a.lv.following.loaded {
		a.saveLocalFollowing(a.lv.following)
	}
	a.redraw()
}
