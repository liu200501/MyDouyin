package app

import (
	"cmp"
	mrand "math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"douyin/internal/dy"
)

func localSkipName(name string, isDir bool) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	return isDir && (strings.HasPrefix(name, "$") || name == "System Volume Information")
}

func sortLocalEntries(entries []os.DirEntry) {
	slices.SortStableFunc(entries, func(a, b os.DirEntry) int {
		if a.IsDir() != b.IsDir() {
			if a.IsDir() {
				return -1
			}
			return 1
		}
		if localNaturalLess(a.Name(), b.Name()) {
			return -1
		}
		if localNaturalLess(b.Name(), a.Name()) {
			return 1
		}
		return cmp.Compare(a.Name(), b.Name())
	})
}

var _ = filepath.Base

func (a *app) localFlatPager(filter localFilter) dy.Pager[dy.Video] {
	l := &a.lv
	folders, stats := slices.Clone(l.store.Folders), cloneLocalStats(l.store.Videos)
	rng := mrand.New(mrand.NewPCG(mrand.Uint64(), mrand.Uint64()))
	served := false
	return func() ([]dy.Video, error) {
		if served || len(folders) == 0 {
			return nil, nil
		}
		served = true
		files, err := scanLocal(folders)
		if err != nil {
			if len(files) == 0 {
				return nil, err
			}
		}
		files = orderLocal(files, stats, filter, rng)
		vs := make([]dy.Video, len(files))
		for i, f := range files {
			vs[i] = f.video(stats[f.path], l.files.playURL(f.path))
		}
		return vs, nil
	}
}

func (a *app) localRootPager() dy.Pager[dy.Video] {
	l := &a.lv
	folders := slices.Clone(l.store.Folders)
	filter := l.filter
	libs := a.localOpenListLibraries()
	if filter.category != "" || filter.shelf != localAll {
		return a.localFlatPager(filter)
	}
	served := false
	return func() ([]dy.Video, error) {
		if served {
			return nil, nil
		}
		served = true
		out := make([]dy.Video, 0, len(folders)+len(libs))
		for _, dir := range folders {
			out = append(out, localFolderVideo(dir))
		}
		for _, lib := range libs {
			out = append(out, openListLibVideo(lib.ID, lib.Name))
		}
		return out, nil
	}
}

func (a *app) localFolderPager(dir string, filter localFilter) dy.Pager[dy.Video] {
	l := &a.lv
	stats := cloneLocalStats(l.store.Videos)
	files := &l.files
	served := false
	return func() ([]dy.Video, error) {
		if served {
			return nil, nil
		}
		served = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		sortLocalEntries(entries)
		out := make([]dy.Video, 0, len(entries))
		for _, ent := range entries {
			name := ent.Name()
			isDir := ent.IsDir()
			if localSkipName(name, isDir) {
				continue
			}
			p := filepath.Join(dir, name)
			info, err := os.Stat(p)
			if err != nil || !info.Mode().IsRegular() && !info.IsDir() {
				continue
			}
			if isDir {
				if filter.category == "" && filter.shelf == localAll {
					out = append(out, localFolderVideo(p))
				}
				continue
			}
			if !localVideoExts[strings.ToLower(filepath.Ext(name))] || !filter.keeps(stats[p]) {
				continue
			}
			out = append(out, localFile{path: p, mod: info.ModTime(), size: info.Size()}.video(stats[p], files.playURL(p)))
		}
		return out, nil
	}
}
