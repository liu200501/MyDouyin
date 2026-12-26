package core

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"douyin/internal/atomicfile"
)

// Local video roots and per-mode library state (MyDyLocal / MyBiLocal), kept
// apart from the online modes' profiles so likes, saves, follows and history
// never bleed between them. Everything lives under env.dataDir.
type localRoot struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type localItem struct {
	Key         string `json:"key"`
	Root        string `json:"root"`
	Path        string `json:"path"`
	Name        string `json:"name"`
	Author      string `json:"author"`
	Cover       string `json:"cover,omitempty"`
	Size        int64  `json:"size"`
	ModTime     int64  `json:"modTime"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	DurationSec int    `json:"durationSec"`
	Bitrate     int64  `json:"bitrate"`
	Codec       string `json:"codec"`
	Liked       bool   `json:"liked"`
	Saved       bool   `json:"saved"`
	Followed    bool   `json:"followed"`
	Watched     int    `json:"watched"`
	LastWatched int64  `json:"lastWatched"`
}

type localState struct {
	Roots             []localRoot                    `json:"roots"`
	Dy                map[string]localItem           `json:"dy"`
	Bi                map[string]localItem           `json:"bi"`
	Folders           map[string]map[string][]string `json:"folders"`
	Creators          map[string]string              `json:"creators"`
	BiSharesDy        bool                           `json:"biSharesDy"`
	RecommenderName   string                         `json:"recommenderName,omitempty"`
	RecommenderAvatar string                         `json:"recommenderAvatar,omitempty"`
}

type localStore struct {
	path string
	mu   sync.Mutex
	st   localState
}

func newLocalStore(dataDir string) *localStore {
	s := &localStore{path: filepath.Join(dataDir, "local-state.json")}
	if b, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(b, &s.st)
	}
	s.normalize()
	return s
}

func (s *localStore) normalize() {
	if s.st.Dy == nil {
		s.st.Dy = make(map[string]localItem)
	}
	if s.st.Bi == nil {
		s.st.Bi = make(map[string]localItem)
	}
	if s.st.Folders == nil {
		s.st.Folders = make(map[string]map[string][]string)
	}
	if s.st.Creators == nil {
		s.st.Creators = make(map[string]string)
	}
}

func (s *localStore) save() error {
	b, err := json.Marshal(s.st)
	if err != nil {
		return err
	}
	return atomicfile.Write(s.path, b, 0o600)
}

func localKey(rootID, path string) string {
	sum := sha256.Sum256([]byte(rootID + "\x00" + path))
	return hex.EncodeToString(sum[:12])
}

func localMode(r *http.Request) (string, error) {
	mode := strings.TrimSpace(r.URL.Query().Get("mode"))
	if mode != "dyLocal" && mode != "biLocal" {
		return "", errBadRequest("mode 需要是 dyLocal 或 biLocal")
	}
	return mode, nil
}

func (s *localStore) items(mode string) map[string]localItem {
	if mode == "biLocal" && s.st.BiSharesDy {
		return s.st.Dy
	}
	if mode == "biLocal" {
		return s.st.Bi
	}
	return s.st.Dy
}

var localVideoExts = map[string]bool{
	".mp4": true, ".m4v": true, ".mov": true, ".mkv": true,
	".webm": true, ".avi": true, ".ts": true, ".flv": true,
}

func isLocalVideo(name string) bool {
	return localVideoExts[strings.ToLower(filepath.Ext(name))]
}

func (s *localStore) resolveRoot(id string) (localRoot, bool) {
	for _, root := range s.st.Roots {
		if root.ID == id {
			return root, true
		}
	}
	if len(s.st.Roots) == 1 && id == "" {
		return s.st.Roots[0], true
	}
	return localRoot{}, false
}

// cleanLocalPath keeps a requested path inside root.Path (no traversal).
func cleanLocalPath(root, rel string) (string, error) {
	base, err := filepath.Abs(root)
	if err != nil {
		return "", errBadRequest("无效的根目录")
	}
	full, err := filepath.Abs(filepath.Join(base, filepath.FromSlash(rel)))
	if err != nil {
		return "", errBadRequest("无效的路径")
	}
	if full != base && !strings.HasPrefix(full, base+string(filepath.Separator)) {
		return "", errBadRequest("路径超出了根目录")
	}
	return full, nil
}

func localRelPath(root, full string) string {
	rel, err := filepath.Rel(root, full)
	if err != nil {
		return filepath.Base(full)
	}
	return filepath.ToSlash(rel)
}

func (c *Core) local() *localStore {
	return c.localStore
}

func (c *Core) localRoots(r *http.Request) (any, error) {
	s := c.local()
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Method == http.MethodPost {
		var body struct {
			Add    *localRoot `json:"add"`
			Remove string     `json:"remove"`
			Name   string     `json:"name"`
			ID     string     `json:"id"`
			Shared *bool      `json:"biSharesDy"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
			return nil, errBadRequest("请求格式有误：" + err.Error())
		}
		if body.Shared != nil {
			s.st.BiSharesDy = *body.Shared
		}
		if body.Remove != "" {
			before := len(s.st.Roots)
			s.st.Roots = slices.DeleteFunc(s.st.Roots, func(x localRoot) bool { return x.ID == body.Remove })
			if len(s.st.Roots) == before {
				return nil, errNotFound("没有这个根目录")
			}
		} else if body.Add != nil {
			path := strings.TrimSpace(body.Add.Path)
			if path == "" {
				return nil, errBadRequest("根目录路径不能为空")
			}
			abs, err := filepath.Abs(path)
			if err != nil {
				return nil, errBadRequest("无效的根目录路径")
			}
			info, err := os.Stat(abs)
			if err != nil || !info.IsDir() {
				return nil, errBadRequest("根目录不存在或不是文件夹")
			}
			id := body.Add.ID
			if id == "" {
				id = localKey("", abs)
			}
			name := strings.TrimSpace(body.Add.Name)
			if name == "" {
				name = filepath.Base(abs)
			}
			s.st.Roots = slices.DeleteFunc(s.st.Roots, func(x localRoot) bool { return x.ID == id })
			s.st.Roots = append(s.st.Roots, localRoot{ID: id, Name: name, Path: abs})
		} else if body.ID != "" {
			for i := range s.st.Roots {
				if s.st.Roots[i].ID == body.ID && strings.TrimSpace(body.Name) != "" {
					s.st.Roots[i].Name = strings.TrimSpace(body.Name)
					break
				}
			}
		}
		if err := s.save(); err != nil {
			return nil, err
		}
	}
	roots := append([]localRoot(nil), s.st.Roots...)
	return map[string]any{"roots": roots, "biSharesDy": s.st.BiSharesDy}, nil
}

