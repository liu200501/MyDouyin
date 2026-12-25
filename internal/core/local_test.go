package core

import (
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"douyin/internal/tvbox"
)

func localTestCore(t *testing.T) (*Core, string) {
	t.Helper()
	dir := t.TempDir()
	return &Core{localStore: newLocalStore(filepath.Join(dir, "core"))}, dir
}

func localPutRoot(t *testing.T, c *Core, path string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"add": map[string]string{"name": "测试盘", "path": path}})
	r := httptest.NewRequest(http.MethodPost, "/api/v1/local/roots", strings.NewReader(string(body)))
	res, err := c.localRoots(r)
	if err != nil {
		t.Fatalf("localRoots add: %v", err)
	}
	m := res.(map[string]any)
	roots := m["roots"].([]localRoot)
	if len(roots) != 1 {
		t.Fatalf("roots = %v, want 1", roots)
	}
	return roots[0].ID
}

func TestLocalRootsListAndRangePlay(t *testing.T) {
	c, dir := localTestCore(t)
	root := filepath.Join(dir, "videos")
	if err := os.MkdirAll(filepath.Join(root, "剧集"), 0o700); err != nil {
		t.Fatal(err)
	}
	payload := make([]byte, 1024)
	for i := range payload {
		payload[i] = byte(i)
	}
	if err := os.WriteFile(filepath.Join(root, "a-第一集.mp4"), payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "readme.txt"), []byte("ignore"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := localPutRoot(t, c, root)

	res, err := c.localList(httptest.NewRequest(http.MethodGet, "/api/v1/local/list?root="+id, nil))
	if err != nil {
		t.Fatalf("localList: %v", err)
	}
	entries := res.(map[string]any)["entries"].([]localEntry)
	if len(entries) != 2 || !entries[0].IsDir || entries[1].Name != "a-第一集.mp4" || !entries[1].IsVideo {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[1].Key == "" || entries[1].Author != "a" {
		t.Fatalf("video entry = %+v", entries[1])
	}

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/local/play?root="+id+"&path=a-第一集.mp4", nil)
	req.Header.Set("Range", "bytes=0-15")
	c.localPlay(w, req)
	if w.Code != http.StatusPartialContent {
		t.Fatalf("Range play status = %d, body = %q", w.Code, w.Body.String())
	}
	if !strings.HasPrefix(w.Body.String(), string(payload[:16])) {
		t.Fatalf("Range play bytes = %q", w.Body.String())
	}
}

func TestLocalInteractIsolationAndRename(t *testing.T) {
	c, dir := localTestCore(t)
	root := filepath.Join(dir, "videos")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "UP主-作品.mp4")
	if err := os.WriteFile(file, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := localPutRoot(t, c, root)
	key := localKey(id, "UP主-作品.mp4")
	if _, err := c.localList(httptest.NewRequest(http.MethodGet, "/api/v1/local/list?root="+id, nil)); err != nil {
		t.Fatalf("localList: %v", err)
	}

	interact := func(mode, action string) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"mode": mode, "key": key, "action": action})
		r := httptest.NewRequest(http.MethodPost, "/api/v1/local/interact", strings.NewReader(string(body)))
		if _, err := c.localInteract(r); err != nil {
			t.Fatalf("interact %s/%s: %v", mode, action, err)
		}
	}
	interact("dyLocal", "like")
	interact("dyLocal", "follow")
	interact("dyLocal", "watch")
	if !c.localStore.st.Dy[key].Liked || c.localStore.st.Bi[key].Liked {
		t.Fatal("like leaked between local modes")
	}
	if c.localStore.st.Dy[key].Watched != 1 {
		t.Fatalf("watched = %d", c.localStore.st.Dy[key].Watched)
	}

	body, _ := json.Marshal(map[string]any{"root": id, "path": "UP主-作品.mp4", "name": "新名字"})
	r := httptest.NewRequest(http.MethodPost, "/api/v1/local/rename", strings.NewReader(string(body)))
	res, err := c.localRename(r)
	if err != nil {
		t.Fatalf("localRename: %v", err)
	}
	m := res.(map[string]any)
	if m["name"] != "新名字.mp4" || m["key"] != localKey(id, "新名字.mp4") {
		t.Fatalf("rename result = %v", m)
	}
	if _, err := os.Stat(filepath.Join(root, "新名字.mp4")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	if _, ok := c.localStore.st.Dy[m["key"].(string)]; !ok {
		t.Fatal("renamed item state lost")
	}

	// Path traversal outside the root is refused.
	bad := httptest.NewRequest(http.MethodGet, "/api/v1/local/list?root="+id+"&path=../../etc", nil)
	if _, err := c.localList(bad); err == nil {
		t.Fatal("path traversal accepted")
	}
}

