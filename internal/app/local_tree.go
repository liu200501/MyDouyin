package app

import (
	"net/url"
	pathpkg "path"
	"path/filepath"
	"strings"

	"douyin/internal/dy"
)

type localPageKind uint8

const (
	localPageRoot localPageKind = iota
	localPageFolder
	localPageRemote
	localPageCreator
	localPageCreatorWorks
	localPageCollection
	localPageFollow
)

// localPageState tells which local source a grid page shows: the root
// sources, a folder on disk, or a folder inside an OpenList library.
type localPageState struct {
	kind       localPageKind
	path       string
	libID      string
	remotePath string
	creatorID  string
	collection string
	tab        string // creator profile tab: "" or 作品, 合集
}

const (
	localFolderPrefix = "localfolder:"
	openListLibPrefix = "openlistlib:"
	openListDirPrefix = "openlistdir:"
	openListLocalName = "openlist:"
	localCreatorIDPfx = "lc:"
)

func isLocalFolderID(id string) bool { return strings.HasPrefix(id, localFolderPrefix) }
func isOpenListLibID(id string) bool { return strings.HasPrefix(id, openListLibPrefix) }
func isOpenListDirID(id string) bool { return strings.HasPrefix(id, openListDirPrefix) }

func makeOpenListVideoID(libID, path string) string {
	return localIDPrefix + openListLocalName + url.QueryEscape(libID) + ":" + url.QueryEscape(path)
}

func localCreatorKey(libID, path string) string {
	if libID == "" {
		return localCreatorIDPfx + "local:" + path
	}
	return localCreatorIDPfx + "ol:" + libID + ":" + path
}

func parseOpenListVideoID(id string) (libID, path string, ok bool) {
	if !strings.HasPrefix(id, localIDPrefix+openListLocalName) {
		return "", "", false
	}
	rest := strings.TrimPrefix(id, localIDPrefix+openListLocalName)
	libEsc, pathEsc, found := strings.Cut(rest, ":")
	if !found {
		return "", "", false
	}
	libID, err1 := url.QueryUnescape(libEsc)
	path, err2 := url.QueryUnescape(pathEsc)
	if err1 != nil || err2 != nil || libID == "" || path == "" {
		return "", "", false
	}
	return libID, path, true
}

func isOpenListLocal(v dy.Video) bool {
	_, _, ok := parseOpenListVideoID(v.ID)
	return ok
}

// localVideoNameFromKey returns only the file name for a local video key
// (localVideoPath(v)), decoding OpenList paths before taking their base name.
func localVideoNameFromKey(key string) string {
	if key == "" {
		return ""
	}
	id := key
	if !strings.HasPrefix(id, localIDPrefix) {
		id = localIDPrefix + id
	}
	if _, remotePath, ok := parseOpenListVideoID(id); ok {
		return pathpkg.Base(strings.TrimRight(remotePath, "/"))
	}
	if isLocalFolderID(key) || isOpenListLibID(key) || isOpenListDirID(key) {
		return ""
	}
	return filepath.Base(key)
}

func localVideoFileName(v dy.Video) string {
	if name := localVideoNameFromKey(localVideoPath(v)); name != "" {
		return name
	}
	return strings.TrimSpace(v.Desc)
}

func localNaturalLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for a != "" && b != "" {
		if a[0] >= '0' && a[0] <= '9' && b[0] >= '0' && b[0] <= '9' {
			i, j := 0, 0
			for i < len(a) && a[i] >= '0' && a[i] <= '9' {
				i++
			}
			for j < len(b) && b[j] >= '0' && b[j] <= '9' {
				j++
			}
			na := strings.TrimLeft(a[:i], "0")
			nb := strings.TrimLeft(b[:j], "0")
			if na == "" {
				na = "0"
			}
			if nb == "" {
				nb = "0"
			}
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			a, b = a[i:], b[j:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func localFolderVideo(path string) dy.Video {
	return dy.Video{ID: localFolderPrefix + path, Desc: filepath.Base(path)}
}

func openListLibVideo(libID, name string) dy.Video {
	return dy.Video{ID: openListLibPrefix + libID, Desc: name}
}

func openListDirVideo(libID, path, name string) dy.Video {
	return dy.Video{ID: openListDirPrefix + libID + ":" + path, Desc: name}
}