func (c *Core) localList(r *http.Request) (any, error) {
	s := c.local()
	q := r.URL.Query()
	s.mu.Lock()
	root, ok := s.resolveRoot(q.Get("root"))
	s.mu.Unlock()
	if !ok {
		return nil, errNotFound("没有这个根目录")
	}
	dir, err := cleanLocalPath(root.Path, q.Get("path"))
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, errBadRequest("无法读取目录：" + err.Error())
	}
	out := make([]localEntry, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(dir, name)
		rel := localRelPath(root.Path, full)
		if e.IsDir() {
			out = append(out, localEntry{Name: name, Path: rel, IsDir: true})
			continue
		}
		if !isLocalVideo(name) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		key := localKey(root.ID, rel)
		author := strings.TrimSpace(strings.SplitN(name, "-", 2)[0])
		if len([]rune(author)) > 24 {
			author = string([]rune(author)[:24])
		}
		out = append(out, localEntry{
			Name: name, Path: rel, Key: key, IsVideo: true,
			Size: info.Size(), Modified: info.ModTime().Unix(), Author: author,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	// Register each scanned video in both local modes so likes, saves, follows
	// and history can be recorded before the first interaction, while keeping
	// the two modes' interaction state independent.
	s.mu.Lock()
	for _, e := range out {
		if !e.IsVideo {
			continue
		}
		for _, items := range []map[string]localItem{s.st.Dy, s.st.Bi} {
			it, ok := items[e.Key]
			if !ok {
				items[e.Key] = localItem{
					Key: e.Key, Root: root.ID, Path: e.Path, Name: e.Name,
					Author: e.Author, Size: e.Size, ModTime: e.Modified,
				}
			} else {
				it.Size, it.ModTime, it.Name, it.Author = e.Size, e.Modified, e.Name, e.Author
				items[e.Key] = it
			}
		}
	}
	_ = s.save()
	s.mu.Unlock()
	return map[string]any{"root": root, "entries": out}, nil
}

type localEntry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Key      string `json:"key,omitempty"`
	IsDir    bool   `json:"isDir"`
	IsVideo  bool   `json:"isVideo"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Author   string `json:"author,omitempty"`
}

func (c *Core) localFeed(r *http.Request) (any, error) {
	s := c.local()
	q := r.URL.Query()
	mode, err := localMode(r)
	if err != nil {
		return nil, err
	}
	kind := q.Get("kind")
	if kind == "" {
		kind = "recommend"
	}
	rootID := q.Get("root")
	author := strings.TrimSpace(q.Get("author"))
	s.mu.Lock()
	root, hasRoot := s.resolveRoot(rootID)
	items := s.items(mode)
	creators := s.st.Creators
	out := make([]localItem, 0, len(items))
	for _, it := range items {
		if hasRoot && it.Root != root.ID {
			continue
		}
		if author != "" && it.Author != author {
			continue
		}
		switch kind {
		case "liked":
			if !it.Liked {
				continue
			}
		case "saved":
			if !it.Saved {
				continue
			}
		case "following", "dynamics":
			if !it.Followed {
				continue
			}
		case "history":
			if it.Watched == 0 {
				continue
			}
		case "folder":
			folder := q.Get("folder")
			if !slices.Contains(s.st.Folders[mode][folder], it.Key) {
				continue
			}
		case "recommend":
		default:
			s.mu.Unlock()
			return nil, errBadRequest("未知的本地分类")
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		if kind == "history" {
			return out[i].LastWatched > out[j].LastWatched
		}
		return out[i].ModTime > out[j].ModTime
	})
	cards := make([]localCard, 0, len(out))
	for _, it := range out {
		cards = append(cards, localCard{localItem: it, Avatar: creators[it.Author]})
	}
	s.mu.Unlock()
	return map[string]any{"items": cards}, nil
}

type localCard struct {
	localItem
	Avatar string `json:"avatar,omitempty"`
}

// localMeta serves the per-mode folders, creator avatars, author index and
// MyDyLocal recommender card settings so Android can render the full local modes.
func (c *Core) localMeta(r *http.Request) (any, error) {
	s := c.local()
	var body struct {
		Mode              string `json:"mode"`
		BiSharesDy        *bool  `json:"biSharesDy"`
		RecommenderName   string `json:"recommenderName"`
		RecommenderAvatar string `json:"recommenderAvatar"`
		Creator           string `json:"creator"`
		CreatorAvatar     string `json:"creatorAvatar"`
	}
	if r.Method == http.MethodPost {
		if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
			return nil, errBadRequest("请求格式有误：" + err.Error())
		}
		s.mu.Lock()
		if body.BiSharesDy != nil {
			s.st.BiSharesDy = *body.BiSharesDy
		}
		if body.RecommenderName != "" {
			s.st.RecommenderName = strings.TrimSpace(body.RecommenderName)
		}
		if body.RecommenderAvatar != "" {
			s.st.RecommenderAvatar = strings.TrimSpace(body.RecommenderAvatar)
		}
		if creator := strings.TrimSpace(body.Creator); creator != "" {
			s.st.Creators[creator] = strings.TrimSpace(body.CreatorAvatar)
		}
		err := s.save()
		s.mu.Unlock()
		if err != nil {
			return nil, err
		}
	}
	mode := body.Mode
	if mode == "" {
		mode = r.URL.Query().Get("mode")
	}
	if mode != "dyLocal" && mode != "biLocal" {
		if r.Method == http.MethodPost {
			mode = "dyLocal"
		} else {
			return nil, errBadRequest("mode 需要是 dyLocal 或 biLocal")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	folders := make([]string, 0, len(s.st.Folders[mode]))
	for name := range s.st.Folders[mode] {
		folders = append(folders, name)
	}
	sort.Strings(folders)
	folderItems := make(map[string][]string, len(folders))
	for _, name := range folders {
		folderItems[name] = append([]string(nil), s.st.Folders[mode][name]...)
	}
	byAuthor := make(map[string]*localAuthorInfo)
	for _, it := range s.items(mode) {
		if it.Author == "" {
			continue
		}
		a := byAuthor[it.Author]
		if a == nil {
			a = &localAuthorInfo{Name: it.Author, Avatar: s.st.Creators[it.Author]}
			byAuthor[it.Author] = a
		}
		a.Count++
		if it.Followed {
			a.Followed = true
		}
	}
	authors := make([]localAuthorInfo, 0, len(byAuthor))
	for _, a := range byAuthor {
		authors = append(authors, *a)
	}
	sort.Slice(authors, func(i, j int) bool {
		if authors[i].Count != authors[j].Count {
			return authors[i].Count > authors[j].Count
		}
		return authors[i].Name < authors[j].Name
	})
	return map[string]any{
		"mode":              mode,
		"folders":           folders,
		"folderItems":       folderItems,
		"creators":          s.st.Creators,
		"authors":           authors,
		"biSharesDy":        s.st.BiSharesDy,
		"recommenderName":   s.st.RecommenderName,
		"recommenderAvatar": s.st.RecommenderAvatar,
	}, nil
}

type localAuthorInfo struct {
	Name     string `json:"name"`
	Avatar   string `json:"avatar,omitempty"`
	Count    int    `json:"count"`
	Followed bool   `json:"followed"`
}

func (c *Core) localInteract(r *http.Request) (any, error) {
	s := c.local()
	var body struct {
		Mode   string `json:"mode"`
		Key    string `json:"key"`
		Action string `json:"action"`
		Value  *bool  `json:"value"`
		Folder string `json:"folder"`
		Name   string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
		return nil, errBadRequest("请求格式有误：" + err.Error())
	}
	if body.Mode != "dyLocal" && body.Mode != "biLocal" {
		return nil, errBadRequest("mode 需要是 dyLocal 或 biLocal")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.items(body.Mode)
	if body.Action == "folder" {
		folder := strings.TrimSpace(body.Folder)
		if folder == "" {
			return nil, errBadRequest("收藏夹名不能为空")
		}
		if s.st.Folders[body.Mode] == nil {
			s.st.Folders[body.Mode] = make(map[string][]string)
		}
		saved := s.st.Folders[body.Mode][folder]
		if body.Value != nil && !*body.Value {
			s.st.Folders[body.Mode][folder] = slices.DeleteFunc(saved, func(k string) bool { return k == body.Key })
		} else if !slices.Contains(saved, body.Key) {
			s.st.Folders[body.Mode][folder] = append(saved, body.Key)
		}
		if err := s.save(); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	}
	if body.Action == "creator" {
		s.st.Creators[body.Key] = strings.TrimSpace(body.Name)
		if err := s.save(); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	}
	it, ok := items[body.Key]
	if !ok {
		return nil, errNotFound("没有这个本地视频")
	}
	val := true
	if body.Value != nil {
		val = *body.Value
	}
	switch body.Action {
	case "like":
		it.Liked = val
	case "save":
		it.Saved = val
	case "follow":
		it.Followed = val
		for _, other := range items {
			if other.Author == it.Author {
				other.Followed = val
				items[other.Key] = other
			}
		}
		it = items[body.Key]
	case "watch":
		it.Watched++
		it.LastWatched = time.Now().Unix()
	default:
		return nil, errBadRequest("未知的本地操作")
	}
	items[body.Key] = it
	if err := s.save(); err != nil {
		return nil, err
	}
	return map[string]any{"item": it}, nil
}

func (c *Core) localRename(r *http.Request) (any, error) {
	s := c.local()
	var body struct {
		Root string `json:"root"`
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
		return nil, errBadRequest("请求格式有误：" + err.Error())
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return nil, errBadRequest("无效的文件名")
	}
	s.mu.Lock()
	root, ok := s.resolveRoot(body.Root)
	s.mu.Unlock()
	if !ok {
		return nil, errNotFound("没有这个根目录")
	}
	old, err := cleanLocalPath(root.Path, body.Path)
	if err != nil {
		return nil, err
	}
	if !isLocalVideo(old) {
		return nil, errBadRequest("只能重命名视频文件")
	}
	if filepath.Ext(name) == "" {
		name += filepath.Ext(old)
	}
	if !isLocalVideo(name) {
		return nil, errBadRequest("不支持的视频格式")
	}
	dst, err := cleanLocalPath(root.Path, filepath.Join(filepath.Dir(filepath.FromSlash(body.Path)), name))
	if err != nil {
		return nil, err
	}
	if err := os.Rename(old, dst); err != nil {
		return nil, errBadRequest("重命名失败：" + err.Error())
	}
	rel := localRelPath(root.Path, dst)
	key := localKey(root.ID, rel)
	s.mu.Lock()
	for _, items := range []map[string]localItem{s.st.Dy, s.st.Bi} {
		if it, ok := items[localKey(root.ID, body.Path)]; ok {
			delete(items, localKey(root.ID, body.Path))
			it.Key, it.Path, it.Name = key, rel, name
			items[key] = it
		}
	}
	err = s.save()
	s.mu.Unlock()
	return map[string]any{"key": key, "path": rel, "name": name, "saved": err}, nil
}

func (c *Core) localInfo(r *http.Request) (any, error) {
	s := c.local()
	q := r.URL.Query()
	full, rel, rootID, err := s.localFilePath(q.Get("root"), q.Get("path"), q.Get("mode"), q.Get("key"))
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(full)
	if err != nil {
		return nil, errNotFound("没有这个文件")
	}
	meta := mp4Meta(full)
	return map[string]any{
		"name": info.Name(), "size": info.Size(), "modified": info.ModTime().Unix(),
		"width": meta.width, "height": meta.height, "durationSec": meta.durationSec,
		"bitrate": meta.bitrate, "codec": meta.codec, "root": rootID, "path": rel,
	}, nil
}

// localFilePath resolves either root+path or a mode/key pair to a disk path
// inside the registered root, so native mode endpoints can address local files.
func (s *localStore) localFilePath(rootID, rel, mode, key string) (full, cleanRel, cleanRoot string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if key = strings.TrimSpace(key); key != "" {
		items := s.st.Dy
		if mode == "biLocal" && !s.st.BiSharesDy {
			items = s.st.Bi
		}
		it, ok := items[key]
		if !ok {
			return "", "", "", errNotFound("没有这个本地视频")
		}
		rootID, rel = it.Root, it.Path
	}
	root, ok := s.resolveRoot(rootID)
	if !ok {
		return "", "", "", errNotFound("没有这个根目录")
	}
	full, err = cleanLocalPath(root.Path, rel)
	if err != nil {
		return "", "", "", err
	}
	return full, localRelPath(root.Path, full), root.ID, nil
}

func (c *Core) localPlay(w http.ResponseWriter, r *http.Request) {
	s := c.local()
	q := r.URL.Query()
	full, _, _, err := s.localFilePath(q.Get("root"), q.Get("path"), q.Get("mode"), q.Get("key"))
	if err != nil {
		writeError(w, err.(*Error))
		return
	}
	f, err := os.Open(full)
	if err != nil {
		writeError(w, errNotFound("没有这个文件"))
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		writeError(w, errNotFound("没有这个文件"))
		return
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

type localMP4Meta struct {
	width, height, durationSec int
	bitrate                    int64
	codec                      string
}

// mp4Meta reads just the moov box's mvhd/tkhd/stsd entries; no external
// ffprobe process is available on Android.
func mp4Meta(path string) localMP4Meta {
	var out localMP4Meta
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return out
	}
	var scan func(start, end int64, depth int)
	buf := make([]byte, 8)
	scan = func(start, end int64, depth int) {
		if depth > 8 || end-start < 8 {
			return
		}
		for pos := start; pos+8 <= end; {
			if _, err := f.Seek(pos, io.SeekStart); err != nil {
				return
			}
			if _, err := io.ReadFull(f, buf); err != nil {
				return
			}
			size := int64(binary.BigEndian.Uint32(buf[:4]))
			typ := string(buf[4:8])
			head := int64(8)
			if size == 1 {
				var ext [8]byte
				if _, err := io.ReadFull(f, ext[:]); err != nil {
					return
				}
				size = int64(binary.BigEndian.Uint64(ext[:]))
				head = 16
			} else if size == 0 {
				size = end - pos
			}
			if size < head || pos+size > end {
				return
			}
			body := pos + head
			switch typ {
			case "moov", "trak", "mdia", "minf", "stbl":
				scan(body, pos+size, depth+1)
			case "mvhd":
				payload := make([]byte, min(int(size-head), 108))
				if _, err := io.ReadFull(f, payload); err == nil && len(payload) >= 20 {
					if payload[0] == 1 {
						out.durationSec = int(binary.BigEndian.Uint64(payload[20:28]) / 1000)
						if len(payload) >= 32 && out.durationSec > 0 {
							out.bitrate = int64(binary.BigEndian.Uint32(payload[28:32])) * 8 / int64(out.durationSec)
						}
					} else {
						out.durationSec = int(binary.BigEndian.Uint32(payload[12:16]) / 1000)
						if len(payload) >= 20 && out.durationSec > 0 {
							out.bitrate = int64(binary.BigEndian.Uint32(payload[16:20])) * 8 / int64(out.durationSec)
						}
					}
				}
			case "tkhd":
				payload := make([]byte, min(int(size-head), 84))
				if _, err := io.ReadFull(f, payload); err == nil && len(payload) >= 84 {
					w := int(binary.BigEndian.Uint32(payload[76:80]) >> 16)
					h := int(binary.BigEndian.Uint32(payload[80:84]) >> 16)
					if w > 0 && h > 0 {
						out.width, out.height = w, h
					}
				}
			case "stsd":
				payload := make([]byte, min(int(size-head), 32))
				if _, err := io.ReadFull(f, payload); err == nil && len(payload) >= 12 {
					codec := string(payload[12:16])
					if codec == "avc1" || codec == "hvc1" || codec == "hev1" || codec == "av01" || codec == "vp09" {
						out.codec = codec
					}
				}
			}
			pos += size
		}
	}
	scan(0, info.Size(), 0)
	return out
}