func TestLocalMetaAndFeedSections(t *testing.T) {
	c, dir := localTestCore(t)
	root := filepath.Join(dir, "videos")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "UP主-第一集.mp4"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "UP主-第二集.mp4"), []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := localPutRoot(t, c, root)
	if _, err := c.localList(httptest.NewRequest(http.MethodGet, "/api/v1/local/list?root="+id, nil)); err != nil {
		t.Fatal(err)
	}
	key := localKey(id, "UP主-第一集.mp4")
	post := func(path string, body any, handler func(*http.Request) (any, error)) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(http.MethodPost, path+"?mode=dyLocal", strings.NewReader(string(b)))
		res, err := handler(r)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return res.(map[string]any)
	}
	post("/api/v1/local/interact", map[string]any{"mode": "dyLocal", "key": key, "action": "like"}, c.localInteract)
	post("/api/v1/local/interact", map[string]any{"mode": "dyLocal", "key": key, "action": "follow"}, c.localInteract)
	post("/api/v1/local/interact", map[string]any{"mode": "dyLocal", "key": key, "action": "folder", "folder": "收藏夹一"}, c.localInteract)
	post("/api/v1/local/meta", map[string]any{
		"mode": "dyLocal", "recommenderName": "推荐人", "recommenderAvatar": "/a.png",
		"creator": "UP主", "creatorAvatar": "/up.png",
	}, c.localMeta)
	meta, err := c.localMeta(httptest.NewRequest(http.MethodGet, "/api/v1/local/meta?mode=dyLocal", nil))
	if err != nil {
		t.Fatal(err)
	}
	m := meta.(map[string]any)
	if m["recommenderName"] != "推荐人" || m["recommenderAvatar"] != "/a.png" {
		t.Fatalf("recommender = %v", m)
	}
	if folders := m["folders"].([]string); len(folders) != 1 || folders[0] != "收藏夹一" {
		t.Fatalf("folders = %v", folders)
	}
	authors := m["authors"].([]localAuthorInfo)
	if len(authors) != 1 || authors[0].Name != "UP主" || authors[0].Count != 2 || !authors[0].Followed || authors[0].Avatar != "/up.png" {
		t.Fatalf("authors = %+v", authors)
	}
	for _, kind := range []string{"dynamics", "following"} {
		res, err := c.localFeed(httptest.NewRequest(http.MethodGet, "/api/v1/local/feed?mode=dyLocal&kind="+kind, nil))
		if err != nil {
			t.Fatalf("feed %s: %v", kind, err)
		}
		cards := res.(map[string]any)["items"].([]localCard)
		if len(cards) != 2 {
			t.Fatalf("feed %s = %d items, want 2", kind, len(cards))
		}
	}
	res, err := c.localFeed(httptest.NewRequest(http.MethodGet, "/api/v1/local/feed?mode=dyLocal&kind=recommend&author=UP主", nil))
	if err != nil {
		t.Fatalf("feed author: %v", err)
	}
	if got := len(res.(map[string]any)["items"].([]localCard)); got != 2 {
		t.Fatalf("feed author = %d items, want 2", got)
	}
}

func TestLocalPlayAndInfoByKey(t *testing.T) {
	c, dir := localTestCore(t)
	root := filepath.Join(dir, "videos")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	payload := []byte("0123456789abcdef")
	if err := os.WriteFile(filepath.Join(root, "UP主-作品.mp4"), payload, 0o600); err != nil {
		t.Fatal(err)
	}
	id := localPutRoot(t, c, root)
	if _, err := c.localList(httptest.NewRequest(http.MethodGet, "/api/v1/local/list?root="+id, nil)); err != nil {
		t.Fatal(err)
	}
	key := localKey(id, "UP主-作品.mp4")
	info, err := c.localInfo(httptest.NewRequest(http.MethodGet, "/api/v1/local/info?mode=dyLocal&key="+key, nil))
	if err != nil {
		t.Fatalf("info by key: %v", err)
	}
	m := info.(map[string]any)
	if m["name"] != "UP主-作品.mp4" || m["root"] != id || m["path"] != "UP主-作品.mp4" {
		t.Fatalf("info = %v", m)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/local/play?mode=dyLocal&key="+key, nil)
	req.Header.Set("Range", "bytes=0-7")
	c.localPlay(w, req)
	if w.Code != http.StatusPartialContent || w.Body.String() != string(payload[:8]) {
		t.Fatalf("play by key = %d %q", w.Code, w.Body.String())
	}
}

func TestLocalOpenListSaveDeleteAndTest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"content":[],"total":0}}`))
	}))
	defer server.Close()
	dir := t.TempDir()
	c := &Core{
		localStore: newLocalStore(filepath.Join(dir, "core")),
		olStore:    newLocalOLStore(filepath.Join(dir, "core")),
		olClient:   tvbox.New(tvbox.Config{}),
	}
	host := strings.TrimPrefix(server.URL, "http://")
	body, _ := json.Marshal(localOpenList{Name: "NAS", BaseURL: host})
	res, err := c.localOLSave(httptest.NewRequest(http.MethodPost, "/api/v1/local/openlists", strings.NewReader(string(body))))
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	list := res.(map[string]any)["openlists"].([]localOpenList)
	if len(list) != 1 || list[0].BaseURL != server.URL || !strings.HasPrefix(list[0].ID, "ol-") {
		t.Fatalf("saved = %+v", list)
	}
	id := list[0].ID
	body, _ = json.Marshal(localOpenList{ID: id, Name: "NAS2", BaseURL: host})
	res, err = c.localOLSave(httptest.NewRequest(http.MethodPost, "/api/v1/local/openlists", strings.NewReader(string(body))))
	if err != nil || len(res.(map[string]any)["openlists"].([]localOpenList)) != 1 {
		t.Fatalf("update: %v %v", res, err)
	}
	testBody, _ := json.Marshal(localOpenList{BaseURL: server.URL})
	tres, err := c.localOLTest(httptest.NewRequest(http.MethodPost, "/api/v1/local/openlists/test", strings.NewReader(string(testBody))))
	if err != nil || tres.(map[string]any)["message"] != "连接成功，根目录 0 项" {
		t.Fatalf("test = %v, %v", tres, err)
	}
	delBody, _ := json.Marshal(map[string]string{"id": id})
	dres, err := c.localOLDelete(httptest.NewRequest(http.MethodDelete, "/api/v1/local/openlists", strings.NewReader(string(delBody))))
	if err != nil || len(dres.(map[string]any)["openlists"].([]localOpenList)) != 0 {
		t.Fatalf("delete = %v, %v", dres, err)
	}
}

func TestMP4Meta(t *testing.T) {
	var b []byte
	box := func(typ string, payload []byte) {
		h := make([]byte, 8)
		binary.BigEndian.PutUint32(h[:4], uint32(8+len(payload)))
		copy(h[4:8], typ)
		b = append(b, h...)
		b = append(b, payload...)
	}
	mvhd := make([]byte, 108)
	mvhd[0] = 1
	binary.BigEndian.PutUint64(mvhd[20:28], 125_000)
	binary.BigEndian.PutUint32(mvhd[28:32], 500_000)
	tkhd := make([]byte, 84)
	binary.BigEndian.PutUint32(tkhd[76:80], 1920<<16)
	binary.BigEndian.PutUint32(tkhd[80:84], 1080<<16)
	stsd := make([]byte, 32)
	copy(stsd[12:16], "hvc1")
	moovStart := len(b)
	box("moov", nil)
	box("mvhd", mvhd)
	trakStart := len(b)
	box("trak", nil)
	box("tkhd", tkhd)
	mdiaStart := len(b)
	box("mdia", nil)
	minfStart := len(b)
	box("minf", nil)
	stblStart := len(b)
	box("stbl", nil)
	box("stsd", stsd)
	for _, p := range []struct{ at, size int }{
		{stblStart, len(b) - stblStart},
		{minfStart, len(b) - minfStart},
		{mdiaStart, len(b) - mdiaStart},
		{trakStart, len(b) - trakStart},
		{moovStart, len(b) - moovStart},
	} {
		binary.BigEndian.PutUint32(b[p.at:p.at+4], uint32(p.size))
	}
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	got := mp4Meta(path)
	if got.width != 1920 || got.height != 1080 || got.durationSec != 125 || got.codec != "hvc1" {
		t.Fatalf("mp4Meta = %+v", got)
	}
}
